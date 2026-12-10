// Package auth signs users in and checks what they may do: passwords
// (Argon2id), sessions in a cookie, the role each API procedure needs,
// and access to the feeds by session, feed key or network.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/avrilogic/sendeplan/internal/store"
)

const (
	CookieName  = "sendeplan_session"
	sessionTTL  = 30 * 24 * time.Hour // sliding: every visit extends it
	MinPassword = 8
)

// Argon2id parameters (RFC 9106, second recommendation with less memory).
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
)

var b64 = base64.RawStdEncoding

// HashPassword returns a PHC string ($argon2id$v=19$m=…,t=…,p=…$salt$hash).
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the PHC string.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, t uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &t, &threads); err != nil {
		return false
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is checked when a name does not exist, so the answer takes as
// long as for a wrong password.
var dummyHash, _ = HashPassword("sendeplan-timing")

func hashSecret(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// CheckPassword says what is wrong with a new password, nil if nothing.
func CheckPassword(p string) error {
	if len([]rune(p)) < MinPassword {
		return fmt.Errorf("the password needs at least %d characters", MinPassword)
	}
	return nil
}

// Caller is who sent a request.
type Caller struct {
	User        store.User
	SessionHash string
	Guest       bool // not signed in, let in by the guest access setting
}

// GuestName is the name a guest has in the API and on the status page.
const GuestName = "guest"

type ctxKey int

const (
	callerKey ctxKey = iota
	requestKey
)

// CallerFrom is the signed-in caller, nil without a session.
func CallerFrom(ctx context.Context) *Caller {
	c, _ := ctx.Value(callerKey).(*Caller)
	return c
}

// RequestInfo is what handlers need of the HTTP request: where it came
// from and whether the browser reached us over HTTPS.
type RequestInfo struct {
	RemoteIP string
	Secure   bool
}

func RequestFrom(ctx context.Context) RequestInfo {
	r, _ := ctx.Value(requestKey).(RequestInfo)
	return r
}

type Auth struct {
	st      *store.Store
	limiter *limiter
	policy  atomic.Pointer[policy]
}

// policy is the part of the settings each request needs: who comes in
// without signing in, and whose X-Forwarded-For to believe.
type policy struct {
	guests    string
	guestNets []*net.IPNet
	proxies   []*net.IPNet
}

func New(st *store.Store) *Auth {
	a := &Auth{st: st, limiter: newLimiter(10, 15*time.Minute)}
	a.SetPolicy(store.DefaultSettings())
	return a
}

// SetPolicy takes guest access and trusted proxies from the settings, at
// start and after every change. Entries that are no network are skipped
// (the API refuses to save them).
func (a *Auth) SetPolicy(st store.Settings) {
	nets, _ := ParseNets(st.GuestNetworks)
	proxies, _ := ParseNets(st.TrustedProxies)
	a.policy.Store(&policy{guests: st.GuestAccess, guestNets: nets, proxies: proxies})
}

// ParseNets reads networks like 192.168.1.0/24; a bare address is one host.
// It returns the good ones and the first error.
func ParseNets(in []string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	var first error
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			if ip := net.ParseIP(s); ip != nil {
				if ip.To4() != nil {
					s += "/32"
				} else {
					s += "/128"
				}
			}
		}
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			if first == nil {
				first = fmt.Errorf("not a network: %s (e.g. 192.168.1.0/24)", strings.TrimSpace(s))
			}
			continue
		}
		out = append(out, n)
	}
	return out, first
}

func inNets(nets []*net.IPNet, ip net.IP) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP is the client's address: the peer's, or behind trusted proxies
// the last address in X-Forwarded-For that is not one of them.
func (p *policy) clientIP(r *http.Request) string {
	addr := remoteIP(r)
	ip := net.ParseIP(addr)
	if ip == nil || !inNets(p.proxies, ip) {
		return addr
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if h == "" {
			continue
		}
		hip := net.ParseIP(h)
		if hip == nil {
			break // garbage: stop believing the header
		}
		addr = hip.String()
		if !inNets(p.proxies, hip) {
			break
		}
	}
	return addr
}

// guest says whether a client at addr may use the guide without signing in.
func (p *policy) guest(addr string) bool {
	switch p.guests {
	case store.GuestAll:
		return true
	case store.GuestNetworks:
		ip := net.ParseIP(addr)
		return ip != nil && inNets(p.guestNets, ip)
	}
	return false
}

var (
	ErrBadLogin = errors.New("wrong name or password")
	ErrTooMany  = errors.New("too many failed sign-ins, try again later")
)

