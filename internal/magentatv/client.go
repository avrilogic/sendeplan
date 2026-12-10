// Package magenta reads the public programme guide of MagentaTV, the API the
// web player at web.magentatv.de uses. It needs no account: an anonymous
// Authenticate call hands out session cookies and a CSRF token.
package magentatv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"time"
)

const DefaultBase = "https://api.prod.sngtv.magentatv.de/EPG/JSON"

// Channel is one logical channel of the MagentaTV line-up.
type Channel struct {
	ID      string // contentId, the key of every playbill request
	Number  string // chanNo, the position in the Telekom line-up
	Name    string
	Logo    string
	Streams []Stream // the multicast streams Telekom's receivers play
}

// Stream is one multicast stream of a channel (its SD or HD version).
type Stream struct {
	Name      string // mediaName, e.g. "Das Erste HD"
	Code      string // externalCode, e.g. "das-erste_iptv-hd-2d"
	Source    string // multicast source (SSM), 87.141.215.251
	Group     string // multicast group, e.g. 232.0.20.35
	Port      int
	HD        bool
	Encrypted bool
	Bitrate   int // kbit/s
}

// URL is the stream in the form tvheadend and the playlists use.
func (s Stream) URL() string {
	return fmt.Sprintf("rtp://%s@%s:%d", s.Source, s.Group, s.Port)
}

// Free is the best stream that is not encrypted: HD before SD. nil if
// every stream is encrypted.
func (c Channel) Free() *Stream {
	var best *Stream
	for i := range c.Streams {
		s := &c.Streams[i]
		if s.Encrypted {
			continue
		}
		if best == nil || (s.HD && !best.HD) {
			best = s
		}
	}
	return best
}

// Programme is one broadcast.
type Programme struct {
	ID          string
	Title       string
	SubTitle    string
	Description string
	Start, Stop time.Time
	Genres      []string
	Season      int // 0: unknown
	Episode     int // 0: unknown
	Actors      []string
	Directors   []string
	Producers   []string
	Writers     []string
	Country     string
	Year        int
	Rerun       bool
	Live        bool
	Image       string
}

// Client talks to the API. It is safe for concurrent use; a lost session is
// renewed once per failing call.
type Client struct {
	Base      string
	HTTP      *http.Client
	UserAgent string

	mu    sync.Mutex
	token string
}

func New() *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		Base:      DefaultBase,
		HTTP:      &http.Client{Jar: jar, Timeout: 30 * time.Second},
		UserAgent: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0 Safari/537.36",
	}
}

var errSession = errors.New("magenta: session expired")

// Authenticate starts an anonymous session.
func (c *Client) Authenticate(ctx context.Context) error {
	body := map[string]any{
		"terminalid": "00:00:00:00:00:00", "mac": "00:00:00:00:00:00",
		"terminaltype": "WEBTV", "utcEnable": 1, "timezone": "UTC",
		"userType": 3, "terminalvendor": "Unknown", "preSharedKeyID": "PC01P00002",
		"cnonce": "", "areaid": "1", "templatename": "NGTV", "usergroup": "-1",
		"subnetId": "4901",
	}
	var out struct {
		RetCode   string `json:"retcode"`
		Desc      string `json:"desc"`
		CSRFToken string `json:"csrfToken"`
	}
	if err := c.post(ctx, "Authenticate?SID=firstup&T=Windows_chrome_132", "", body, &out); err != nil {
		return fmt.Errorf("magenta: authenticate: %w", err)
	}
	if out.CSRFToken == "" {
		return fmt.Errorf("magenta: authenticate: no csrf token (retcode %q %s)", out.RetCode, out.Desc)
	}
	c.mu.Lock()
	c.token = out.CSRFToken
	c.mu.Unlock()
	return nil
}

