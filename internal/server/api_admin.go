package server

import (
	"context"
	"net/url"
	"strings"

	"connectrpc.com/connect"

	v1 "github.com/avrilogic/sendeplan/gen/sendeplan/v1"
	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/store"
)

func (s *Server) ListLineup(ctx context.Context, _ *connect.Request[v1.ListLineupRequest]) (*connect.Response[v1.ListLineupResponse], error) {
	d := s.Guide.Data()
	paired := map[string]string{}
	if s.Link.On(ctx) {
		paired = s.Link.PairedNames(ctx)
	}
	out := &v1.ListLineupResponse{}
	for i := range d.Lineup {
		c := &d.Lineup[i]
		lc := &v1.LineupChannel{Id: c.ID, Number: int32(guide.Number(c.Number)), Name: c.Name, Logo: c.Logo,
			Enabled: s.Guide.Enabled(c), Programmes: int32(len(d.Progs[c.ID])), TvheadendChannel: paired[c.ID],
			Error: d.Errors[c.ID]}
		if lc.Number == 1<<30 {
			lc.Number = 0
		}
		for _, st := range c.Streams {
			lc.Streams = append(lc.Streams, &v1.Stream{Name: st.Name, Url: st.URL(), Hd: st.HD, Encrypted: st.Encrypted,
				BitrateKbps: int32(st.Bitrate)})
		}
		out.Channels = append(out.Channels, lc)
	}
	return connect.NewResponse(out), nil
}

func (s *Server) SetEnabled(ctx context.Context, req *connect.Request[v1.SetEnabledRequest]) (*connect.Response[v1.SetEnabledResponse], error) {
	if len(req.Msg.Ids) == 0 {
		return nil, invalid("no channels given")
	}
	for _, id := range req.Msg.Ids {
		if s.Guide.Channel(id) == nil {
			return nil, notFound("no such channel: " + id)
		}
	}
	if err := s.Guide.SetEnabled(ctx, req.Msg.Ids, req.Msg.Enabled); err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&v1.SetEnabledResponse{}), nil
}

var guestAccess = map[string]v1.GuestAccess{
	store.GuestOff: v1.GuestAccess_GUEST_ACCESS_OFF, store.GuestNetworks: v1.GuestAccess_GUEST_ACCESS_NETWORKS,
	store.GuestAll: v1.GuestAccess_GUEST_ACCESS_ALL,
}

func settingsProto(st store.Settings) *v1.Settings {
	ga, ok := guestAccess[st.GuestAccess]
	if !ok {
		ga = v1.GuestAccess_GUEST_ACCESS_OFF
	}
	return &v1.Settings{
		GuideDays: int32(st.GuideDays), RefreshHours: int32(st.RefreshHours), LiveMax: int32(st.LiveMax),
		FeedNetworks: st.FeedNetworks, FeedKey: st.FeedKey,
		Tvheadend: &v1.TvheadendSettings{Url: st.TVH.URL, Username: st.TVH.Username, PasswordSet: st.TVH.Password != "",
			XmltvSocket: st.TVH.XMLTVSocket, Logos: st.TVH.Logos},
		GuestAccess: ga, GuestNetworks: st.GuestNetworks, TrustedProxies: st.TrustedProxies,
	}
}

// nets checks a list of networks from the UI and drops empty lines.
func nets(what string, in []string) ([]string, error) {
	var out []string
	for _, n := range in {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	if _, err := auth.ParseNets(out); err != nil {
		return nil, invalid(what + ": " + err.Error())
	}
	return out, nil
}

func (s *Server) GetSettings(ctx context.Context, _ *connect.Request[v1.GetSettingsRequest]) (*connect.Response[v1.GetSettingsResponse], error) {
	st, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.GetSettingsResponse{Settings: settingsProto(st), ClientAddress: auth.RequestFrom(ctx).RemoteIP}), nil
}

// tvhConfig checks the tvheadend part of a request; an empty password
// keeps the saved one.
func tvhConfig(in *v1.TvheadendSettings, saved store.TVHConfig) (store.TVHConfig, error) {
	if in == nil {
		return saved, nil
	}
	cfg := store.TVHConfig{URL: strings.TrimRight(strings.TrimSpace(in.Url), "/"), Username: strings.TrimSpace(in.Username),
		Password: in.Password, XMLTVSocket: strings.TrimSpace(in.XmltvSocket), Logos: in.Logos}
	if cfg.URL != "" {
		u, err := url.Parse(cfg.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return cfg, invalid("the tvheadend address is a URL like http://127.0.0.1:9981")
		}
	}
	if cfg.Password == "" && cfg.URL == saved.URL && cfg.Username == saved.Username {
		cfg.Password = saved.Password
	}
	if cfg.XMLTVSocket != "" && !strings.HasPrefix(cfg.XMLTVSocket, "/") {
		return cfg, invalid("the XMLTV socket is an absolute path")
	}
	return cfg, nil
}

