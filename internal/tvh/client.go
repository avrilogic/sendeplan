// Package tvh talks to tvheadend: its JSON API (with digest or basic
// authentication) and the socket of its "External: XMLTV" grabber.
package tvh

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Channel is a tvheadend channel with what helps to find its guide.
type Channel struct {
	UUID     string
	Name     string
	Number   int
	Enabled  bool
	Services []string // service names, e.g. "Das Erste HD"
	EPGIDs   []string // EPG ids of the IPTV muxes (tvg-id of the playlist)
	URLs     []string // stream URLs of the IPTV muxes, e.g. rtp://src@group:port
	EPGGrab  []string // linked EPG grabber channels
}

// Client is a tvheadend API client.
type Client struct {
	URL      string
	User     string
	Password string
	HTTP     *http.Client

	mu     sync.Mutex
	digest *challenge // set after the first 401 asked for digest
	basic  bool       // set after the first 401 asked for basic
	nc     int
}

func New(base, user, password string) *Client {
	return &Client{URL: strings.TrimSuffix(base, "/"), User: user, Password: password,
		// Short: a page or a button waits on it (tvheadend can hang, e.g.
		// after a recording failed to start).
		HTTP: &http.Client{Timeout: 15 * time.Second}}
}

type challenge struct{ realm, nonce, opaque, qop string }

// get calls an API path with form values and decodes the JSON answer.
func (c *Client) get(ctx context.Context, path string, form url.Values, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		var body io.Reader
		method := http.MethodGet
		if form != nil {
			method = http.MethodPost
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
		if err != nil {
			return err
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		c.authorize(req, path)
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 {
			// Answer the challenge tvheadend sends: digest by default,
			// basic when it is set to plain authentication.
			h := res.Header.Get("WWW-Authenticate")
			c.mu.Lock()
			if ch := parseChallenge(h); ch != nil {
				c.digest, c.nc = ch, 0
			} else if strings.HasPrefix(strings.ToLower(h), "basic") {
				c.basic = true
			}
			c.mu.Unlock()
			continue
		}
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("tvheadend %s: HTTP %d", path, res.StatusCode)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(data, out)
	}
	return fmt.Errorf("tvheadend %s: not authorized (user %q)", path, c.User)
}

func (c *Client) authorize(req *http.Request, path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.User == "" {
		return
	}
	// Nothing is sent before tvheadend says how: in digest mode it answers
	// basic credentials with 403, not with a challenge.
	if c.digest == nil {
		if c.basic {
			req.SetBasicAuth(c.User, c.Password)
		}
		return
	}
	d := c.digest
	c.nc++
	nc := fmt.Sprintf("%08x", c.nc)
	cb := make([]byte, 8)
	_, _ = rand.Read(cb)
	cnonce := hex.EncodeToString(cb)
	ha1 := md5hex(c.User + ":" + d.realm + ":" + c.Password)
	ha2 := md5hex(req.Method + ":" + path)
	var resp, extra string
	if d.qop != "" {
		resp = md5hex(ha1 + ":" + d.nonce + ":" + nc + ":" + cnonce + ":auth:" + ha2)
		extra = fmt.Sprintf(`, qop=auth, nc=%s, cnonce="%s"`, nc, cnonce)
	} else {
		resp = md5hex(ha1 + ":" + d.nonce + ":" + ha2)
	}
	h := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s"%s`,
		c.User, d.realm, d.nonce, path, resp, extra)
	if d.opaque != "" {
		h += fmt.Sprintf(`, opaque="%s"`, d.opaque)
	}
	req.Header.Set("Authorization", h)
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func parseChallenge(h string) *challenge {
	if !strings.HasPrefix(strings.ToLower(h), "digest ") {
		return nil
	}
	ch := &challenge{}
	for _, part := range splitParams(h[len("digest "):]) {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "realm":
			ch.realm = v
		case "nonce":
			ch.nonce = v
		case "opaque":
			ch.opaque = v
		case "qop":
			for q := range strings.SplitSeq(v, ",") {
				if strings.TrimSpace(q) == "auth" {
					ch.qop = "auth"
				}
			}
		}
	}
	if ch.nonce == "" {
		return nil
	}
	return ch
}

// splitParams splits a=b, c="d, e" at the commas outside quotes.
func splitParams(s string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			cur.WriteRune(r)
		case r == ',' && !quoted:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(out, cur.String())
}

type grid[T any] struct {
	Entries []T `json:"entries"`
}

