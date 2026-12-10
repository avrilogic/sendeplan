package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/avrilogic/sendeplan/internal/store"
)

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "correct horse") {
		t.Fatal("the right password fails")
	}
	if VerifyPassword(h, "correct horsE") || VerifyPassword("not a hash", "correct horse") {
		t.Fatal("a wrong password or hash passes")
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Fatal("two hashes of one password are equal: no salt")
	}
	if CheckPassword("short") == nil || CheckPassword("long enough") != nil {
		t.Fatal("CheckPassword")
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(3, time.Minute)
	for range 3 {
		if !l.allow("a") {
			t.Fatal("refused too early")
		}
		l.fail("a")
	}
	if l.allow("a") {
		t.Fatal("allowed after 3 failures")
	}
	if !l.allow("b") {
		t.Fatal("another address is refused")
	}
	l.reset("a")
	if !l.allow("a") {
		t.Fatal("refused after reset")
	}
}

func TestFeedAccess(t *testing.T) {
	req := func(addr, target string) *http.Request {
		r := httptest.NewRequest("GET", target, nil)
		r.RemoteAddr = addr
		return r
	}
	nets := []string{"192.168.1.0/24", "::1/128"}
	cases := []struct {
		r    *http.Request
		want bool
	}{
		{req("192.168.1.7:5000", "/guide.xml"), true},
		{req("[::1]:5000", "/guide.xml"), true},
		{req("10.0.0.1:5000", "/guide.xml"), false},
		{req("10.0.0.1:5000", "/guide.xml?key=secret"), true},
		{req("10.0.0.1:5000", "/guide.xml?key=wrong"), false},
	}
	for i, c := range cases {
		if got := FeedAccess(c.r, "secret", nets); got != c.want {
			t.Errorf("case %d (%s %s): %v, want %v", i, c.r.RemoteAddr, c.r.URL, got, c.want)
		}
	}
	// An empty key opens nothing.
	if FeedAccess(req("10.0.0.1:5000", "/guide.xml?key="), "", nil) {
		t.Error("empty key passes")
	}
	// A signed-in user always may.
	r := req("10.0.0.1:5000", "/guide.xml")
	r = r.WithContext(context.WithValue(r.Context(), callerKey, &Caller{User: store.User{Name: "ada"}}))
	if !FeedAccess(r, "secret", nil) {
		t.Error("signed-in user refused")
	}
}

func TestSameOrigin(t *testing.T) {
	r := httptest.NewRequest("POST", "http://tv.example/api/x", nil)
	if !sameOrigin(r) {
		t.Error("no Origin header refused")
	}
	r.Header.Set("Origin", "http://tv.example")
	if !sameOrigin(r) {
		t.Error("own origin refused")
	}
	r.Header.Set("Origin", "https://evil.example")
	if sameOrigin(r) {
		t.Error("other origin passes")
	}
	r.Header.Set("X-Forwarded-Host", "evil.example")
	if !sameOrigin(r) {
		t.Error("origin of the proxy's host refused")
	}
}

func TestAccessCoversEveryProcedure(t *testing.T) {
	// Unknown procedures are refused; a viewer must not reach admin ones.
	if _, ok := LevelOf("/sendeplan.v1.Nope/Nothing"); ok {
		t.Error("unknown procedure has a level")
	}
	for _, p := range []string{
		"/sendeplan.v1.UserService/CreateUser",
		"/sendeplan.v1.SettingsService/UpdateSettings",
		"/sendeplan.v1.RecordingService/Record",
	} {
		ctx := context.WithValue(context.Background(), callerKey, &Caller{User: store.User{Name: "v", Role: store.RoleViewer}})
		if err := Check(ctx, p); err == nil {
			t.Errorf("viewer may call %s", p)
		}
	}
	ctx := context.WithValue(context.Background(), callerKey, &Caller{User: store.User{Name: "v", Role: store.RoleViewer}})
	if err := Check(ctx, "/sendeplan.v1.GuideService/Now"); err != nil {
		t.Errorf("viewer may not read the guide: %v", err)
	}
	if err := Check(context.Background(), "/sendeplan.v1.GuideService/Now"); err == nil {
		t.Error("anonymous caller reads the guide")
	}
	if err := Check(context.Background(), "/sendeplan.v1.AuthService/Login"); err != nil {
		t.Errorf("anonymous caller may not sign in: %v", err)
	}
}

func TestProxiesAndGuests(t *testing.T) {
	a := New(nil)
	var got RequestInfo
	var caller *Caller
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, caller = RequestFrom(r.Context()), CallerFrom(r.Context())
	}))
	do := func(peer, xff string) {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = peer
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		got, caller = RequestInfo{}, nil
		h.ServeHTTP(httptest.NewRecorder(), r)
	}

	st := store.DefaultSettings() // proxies: loopback
	st.GuestAccess = store.GuestNetworks
	st.GuestNetworks = []string{"192.168.1.0/24", "10.0.0.9"}
	a.SetPolicy(st)
	cases := []struct {
		peer, xff, ip string
		guest         bool
	}{
		{"127.0.0.1:1", "192.168.1.5", "192.168.1.5", true},
		{"127.0.0.1:1", "203.0.113.1, 192.168.1.5", "192.168.1.5", true}, // the left part is the client's word
		{"127.0.0.1:1", "192.168.1.5, 203.0.113.1", "203.0.113.1", false},
		{"127.0.0.1:1", "", "127.0.0.1", false},
		{"203.0.113.7:1", "192.168.1.5", "203.0.113.7", false}, // not a trusted proxy
		{"192.168.1.7:1", "", "192.168.1.7", true},
		{"10.0.0.9:1", "", "10.0.0.9", true}, // a bare address is one host
		{"127.0.0.1:1", "junk", "127.0.0.1", false},
	}
	for _, c := range cases {
		do(c.peer, c.xff)
		if got.RemoteIP != c.ip || (caller != nil) != c.guest {
			t.Errorf("%s xff %q: ip %s guest %v, want %s %v", c.peer, c.xff, got.RemoteIP, caller != nil, c.ip, c.guest)
		}
		if caller != nil && (!caller.Guest || caller.User.Role != store.RoleViewer) {
			t.Errorf("guest caller = %+v", caller)
		}
	}

	st.GuestAccess = store.GuestAll
	a.SetPolicy(st)
	if do("203.0.113.7:1", ""); caller == nil {
		t.Error("guest access all: refused")
	}
	st.GuestAccess = store.GuestOff
	a.SetPolicy(st)
	if do("192.168.1.7:1", ""); caller != nil {
		t.Error("guest access off: let in")
	}
	if _, err := ParseNets([]string{"192.168.1.0/24", "nope"}); err == nil {
		t.Error("ParseNets took nope")
	}
}
