// Package store keeps sendeplan's state in one SQLite file: users,
// sessions, settings, the channel choice and the outcome of the fetches.
// The guide itself is a cache next to it (see internal/guide).
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

// Role values, the same numbers as the API's enum.
const (
	RoleViewer = 1
	RoleAdmin  = 2
)

type User struct {
	Name         string
	PasswordHash string
	Role         int
	Created      time.Time
	LastLogin    time.Time // zero: never
}

type Session struct {
	User    string
	Created time.Time
	Expires time.Time
}

// Run is the outcome of one fetch of the guide.
type Run struct {
	Start      time.Time
	End        time.Time
	Trigger    string
	Error      string
	Channels   int
	Programmes int
	Failed     int
	Pushed     bool
}

// Settings are the settings the admin changes in the UI.
type Settings struct {
	GuideDays    int       `json:"guide_days"`
	RefreshHours int       `json:"refresh_hours"`
	LiveMax      int       `json:"live_max"`
	FeedNetworks []string  `json:"feed_networks"`
	FeedKey      string    `json:"feed_key"`
	TVH          TVHConfig `json:"tvheadend"`

	GuestAccess    string   `json:"guest_access"` // GuestOff, GuestNetworks or GuestAll
	GuestNetworks  []string `json:"guest_networks"`
	TrustedProxies []string `json:"trusted_proxies"`
}

// Who may use the guide without signing in.
const (
	GuestOff      = "off"
	GuestNetworks = "networks"
	GuestAll      = "all"
)

type TVHConfig struct {
	URL         string `json:"url"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	XMLTVSocket string `json:"xmltv_socket"`
	Logos       bool   `json:"logos"`
}

// DefaultSettings are the settings of a new installation.
func DefaultSettings() Settings {
	return Settings{GuideDays: 14, RefreshHours: 6, LiveMax: 3,
		FeedNetworks: []string{"127.0.0.0/8", "::1/128"}, TVH: TVHConfig{Logos: true},
		GuestAccess: GuestOff, TrustedProxies: []string{"127.0.0.0/8", "::1/128"}}
}

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
	name TEXT PRIMARY KEY,
	password_hash TEXT NOT NULL,
	role INTEGER NOT NULL,
	created INTEGER NOT NULL,
	last_login INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sessions (
	id_hash TEXT PRIMARY KEY,
	user TEXT NOT NULL REFERENCES users(name) ON DELETE CASCADE,
	created INTEGER NOT NULL,
	expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS kv (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS channels (
	id TEXT PRIMARY KEY,
	enabled INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS runs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	start INTEGER NOT NULL,
	end INTEGER NOT NULL,
	trigger TEXT NOT NULL,
	error TEXT NOT NULL,
	channels INTEGER NOT NULL,
	programmes INTEGER NOT NULL,
	failed INTEGER NOT NULL,
	pushed INTEGER NOT NULL
);
`

// Open opens or creates the database at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; the load is tiny
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}

// Users

func (s *Store) CountUsers(ctx context.Context) (n int, admins int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(role = ?), 0) FROM users`, RoleAdmin).Scan(&n, &admins)
	return n, admins, err
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, password_hash, role, created, last_login FROM users ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var created, last int64
		if err := rows.Scan(&u.Name, &u.PasswordHash, &u.Role, &created, &last); err != nil {
			return nil, err
		}
		u.Created, u.LastLogin = fromUnix(created), fromUnix(last)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) User(ctx context.Context, name string) (User, error) {
	var u User
	var created, last int64
	err := s.db.QueryRowContext(ctx, `SELECT name, password_hash, role, created, last_login FROM users WHERE name = ?`, name).
		Scan(&u.Name, &u.PasswordHash, &u.Role, &created, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	u.Created, u.LastLogin = fromUnix(created), fromUnix(last)
	return u, err
}

// ErrExists is returned when a user of that name exists.
var ErrExists = errors.New("exists")

func (s *Store) CreateUser(ctx context.Context, u User) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO users (name, password_hash, role, created) VALUES (?, ?, ?, ?)`,
		u.Name, u.PasswordHash, u.Role, unix(u.Created))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrExists
	}
	return err
}