// Channels lists the channels with their services' names and EPG ids.
func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	var chans grid[struct {
		UUID     string   `json:"uuid"`
		Name     string   `json:"name"`
		Number   int      `json:"number"`
		Enabled  bool     `json:"enabled"`
		Services []string `json:"services"`
		EPGGrab  []string `json:"epggrab"`
	}]
	var svcs grid[struct {
		UUID string `json:"uuid"`
		Name string `json:"svcname"`
		Mux  string `json:"multiplex_uuid"`
	}]
	var muxes grid[struct {
		UUID  string `json:"uuid"`
		EPGID string `json:"iptv_epgid"`
		URL   string `json:"iptv_url"`
	}]
	all := url.Values{"limit": {"100000"}}
	if err := c.get(ctx, "/api/channel/grid", all, &chans); err != nil {
		return nil, err
	}
	if err := c.get(ctx, "/api/mpegts/service/grid", all, &svcs); err != nil {
		return nil, err
	}
	if err := c.get(ctx, "/api/mpegts/mux/grid", all, &muxes); err != nil {
		return nil, err
	}
	type mux struct{ epgid, url string }
	muxByID := map[string]mux{}
	for _, m := range muxes.Entries {
		muxByID[m.UUID] = mux{m.EPGID, m.URL}
	}
	type svc struct{ name, epgid, url string }
	svcByID := map[string]svc{}
	for _, s := range svcs.Entries {
		m := muxByID[s.Mux]
		svcByID[s.UUID] = svc{s.Name, m.epgid, m.url}
	}
	out := make([]Channel, 0, len(chans.Entries))
	for _, e := range chans.Entries {
		ch := Channel{UUID: e.UUID, Name: e.Name, Number: e.Number, Enabled: e.Enabled, EPGGrab: e.EPGGrab}
		for _, id := range e.Services {
			s, ok := svcByID[id]
			if !ok {
				continue
			}
			if s.name != "" {
				ch.Services = append(ch.Services, s.name)
			}
			if s.epgid != "" {
				ch.EPGIDs = append(ch.EPGIDs, s.epgid)
			}
			if s.url != "" {
				ch.URLs = append(ch.URLs, s.url)
			}
		}
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Number != out[j].Number {
			return out[i].Number < out[j].Number
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// MuxEPGIDs maps the URL of each IPTV mux to its EPG id (the playlist's
// tvg-id), "" for a mux without one.
func (c *Client) MuxEPGIDs(ctx context.Context) (map[string]string, error) {
	var muxes grid[struct {
		URL   string `json:"iptv_url"`
		EPGID string `json:"iptv_epgid"`
	}]
	if err := c.get(ctx, "/api/mpegts/mux/grid", url.Values{"limit": {"100000"}}, &muxes); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range muxes.Entries {
		if m.URL != "" {
			out[m.URL] = m.EPGID
		}
	}
	return out, nil
}

type idnode struct {
	UUID   string `json:"uuid"`
	Class  string `json:"class"`
	Params []struct {
		ID    string `json:"id"`
		Value any    `json:"value"`
	} `json:"params"`
}

func (n idnode) param(id string) any {
	for _, p := range n.Params {
		if p.ID == id {
			return p.Value
		}
	}
	return nil
}

// ExternalXMLTV finds the "External: XMLTV" grabber, enables it if asked,
// and returns its socket path as tvheadend sees it.
func (c *Client) ExternalXMLTV(ctx context.Context, enable bool) (path string, enabled bool, err error) {
	var list grid[struct {
		UUID string `json:"uuid"`
	}]
	if err := c.get(ctx, "/api/epggrab/module/list", url.Values{}, &list); err != nil {
		return "", false, err
	}
	for _, m := range list.Entries {
		var n grid[idnode]
		if err := c.get(ctx, "/api/idnode/load", url.Values{"uuid": {m.UUID}}, &n); err != nil || len(n.Entries) == 0 {
			continue
		}
		node := n.Entries[0]
		if node.Class != "epggrab_mod_ext_xmltv" {
			continue
		}
		path, _ = node.param("path").(string)
		enabled, _ = node.param("enabled").(bool)
		if enable && !enabled {
			save, _ := json.Marshal(map[string]any{"uuid": node.UUID, "enabled": true})
			if err := c.get(ctx, "/api/idnode/save", url.Values{"node": {string(save)}}, nil); err != nil {
				return path, false, fmt.Errorf("enable the External: XMLTV grabber: %w", err)
			}
			enabled = true
		}
		return path, enabled, nil
	}
	return "", false, errors.New("tvheadend has no External: XMLTV grabber")
}

// GuideChannel is a channel of the External: XMLTV grabber.
type GuideChannel struct {
	UUID     string   // the grabber channel's own id in tvheadend
	Channels []string // tvheadend channels it is linked to
	Update   []string // what it may change on those channels: update_icon, update_chnum, update_chname
}

// UpdateIcon is the update option that lets a guide channel set the logo
// of the channels it is linked to.
const UpdateIcon = "update_icon"

// XMLTVChannels lists the channels the External: XMLTV grabber knows, by
// XMLTV id.
func (c *Client) XMLTVChannels(ctx context.Context) (map[string]GuideChannel, error) {
	var g grid[struct {
		UUID     string   `json:"uuid"`
		ModID    string   `json:"modid"`
		ID       string   `json:"id"`
		Channels []string `json:"channels"`
		Update   []string `json:"update"`
	}]
	if err := c.get(ctx, "/api/epggrab/channel/grid", url.Values{"limit": {"100000"}}, &g); err != nil {
		return nil, err
	}
	out := map[string]GuideChannel{}
	for _, e := range g.Entries {
		if e.ModID == "xmltv" {
			out[e.ID] = GuideChannel{UUID: e.UUID, Channels: e.Channels, Update: e.Update}
		}
	}
	return out, nil
}

// Link adds a grabber channel to a tvheadend channel's guide sources,
// keeping the ones it has.
func (c *Client) Link(ctx context.Context, channel string, have []string, guide string) error {
	list := append(append([]string(nil), have...), guide)
	save, _ := json.Marshal(map[string]any{"uuid": channel, "epggrab": list})
	return c.get(ctx, "/api/idnode/save", url.Values{"node": {string(save)}}, nil)
}

// SetUpdate sets what a guide channel may change on its channels; tvheadend
// applies it at once.
func (c *Client) SetUpdate(ctx context.Context, guide string, update []string) error {
	if update == nil {
		update = []string{}
	}
	save, _ := json.Marshal(map[string]any{"uuid": guide, "update": update})
	return c.get(ctx, "/api/idnode/save", url.Values{"node": {string(save)}}, nil)
}

// Recording is an upcoming or running recording of tvheadend's DVR.
type Recording struct {
	UUID     string
	Channel  string // channel uuid
	Start    time.Time
	Stop     time.Time
	Title    string
	Subtitle string
	Status   string // sched_status: scheduled, recording, ...
}

// Running reports whether the recording is under way.
func (r Recording) Running() bool { return r.Status == "recording" }

// Upcoming lists the scheduled and running recordings.
func (c *Client) Upcoming(ctx context.Context) ([]Recording, error) {
	var g grid[struct {
		UUID     string `json:"uuid"`
		Channel  string `json:"channel"`
		Start    int64  `json:"start"`
		Stop     int64  `json:"stop"`
		Title    string `json:"disp_title"`
		Subtitle string `json:"disp_subtitle"`
		Sched    string `json:"sched_status"`
	}]
	if err := c.get(ctx, "/api/dvr/entry/grid_upcoming", url.Values{"limit": {"10000"}}, &g); err != nil {
		return nil, err
	}
	out := make([]Recording, 0, len(g.Entries))
	for _, e := range g.Entries {
		out = append(out, Recording{UUID: e.UUID, Channel: e.Channel, Start: time.Unix(e.Start, 0).UTC(),
			Stop: time.Unix(e.Stop, 0).UTC(), Title: e.Title, Subtitle: e.Subtitle, Status: e.Sched})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// Record schedules the broadcast of a channel that starts at start, from
// tvheadend's own guide, with the default recording profile.
func (c *Client) Record(ctx context.Context, channel string, start time.Time) error {
	filter, _ := json.Marshal([]map[string]any{{"field": "start", "type": "numeric", "value": start.Unix(), "comparison": "eq"}})
	var g grid[struct {
		EventID int64 `json:"eventId"`
	}]
	if err := c.get(ctx, "/api/epg/events/grid", url.Values{"channel": {channel}, "filter": {string(filter)}, "limit": {"5"}}, &g); err != nil {
		return err
	}
	if len(g.Entries) == 0 {
		return ErrNoEvent
	}
	return c.get(ctx, "/api/dvr/entry/create_by_event", url.Values{
		"event_id": {fmt.Sprint(g.Entries[0].EventID)}, "config_uuid": {""}, "comment": {"sendeplan"},
	}, nil)
}

// RemoveRecording drops a scheduled recording, or stops a running one and
// keeps what it recorded.
func (c *Client) RemoveRecording(ctx context.Context, uuid string, running bool) error {
	if running {
		return c.get(ctx, "/api/dvr/entry/stop", url.Values{"uuid": {uuid}}, nil)
	}
	return c.get(ctx, "/api/idnode/delete", url.Values{"uuid": {uuid}}, nil)
}

// Push writes an XMLTV document into the grabber's socket. tvheadend reads
// until the writer closes and then imports it.
func Push(ctx context.Context, socket string, doc []byte) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("xmltv socket: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetWriteDeadline(dl)
	} else {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Minute))
	}
	if _, err := conn.Write(doc); err != nil {
		return fmt.Errorf("xmltv socket: %w", err)
	}
	return nil
}

// ErrNoEvent is returned by Record when tvheadend's own guide has no
// broadcast at that time: it has not imported the guide yet.
var ErrNoEvent = errors.New("tvheadend does not know this broadcast (yet)")
