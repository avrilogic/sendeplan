package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestUsersKeepAnAdmin(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Now()
	if err := st.CreateUser(ctx, User{Name: "ada", PasswordHash: "h", Role: RoleAdmin, Created: now}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUser(ctx, User{Name: "ada", PasswordHash: "h", Role: RoleViewer, Created: now}); !errors.Is(err, ErrExists) {
		t.Fatalf("second ada: %v, want ErrExists", err)
	}
	if err := st.UpdateUser(ctx, "ada", RoleViewer, ""); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote the last admin: %v, want ErrLastAdmin", err)
	}
	if err := st.DeleteUser(ctx, "ada"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete the last admin: %v, want ErrLastAdmin", err)
	}
	if err := st.UpdateUser(ctx, "nobody", RoleAdmin, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update nobody: %v, want ErrNotFound", err)
	}

	// With a second admin the first may go.
	if err := st.CreateUser(ctx, User{Name: "bob", PasswordHash: "h", Role: RoleAdmin, Created: now}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateUser(ctx, "ada", RoleViewer, ""); err != nil {
		t.Fatal(err)
	}
	n, admins, err := st.CountUsers(ctx)
	if err != nil || n != 2 || admins != 1 {
		t.Fatalf("CountUsers = %d, %d, %v; want 2, 1", n, admins, err)
	}
	if err := st.DeleteUser(ctx, "ada"); err != nil {
		t.Fatal(err)
	}
}

func TestNewPasswordEndsSessions(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Now()
	if err := st.CreateUser(ctx, User{Name: "ada", PasswordHash: "h", Role: RoleViewer, Created: now}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession(ctx, "s1", Session{User: "ada", Created: now, Expires: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Session(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateUser(ctx, "ada", 0, "h2"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Session(ctx, "s1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session after a new password: %v, want ErrNotFound", err)
	}
	u, err := st.User(ctx, "ada")
	if err != nil || u.PasswordHash != "h2" || u.Role != RoleViewer {
		t.Fatalf("User = %+v, %v", u, err)
	}
}

func TestPruneSessions(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	now := time.Now()
	_ = st.CreateUser(ctx, User{Name: "ada", PasswordHash: "h", Role: RoleViewer, Created: now})
	_ = st.CreateSession(ctx, "old", Session{User: "ada", Created: now.Add(-2 * time.Hour), Expires: now.Add(-time.Hour)})
	_ = st.CreateSession(ctx, "new", Session{User: "ada", Created: now, Expires: now.Add(time.Hour)})
	if err := st.PruneSessions(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Session(ctx, "old"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session kept: %v", err)
	}
	if _, err := st.Session(ctx, "new"); err != nil {
		t.Errorf("live session gone: %v", err)
	}
}

func TestSettingsMakeAFeedKey(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	a, err := st.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.FeedKey) != 32 || a.GuideDays != 14 || !a.TVH.Logos {
		t.Fatalf("defaults = %+v", a)
	}
	b, _ := st.Settings(ctx)
	if b.FeedKey != a.FeedKey {
		t.Fatal("the feed key changed between reads")
	}
	a.GuideDays = 7
	a.TVH.Password = "secret"
	if err := st.SaveSettings(ctx, a); err != nil {
		t.Fatal(err)
	}
	c, _ := st.Settings(ctx)
	if c.GuideDays != 7 || c.TVH.Password != "secret" || c.FeedKey != a.FeedKey {
		t.Fatalf("saved = %+v", c)
	}
}

func TestChannelsAndRuns(t *testing.T) {
	ctx := context.Background()
	st := open(t)
	if err := st.SetChannels(ctx, []string{"1", "2"}, true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetChannels(ctx, []string{"2"}, false); err != nil {
		t.Fatal(err)
	}
	c, err := st.ChannelChoice(ctx)
	if err != nil || !c["1"] || c["2"] || len(c) != 2 {
		t.Fatalf("ChannelChoice = %v, %v", c, err)
	}

	start := time.Now().Truncate(time.Second)
	for i := range 60 {
		if err := st.AddRun(ctx, Run{Start: start.Add(time.Duration(i) * time.Minute), Trigger: "test", Channels: i}); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := st.Runs(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != keepRuns || runs[0].Channels != 59 || !runs[0].Start.Equal(start.Add(59*time.Minute)) {
		t.Fatalf("runs: %d, newest %+v", len(runs), runs[0])
	}
}