// call posts with the session, starting or renewing it when needed.
func (c *Client) call(ctx context.Context, path string, body, out any) error {
	renewed := false
	for {
		c.mu.Lock()
		tok := c.token
		c.mu.Unlock()
		if tok == "" {
			if err := c.Authenticate(ctx); err != nil {
				return err
			}
			continue
		}
		err := c.post(ctx, path, tok, body, out)
		if errors.Is(err, errSession) && !renewed {
			renewed = true
			c.mu.Lock()
			if c.token == tok {
				c.token = ""
			}
			c.mu.Unlock()
			continue
		}
		return err
	}
}

func (c *Client) post(ctx context.Context, path, token string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.Base, "/")+"/"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://web.magentatv.de")
	req.Header.Set("Referer", "https://web.magentatv.de/")
	req.Header.Set("User-Agent", c.UserAgent)
	if token != "" {
		req.Header.Set("X_CSRFToken", token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return errSession
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d: %.200s", path, res.StatusCode, data)
	}
	// Errors come back as 200 with a retcode; an expired session is one of them.
	var rc struct {
		RetCode string `json:"retcode"`
		Desc    string `json:"desc"`
	}
	_ = json.Unmarshal(data, &rc)
	if rc.RetCode != "" && rc.RetCode != "0" {
		if token != "" && (strings.Contains(strings.ToLower(rc.Desc), "session") || rc.RetCode == "-2" || rc.RetCode == "125023001") {
			return errSession
		}
		return fmt.Errorf("%s: retcode %s: %s", path, rc.RetCode, rc.Desc)
	}
	return json.Unmarshal(data, out)
}

type picture struct {
	Href      string `json:"href"`
	ImageType string `json:"imageType"`
}

// Channels lists the whole line-up.
func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	// The whole answer (about 2.5 MB): the physical channels carry the
	// multicast addresses, and their fields do not filter by property.
	body := map[string]any{
		"channelNamespace": 2,
		"filterlist":       []map[string]string{{"key": "IsHide", "value": "-1"}},
		"metaDataVer":      "Channel/1.1",
		"returnSatChannel": 0,
	}
	var out struct {
		List []struct {
			ContentID string     `json:"contentId"`
			ChanNo    string     `json:"chanNo"`
			Name      string     `json:"name"`
			Pictures  []picture  `json:"pictures"`
			Physical  []physical `json:"physicalChannels"`
		} `json:"channellist"`
	}
	if err := c.call(ctx, "AllChannel", body, &out); err != nil {
		return nil, fmt.Errorf("magenta: channels: %w", err)
	}
	chans := make([]Channel, 0, len(out.List))
	for _, l := range out.List {
		ch := Channel{ID: l.ContentID, Number: l.ChanNo, Name: strings.TrimSpace(l.Name)}
		for _, ph := range l.Physical {
			if s, ok := ph.stream(); ok {
				ch.Streams = append(ch.Streams, s)
			}
		}
		for _, p := range l.Pictures {
			// 15 is the logo on dark ground, 14 on light; either does.
			if p.ImageType == "15" || (ch.Logo == "" && p.ImageType == "14") {
				ch.Logo = p.Href
			}
		}
		if ch.ID != "" {
			chans = append(chans, ch)
		}
	}
	if len(chans) == 0 {
		return nil, errors.New("magenta: channels: empty line-up")
	}
	return chans, nil
}

type physical struct {
	MediaName string `json:"mediaName"`
	Code      string `json:"externalCode"`
	Source    string `json:"multicastsourceip"`
	Def       string `json:"definition"`
	Encrypt   string `json:"encrypt"`
	Bitrate   string `json:"bitrate"`
	EMBMS     struct {
		Group string `json:"fluteMulticastIP"`
		Port  string `json:"fluteMulticastPort"`
	} `json:"embmsInfo"`
}

