package server_test

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/avrilogic/sendeplan/gen/sendeplan/v1"
	"github.com/avrilogic/sendeplan/gen/sendeplan/v1/sendeplanv1connect"
	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/live"
	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/server"
	"github.com/avrilogic/sendeplan/internal/store"
	"github.com/avrilogic/sendeplan/internal/tvlink"
)

// fakeSource is a line-up of three channels, the third only encrypted,
// with an hourly programme.
type fakeSource struct{}

func (fakeSource) Channels(context.Context) ([]magentatv.Channel, error) {
	stream := func(group string, hd, enc bool) magentatv.Stream {
		return magentatv.Stream{Name: group, Source: "87.141.215.251", Group: group, Port: 10000, HD: hd, Encrypted: enc}
	}
	return []magentatv.Channel{
		{ID: "300", Number: "3", Name: "Pay TV", Streams: []magentatv.Stream{stream("232.0.0.3", true, true)}},
		{ID: "100", Number: "1", Name: "Das Erste", Logo: "https://example.org/1.png",
			Streams: []magentatv.Stream{stream("232.0.0.1", false, false), stream("232.0.1.1", true, false)}},
		{ID: "200", Number: "2", Name: "ZDF", Streams: []magentatv.Stream{stream("232.0.0.2", false, false)}},
	}, nil
}

var titles = []string{"Tagesschau", "Tatort", "Wetter", "Sportschau"}

func (fakeSource) Programmes(_ context.Context, id string, from, to time.Time) ([]magentatv.Programme, error) {
	var out []magentatv.Programme
	for t := from.Truncate(time.Hour); t.Before(to); t = t.Add(time.Hour) {
		n := t.Unix() / 3600
		out = append(out, magentatv.Programme{
			ID: fmt.Sprintf("%s-%d", id, n), Title: titles[n%int64(len(titles))], Start: t, Stop: t.Add(time.Hour),
			Genres: []string{"Nachrichten"}, Description: "Mörder gesucht in " + id,
		})
	}
	return out, nil
}

type env struct {
	url   string
	store *store.Store
	guide *guide.Guide
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(dir + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, u := range []struct {
		name string
		role int
	}{{"ada", store.RoleAdmin}, {"tom", store.RoleViewer}} {
		h, _ := auth.HashPassword(u.name + "-password")
		if err := st.CreateUser(ctx, store.User{Name: u.name, PasswordHash: h, Role: u.role, Created: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := st.Settings(ctx)
	s.GuideDays = 2
	_ = st.SaveSettings(ctx, s)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	g := guide.New(fakeSource{}, st, dir, log)
	if err := g.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if run := g.RunOnce(ctx, "test"); run.Error != "" || run.Channels != 2 {
		t.Fatalf("fetch: %+v", run)
	}
	srv := &server.Server{Store: st, Guide: g, Link: tvlink.New(st, g, log), Live: live.New("/nonexistent/ffmpeg", 3, log),
		Auth: auth.New(st), UI: fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}, "_app/immutable/a.js": {Data: []byte("x")}},
		Version: "test", Log: log}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &env{url: ts.URL, store: st, guide: g}
}

// client is a browser with its own cookies.
type client struct {
	http   *http.Client
	auth   sendeplanv1connect.AuthServiceClient
	guide  sendeplanv1connect.GuideServiceClient
	users  sendeplanv1connect.UserServiceClient
	lineup sendeplanv1connect.ChannelAdminServiceClient
	rec    sendeplanv1connect.RecordingServiceClient
	set    sendeplanv1connect.SettingsServiceClient
}

func (e *env) client(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar}
	api := e.url + "/api"
	return &client{http: hc,
		auth:   sendeplanv1connect.NewAuthServiceClient(hc, api),
		guide:  sendeplanv1connect.NewGuideServiceClient(hc, api),
		users:  sendeplanv1connect.NewUserServiceClient(hc, api),
		lineup: sendeplanv1connect.NewChannelAdminServiceClient(hc, api),
		rec:    sendeplanv1connect.NewRecordingServiceClient(hc, api),
		set:    sendeplanv1connect.NewSettingsServiceClient(hc, api)}
}

func (c *client) login(t *testing.T, name string) {
	t.Helper()
	if _, err := c.auth.Login(context.Background(), connect.NewRequest(&v1.LoginRequest{Name: name, Password: name + "-password"})); err != nil {
		t.Fatalf("login %s: %v", name, err)
	}
}

func code(err error) connect.Code {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Code()
	}
	return 0
}