// UpdateUser sets the role (if > 0) and the password hash (if not ""); a
// new password ends the user's sessions. It refuses to take the last
// admin's role.
func (s *Store) UpdateUser(ctx context.Context, name string, role int, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cur int
	if err := tx.QueryRowContext(ctx, `SELECT role FROM users WHERE name = ?`, name).Scan(&cur); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if role > 0 && role != cur {
		if cur == RoleAdmin {
			if err := lastAdmin(ctx, tx); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET role = ? WHERE name = ?`, role, name); err != nil {
			return err
		}
	}
	if hash != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE name = ?`, hash, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user = ?`, name); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ErrLastAdmin is returned when a change would leave no admin.
var ErrLastAdmin = errors.New("the last admin stays an admin")

func lastAdmin(ctx context.Context, tx *sql.Tx) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE role = ?`, RoleAdmin).Scan(&n); err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role int
	if err := tx.QueryRowContext(ctx, `SELECT role FROM users WHERE name = ?`, name).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if role == RoleAdmin {
		if err := lastAdmin(ctx, tx); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE name = ?`, name); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) TouchLogin(ctx context.Context, name string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET last_login = ? WHERE name = ?`, unix(at), name)
	return err
}

// Sessions are stored by the hash of their id.

func (s *Store) CreateSession(ctx context.Context, idHash string, sess Session) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (id_hash, user, created, expires) VALUES (?, ?, ?, ?)`,
		idHash, sess.User, unix(sess.Created), unix(sess.Expires))
	return err
}

func (s *Store) Session(ctx context.Context, idHash string) (Session, error) {
	var sess Session
	var created, expires int64
	err := s.db.QueryRowContext(ctx, `SELECT user, created, expires FROM sessions WHERE id_hash = ?`, idHash).
		Scan(&sess.User, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	sess.Created, sess.Expires = fromUnix(created), fromUnix(expires)
	return sess, err
}

func (s *Store) ExtendSession(ctx context.Context, idHash string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET expires = ? WHERE id_hash = ?`, unix(expires), idHash)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, idHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, idHash)
	return err
}

// DeleteSessionsExcept ends a user's other sessions.
func (s *Store) DeleteSessionsExcept(ctx context.Context, user, keepHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user = ? AND id_hash != ?`, user, keepHash)
	return err
}

func (s *Store) PruneSessions(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires < ?`, unix(now))
	return err
}

// Settings

const settingsKey = "settings"

// Settings returns the settings, the defaults for what was never set. A
// new installation gets a feed key here.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	st := DefaultSettings()
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, settingsKey).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return st, err
	default:
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return st, fmt.Errorf("settings: %w", err)
		}
	}
	if st.FeedKey == "" {
		st.FeedKey = NewKey()
		if err := s.SaveSettings(ctx, st); err != nil {
			return st, err
		}
	}
	return st, nil
}

func (s *Store) SaveSettings(ctx context.Context, st Settings) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO kv (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		settingsKey, string(b))
	return err
}

// NewKey is a random URL-safe key of 32 characters.
func NewKey() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Channels: the admin's choice. A channel without a row takes the default.

func (s *Store) ChannelChoice(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, enabled FROM channels`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		var on bool
		if err := rows.Scan(&id, &on); err != nil {
			return nil, err
		}
		out[id] = on
	}
	return out, rows.Err()
}

func (s *Store) SetChannels(ctx context.Context, ids []string, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channels (id, enabled) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET enabled = excluded.enabled`, id, enabled); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Runs

const keepRuns = 50

func (s *Store) AddRun(ctx context.Context, r Run) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO runs (start, end, trigger, error, channels, programmes, failed, pushed) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		unix(r.Start), unix(r.End), r.Trigger, r.Error, r.Channels, r.Programmes, r.Failed, r.Pushed)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM runs WHERE id NOT IN (SELECT id FROM runs ORDER BY id DESC LIMIT ?)`, keepRuns)
	return err
}

// Runs returns the newest runs first.
func (s *Store) Runs(ctx context.Context, limit int) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT start, end, trigger, error, channels, programmes, failed, pushed FROM runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var start, end int64
		if err := rows.Scan(&start, &end, &r.Trigger, &r.Error, &r.Channels, &r.Programmes, &r.Failed, &r.Pushed); err != nil {
			return nil, err
		}
		r.Start, r.End = fromUnix(start), fromUnix(end)
		out = append(out, r)
	}
	return out, rows.Err()
}