func (s *Server) UpdateSettings(ctx context.Context, req *connect.Request[v1.UpdateSettingsRequest]) (*connect.Response[v1.UpdateSettingsResponse], error) {
	in := req.Msg.Settings
	if in == nil {
		return nil, invalid("no settings given")
	}
	old, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	st := old
	if in.GuideDays < 1 || in.GuideDays > 21 {
		return nil, invalid("days ahead: 1 to 21")
	}
	if in.RefreshHours < 1 || in.RefreshHours > 48 {
		return nil, invalid("hours between fetches: 1 to 48")
	}
	if in.LiveMax < 0 || in.LiveMax > 16 {
		return nil, invalid("streams at once: 0 to 16")
	}
	st.GuideDays, st.RefreshHours, st.LiveMax = int(in.GuideDays), int(in.RefreshHours), int(in.LiveMax)
	if st.FeedNetworks, err = nets("feeds", in.FeedNetworks); err != nil {
		return nil, err
	}
	if st.GuestNetworks, err = nets("guests", in.GuestNetworks); err != nil {
		return nil, err
	}
	if st.TrustedProxies, err = nets("proxies", in.TrustedProxies); err != nil {
		return nil, err
	}
	st.GuestAccess = store.GuestOff
	for k, v := range guestAccess {
		if v == in.GuestAccess {
			st.GuestAccess = k
		}
	}
	if st.GuestAccess == store.GuestNetworks && len(st.GuestNetworks) == 0 {
		return nil, invalid("guests: name at least one network")
	}
	if st.TVH, err = tvhConfig(in.Tvheadend, old.TVH); err != nil {
		return nil, err
	}
	if err := s.Store.SaveSettings(ctx, st); err != nil {
		return nil, internal(err)
	}
	s.Live.SetMax(st.LiveMax)
	s.Auth.SetPolicy(st)
	if st.GuideDays != old.GuideDays || st.TVH != old.TVH {
		s.Guide.Trigger("settings")
	}
	return connect.NewResponse(&v1.UpdateSettingsResponse{Settings: settingsProto(st)}), nil
}

func (s *Server) TestTvheadend(ctx context.Context, req *connect.Request[v1.TestTvheadendRequest]) (*connect.Response[v1.TestTvheadendResponse], error) {
	saved, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := tvhConfig(req.Msg.Tvheadend, saved.TVH)
	if err != nil {
		return nil, err
	}
	if cfg.URL == "" {
		return nil, invalid("no address given")
	}
	chans, paired, socket, err := s.Link.Test(ctx, cfg)
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(&v1.TestTvheadendResponse{Channels: int32(chans), Paired: int32(paired), XmltvSocket: socket}), nil
}

func (s *Server) RotateFeedKey(ctx context.Context, _ *connect.Request[v1.RotateFeedKeyRequest]) (*connect.Response[v1.RotateFeedKeyResponse], error) {
	st, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	st.FeedKey = store.NewKey()
	if err := s.Store.SaveSettings(ctx, st); err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&v1.RotateFeedKeyResponse{FeedKey: st.FeedKey}), nil
}

func (s *Server) GetStatus(ctx context.Context, _ *connect.Request[v1.GetStatusRequest]) (*connect.Response[v1.GetStatusResponse], error) {
	st, err := s.settings(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := s.Store.Runs(ctx, 20)
	if err != nil {
		return nil, internal(err)
	}
	from, to, count := s.Guide.Span()
	out := &v1.Status{
		Version: s.Version, Running: s.Guide.Running(), NextRun: ts(s.Guide.NextRun()),
		Channels: int32(len(s.Guide.Channels())), Programmes: int32(count), GuideFrom: ts(from), GuideTo: ts(to),
		Ffmpeg: s.Live.Available(), Tvheadend: s.Link.Status(), FeedKey: st.FeedKey,
	}
	if st.TVH.URL != "" && out.Tvheadend == "" {
		out.Tvheadend = "not contacted yet"
	}
	for _, r := range runs {
		out.Runs = append(out.Runs, &v1.Run{Start: ts(r.Start), End: ts(r.End), Trigger: r.Trigger, Error: r.Error,
			Channels: int32(r.Channels), Programmes: int32(r.Programmes), Failed: int32(r.Failed), Pushed: r.Pushed})
	}
	for _, v := range s.Live.Viewers() {
		out.Viewers = append(out.Viewers, &v1.Viewer{Channel: v.Stream, User: v.User, Kind: v.Kind, Since: ts(v.Since), Bytes: v.Bytes})
	}
	return connect.NewResponse(&v1.GetStatusResponse{Status: out}), nil
}

func (s *Server) RefreshGuide(_ context.Context, _ *connect.Request[v1.RefreshGuideRequest]) (*connect.Response[v1.RefreshGuideResponse], error) {
	s.Guide.Trigger("manual")
	return connect.NewResponse(&v1.RefreshGuideResponse{}), nil
}