func TestSignInAndRoles(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.client(t)

	if _, err := c.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{})); code(err) != connect.CodeUnauthenticated {
		t.Fatalf("anonymous ListChannels: %v", err)
	}
	if _, err := c.auth.Login(ctx, connect.NewRequest(&v1.LoginRequest{Name: "tom", Password: "wrong"})); code(err) != connect.CodeUnauthenticated {
		t.Fatalf("wrong password: %v", err)
	}

	c.login(t, "tom")
	ch, err := c.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	// No ffmpeg here: nothing to watch in the browser.
	if got := len(ch.Msg.Channels); got != 2 || ch.Msg.Channels[0].Name != "Das Erste" || !ch.Msg.Channels[0].Hd ||
		ch.Msg.Channels[0].Watchable {
		t.Fatalf("channels: %v", ch.Msg.Channels)
	}
	if _, err := c.users.ListUsers(ctx, connect.NewRequest(&v1.ListUsersRequest{})); code(err) != connect.CodePermissionDenied {
		t.Fatalf("viewer ListUsers: %v", err)
	}
	if _, err := c.rec.Record(ctx, connect.NewRequest(&v1.RecordRequest{ChannelId: "100", ProgrammeId: "x"})); code(err) != connect.CodePermissionDenied {
		t.Fatalf("viewer Record: %v", err)
	}

	if _, err := c.auth.Logout(ctx, connect.NewRequest(&v1.LogoutRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{})); code(err) != connect.CodeUnauthenticated {
		t.Fatalf("after logout: %v", err)
	}
}