func (p physical) stream() (Stream, bool) {
	port := atoi(p.EMBMS.Port)
	if p.EMBMS.Group == "" || p.Source == "" || port == 0 {
		return Stream{}, false
	}
	return Stream{
		Name: strings.TrimSpace(p.MediaName), Code: p.Code, Source: p.Source,
		Group: p.EMBMS.Group, Port: port, HD: p.Def == "1", Encrypted: p.Encrypt != "0",
		Bitrate: atoi(p.Bitrate),
	}, true
}

type playbill struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SubName    string `json:"subName"`
	Introduce  string `json:"introduce"`
	StartTime  string `json:"starttime"`
	EndTime    string `json:"endtime"`
	Genres     string `json:"genres"`
	SeasonNum  string `json:"seasonNum"`
	SubNum     string `json:"subNum"`
	Country    string `json:"country"`
	ProduceDay string `json:"producedate"`
	Rerun      string `json:"rerun"`
	IsLive     string `json:"isLive"`
	Cast       struct {
		Actor    string `json:"actor"`
		Director string `json:"director"`
		Producer string `json:"producer"`
		Adaptor  string `json:"adaptor"`
	} `json:"cast"`
	Pictures []picture `json:"pictures"`
}

// Programmes returns the broadcasts of one channel that overlap [from, to).
func (c *Client) Programmes(ctx context.Context, channelID string, from, to time.Time) ([]Programme, error) {
	body := map[string]any{
		"channelid": channelID, "type": 2, "offset": 0, "count": -1, "isFillProgram": 0,
		"properties": []map[string]string{{
			"name":    "playbill",
			"include": "subName,id,name,starttime,endtime,introduce,genres,seasonNum,subNum,cast,country,producedate,pictures,isLive,rerun",
		}},
		"begintime": from.UTC().Format("20060102150405"),
		"endtime":   to.UTC().Format("20060102150405"),
	}
	var out struct {
		List []playbill `json:"playbilllist"`
	}
	if err := c.call(ctx, "PlayBillList", body, &out); err != nil {
		return nil, fmt.Errorf("magenta: programmes of %s: %w", channelID, err)
	}
	progs := make([]Programme, 0, len(out.List))
	for _, p := range out.List {
		pr, ok := convert(p)
		if ok {
			progs = append(progs, pr)
		}
	}
	return progs, nil
}

func convert(p playbill) (Programme, bool) {
	start, err1 := ParseTime(p.StartTime)
	stop, err2 := ParseTime(p.EndTime)
	title := strings.TrimSpace(p.Name)
	if err1 != nil || err2 != nil || !stop.After(start) || title == "" || strings.HasPrefix(p.ID, "-") {
		return Programme{}, false
	}
	pr := Programme{
		ID: p.ID, Title: title, SubTitle: strings.TrimSpace(p.SubName),
		Description: strings.TrimSpace(p.Introduce), Start: start, Stop: stop,
		Genres:    splitList(p.Genres),
		Season:    atoi(p.SeasonNum),
		Episode:   atoi(p.SubNum),
		Actors:    splitList(p.Cast.Actor),
		Directors: splitList(p.Cast.Director),
		Producers: splitList(p.Cast.Producer),
		Writers:   splitList(p.Cast.Adaptor),
		Country:   strings.ToUpper(strings.TrimSpace(p.Country)),
		Rerun:     p.Rerun == "1",
		Live:      p.IsLive == "1",
	}
	if len(p.ProduceDay) >= 4 {
		pr.Year = atoi(p.ProduceDay[:4])
	}
	for _, pic := range p.Pictures {
		// 1 is the 4:3 still, 17 the 16:9 one; prefer 16:9.
		if pic.ImageType == "17" || (pr.Image == "" && pic.Href != "") {
			pr.Image = pic.Href
		}
	}
	return pr, true
}

// ParseTime reads "2026-12-08 23:55:00 UTC+00:00".
func ParseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse("2006-01-02 15:04:05 UTC-07:00", s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("magenta: unknown time %q", s)
}

func splitList(s string) []string {
	var out []string
	for f := range strings.SplitSeq(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