// Login checks name and password and starts a session. It returns the
// cookie to set.
func (a *Auth) Login(ctx context.Context, name, password string) (store.User, *http.Cookie, error) {
	ri := RequestFrom(ctx)
	if !a.limiter.allow(ri.RemoteIP) {
		return store.User{}, nil, ErrTooMany
	}
	u, err := a.st.User(ctx, strings.TrimSpace(name))
	if errors.Is(err, store.ErrNotFound) {
		VerifyPassword(dummyHash, password)
		a.limiter.fail(ri.RemoteIP)
		return store.User{}, nil, ErrBadLogin
	}
	if err != nil {
		return store.User{}, nil, err
	}
	if !VerifyPassword(u.PasswordHash, password) {
		a.limiter.fail(ri.RemoteIP)
		return store.User{}, nil, ErrBadLogin
	}
	a.limiter.reset(ri.RemoteIP)
	id := store.NewKey()
	now := time.Now().UTC()
	if err := a.st.CreateSession(ctx, hashSecret(id), store.Session{User: u.Name, Created: now, Expires: now.Add(sessionTTL)}); err != nil {
		return store.User{}, nil, err
	}
	_ = a.st.TouchLogin(ctx, u.Name, now)
	u.LastLogin = now
	return u, a.cookie(id, ri.Secure, sessionTTL), nil
}

// Logout ends the caller's session and returns the cookie that clears it.
func (a *Auth) Logout(ctx context.Context) *http.Cookie {
	if c := CallerFrom(ctx); c != nil {
		_ = a.st.DeleteSession(ctx, c.SessionHash)
	}
	return a.cookie("", RequestFrom(ctx).Secure, -1)
}

func (a *Auth) cookie(value string, secure bool, ttl time.Duration) *http.Cookie {
	c := &http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
	if ttl < 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(ttl.Seconds())
	}
	return c
}

// session finds the caller of a request by the cookie; nil when there is
// none or it expired. A session used after a day is extended.
func (a *Auth) session(r *http.Request) *Caller {
	ck, err := r.Cookie(CookieName)
	if err != nil || ck.Value == "" {
		return nil
	}
	h := hashSecret(ck.Value)
	sess, err := a.st.Session(r.Context(), h)
	if err != nil || time.Now().After(sess.Expires) {
		return nil
	}
	u, err := a.st.User(r.Context(), sess.User)
	if err != nil {
		return nil
	}
	if time.Until(sess.Expires) < sessionTTL-24*time.Hour {
		_ = a.st.ExtendSession(r.Context(), h, time.Now().UTC().Add(sessionTTL))
	}
	return &Caller{User: u, SessionHash: h}
}

// Middleware finds the caller of every request and refuses API calls a
// browser sends from another site.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pol := a.policy.Load()
		ri := RequestInfo{RemoteIP: pol.clientIP(r), Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")}
		ctx := context.WithValue(r.Context(), requestKey, ri)
		if strings.HasPrefix(r.URL.Path, "/api/") && !sameOrigin(r) {
			http.Error(w, "cross-site request", http.StatusForbidden)
			return
		}
		if c := a.session(r); c != nil {
			ctx = context.WithValue(ctx, callerKey, c)
		} else if pol.guest(ri.RemoteIP) {
			ctx = context.WithValue(ctx, callerKey, &Caller{User: store.User{Name: GuestName, Role: store.RoleViewer}, Guest: true})
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// sameOrigin: a browser names the page's origin; it must be this host.
// Clients without an Origin header (curl, players) pass.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	if u.Host == r.Host {
		return true
	}
	fh := r.Header.Get("X-Forwarded-Host")
	return fh != "" && u.Host == fh
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// FeedAccess says whether a request may read a feed: a signed-in user, the
// feed key in ?key=, or a client in one of the networks.
func FeedAccess(r *http.Request, key string, networks []string) bool {
	if CallerFrom(r.Context()) != nil {
		return true
	}
	if k := r.URL.Query().Get("key"); k != "" && key != "" && subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 {
		return true
	}
	addr := RequestFrom(r.Context()).RemoteIP
	if addr == "" {
		addr = remoteIP(r)
	}
	ip := net.ParseIP(addr)
	if ip == nil {
		return false
	}
	nets, _ := ParseNets(networks)
	return inNets(nets, ip)
}

// limiter counts failed sign-ins per address.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, fails: map[string][]time.Time{}}
}

func (l *limiter) recent(ip string, now time.Time) []time.Time {
	f := l.fails[ip]
	i := 0
	for i < len(f) && now.Sub(f[i]) > l.window {
		i++
	}
	f = f[i:]
	if len(f) == 0 {
		delete(l.fails, ip)
	} else {
		l.fails[ip] = f
	}
	return f
}

func (l *limiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(ip, time.Now())) < l.max
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[ip] = append(l.recent(ip, time.Now()), time.Now())
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
}