func TestGuideQueries(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.client(t)
	c.login(t, "tom")

	now, err := c.guide.Now(ctx, connect.NewRequest(&v1.NowRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(now.Msg.Entries) != 2 || now.Msg.Entries[0].Current == nil || now.Msg.Entries[0].Next == nil {
		t.Fatalf("now: %v", now.Msg.Entries)
	}

	s, err := c.guide.Search(ctx, connect.NewRequest(&v1.SearchRequest{Query: "tatort", Limit: 5}))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Msg.Hits) != 5 || !s.Msg.Truncated {
		t.Fatalf("search tatort: %d hits, truncated %v", len(s.Msg.Hits), s.Msg.Truncated)
	}
	for _, h := range s.Msg.Hits {
		if h.Title != "Tatort" {
			t.Fatalf("hit %q", h.Title)
		}
	}
	// Folded: "morder" finds "Mörder", but only in descriptions.
	if s, _ := c.guide.Search(ctx, connect.NewRequest(&v1.SearchRequest{Query: "morder"})); len(s.Msg.Hits) != 0 {
		t.Fatalf("descriptions searched without asking: %d", len(s.Msg.Hits))
	}
	if s, _ := c.guide.Search(ctx, connect.NewRequest(&v1.SearchRequest{Query: "morder 200", Descriptions: true})); len(s.Msg.Hits) == 0 {
		t.Fatal("folded search in descriptions found nothing")
	}

	p := s.Msg.Hits[0]
	got, err := c.guide.GetProgramme(ctx, connect.NewRequest(&v1.GetProgrammeRequest{ChannelId: p.ChannelId, Id: p.Id}))
	if err != nil || got.Msg.Programme.Title != "Tatort" || len(got.Msg.OtherDates) == 0 {
		t.Fatalf("GetProgramme: %v, %v", got, err)
	}
	if _, err := c.guide.GetProgramme(ctx, connect.NewRequest(&v1.GetProgrammeRequest{ChannelId: "100", Id: "nope"})); code(err) != connect.CodeNotFound {
		t.Fatalf("unknown programme: %v", err)
	}
}

func TestAdmin(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.client(t)
	c.login(t, "ada")

	if _, err := c.users.CreateUser(ctx, connect.NewRequest(&v1.CreateUserRequest{Name: "eve", Password: "eve-password", Role: v1.Role_ROLE_VIEWER})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.users.CreateUser(ctx, connect.NewRequest(&v1.CreateUserRequest{Name: "eve", Password: "eve-password", Role: v1.Role_ROLE_VIEWER})); code(err) != connect.CodeAlreadyExists {
		t.Fatalf("second eve: %v", err)
	}
	if _, err := c.users.CreateUser(ctx, connect.NewRequest(&v1.CreateUserRequest{Name: "short", Password: "123", Role: v1.Role_ROLE_VIEWER})); code(err) != connect.CodeInvalidArgument {
		t.Fatalf("short password: %v", err)
	}
	if _, err := c.users.DeleteUser(ctx, connect.NewRequest(&v1.DeleteUserRequest{Name: "ada"})); code(err) != connect.CodeFailedPrecondition {
		t.Fatalf("delete yourself: %v", err)
	}
	eve := e.client(t)
	eve.login(t, "eve")

	// Switching the encrypted channel on puts it in the guide.
	if _, err := c.lineup.SetEnabled(ctx, connect.NewRequest(&v1.SetEnabledRequest{Ids: []string{"300"}, Enabled: true})); err != nil {
		t.Fatal(err)
	}
	ch, _ := c.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{}))
	if len(ch.Msg.Channels) != 3 || ch.Msg.Channels[2].Watchable {
		t.Fatalf("after switching on: %v", ch.Msg.Channels)
	}
	l, err := c.lineup.ListLineup(ctx, connect.NewRequest(&v1.ListLineupRequest{}))
	if err != nil || len(l.Msg.Channels) != 3 || !l.Msg.Channels[2].Enabled {
		t.Fatalf("lineup: %v, %v", l, err)
	}
}

func TestFeedsAndPages(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	get := func(path string, hdr ...string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", e.url+path, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		r, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var body io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			body, _ = gzip.NewReader(r.Body)
		}
		b, _ := io.ReadAll(body)
		return r, string(b)
	}

	// The test client comes from 127.0.0.1, which the defaults let in.
	r, doc := get("/guide.xml", "Accept-Encoding", "gzip")
	if r.StatusCode != 200 || r.Header.Get("Content-Encoding") != "gzip" ||
		!strings.Contains(doc, `<channel id="100.telekom.de">`) || strings.Contains(doc, "300.telekom.de") {
		t.Fatalf("guide.xml: %d %q…", r.StatusCode, doc[:min(len(doc), 200)])
	}
	_, m3u := get("/playlist.m3u")
	if !strings.HasPrefix(m3u, "#EXTM3U") || !strings.Contains(m3u, "rtp://87.141.215.251@232.0.1.1:10000") ||
		!strings.Contains(m3u, `tvg-id="100.telekom.de"`) {
		t.Fatalf("playlist: %s", m3u)
	}

	// From elsewhere only with the key.
	s, _ := e.store.Settings(ctx)
	s.FeedNetworks = nil
	_ = e.store.SaveSettings(ctx, s)
	if r, _ := get("/guide.xml"); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without key: %d", r.StatusCode)
	}
	if r, _ := get("/playlist.m3u?key=" + s.FeedKey); r.StatusCode != 200 {
		t.Fatalf("with key: %d", r.StatusCode)
	}
	_, m3u = get("/playlist.m3u?streams=http&key=" + s.FeedKey)
	if !strings.Contains(m3u, e.url+"/stream/100?key="+s.FeedKey) {
		t.Fatalf("http playlist: %s", m3u)
	}

	// Another site's page may not call the API.
	req, _ := http.NewRequest("POST", e.url+"/api/sendeplan.v1.AuthService/Login", strings.NewReader(`{"name":"ada","password":"ada-password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site login: %v %v", r, err)
	}

	// The app: files as they are, every other path its index.
	if r, body := get("/grid"); r.StatusCode != 200 || body != "<html>app</html>" {
		t.Fatalf("/grid: %d %q", r.StatusCode, body)
	}
	if r, _ := get("/_app/immutable/a.js"); !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("immutable: %q", r.Header.Get("Cache-Control"))
	}
	// Watching in the browser needs a session.
	if r, _ := get("/live/100"); r.StatusCode != http.StatusUnauthorized && r.StatusCode != http.StatusForbidden {
		t.Fatalf("/live without session: %d", r.StatusCode)
	}
}

func TestGuests(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	admin := e.client(t)
	admin.login(t, "ada")
	anon := e.client(t)

	if _, err := anon.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{})); code(err) != connect.CodeUnauthenticated {
		t.Fatalf("guests off: %v", err)
	}
	got, err := admin.set.GetSettings(ctx, connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil || got.Msg.ClientAddress != "127.0.0.1" {
		t.Fatalf("GetSettings: %v, %v", got, err)
	}
	st := got.Msg.Settings
	st.GuestAccess = v1.GuestAccess_GUEST_ACCESS_NETWORKS
	st.GuestNetworks = []string{"not a network"}
	if _, err := admin.set.UpdateSettings(ctx, connect.NewRequest(&v1.UpdateSettingsRequest{Settings: st})); code(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad guest network: %v", err)
	}
	st.GuestNetworks = []string{"127.0.0.1"}
	if _, err := admin.set.UpdateSettings(ctx, connect.NewRequest(&v1.UpdateSettingsRequest{Settings: st})); err != nil {
		t.Fatal(err)
	}

	me, err := anon.auth.WhoAmI(ctx, connect.NewRequest(&v1.WhoAmIRequest{}))
	if err != nil || !me.Msg.User.Guest || me.Msg.User.Role != v1.Role_ROLE_VIEWER {
		t.Fatalf("guest WhoAmI: %v, %v", me, err)
	}
	if ch, err := anon.guide.ListChannels(ctx, connect.NewRequest(&v1.ListChannelsRequest{})); err != nil || len(ch.Msg.Channels) != 2 {
		t.Fatalf("guest ListChannels: %v", err)
	}
	if _, err := anon.users.ListUsers(ctx, connect.NewRequest(&v1.ListUsersRequest{})); code(err) != connect.CodePermissionDenied {
		t.Fatalf("guest ListUsers: %v", err)
	}
	if _, err := anon.auth.ChangePassword(ctx, connect.NewRequest(&v1.ChangePasswordRequest{CurrentPassword: "", NewPassword: "whatever-long"})); code(err) != connect.CodeFailedPrecondition {
		t.Fatalf("guest ChangePassword: %v", err)
	}
	// Signing in still works and wins over the guest.
	anon.login(t, "tom")
	if me, _ := anon.auth.WhoAmI(ctx, connect.NewRequest(&v1.WhoAmIRequest{})); me.Msg.User.Guest || me.Msg.User.Name != "tom" {
		t.Fatalf("after sign-in: %v", me.Msg.User)
	}
}

// A tvheadend that stops answering (it did, after a recording failed to
// start) must not hold up the guide: the pages show the recordings as last
// known and read them again in the background.
func TestHungTvheadend(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	hang := make(chan struct{})
	tvh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-hang:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(tvh.Close)
	t.Cleanup(func() { close(hang) })
	s, _ := e.store.Settings(ctx)
	s.TVH.URL = tvh.URL
	if err := e.store.SaveSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	c := e.client(t)
	c.login(t, "tom")
	for i, limit := range []time.Duration{3 * time.Second, 500 * time.Millisecond} {
		start := time.Now()
		if _, err := c.guide.Now(ctx, connect.NewRequest(&v1.NowRequest{})); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took > limit {
			t.Fatalf("Now #%d took %v with tvheadend hanging", i+1, took)
		}
	}
}
