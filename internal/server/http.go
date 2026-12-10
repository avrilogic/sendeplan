package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/live"
	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/playlist"
)

// feed lets a request through to a feed: a signed-in user, the feed key
// or an allowed network.
func (s *Server) feed(w http.ResponseWriter, r *http.Request) bool {
	st, err := s.Store.Settings(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return false
	}
	if !auth.FeedAccess(r, st.FeedKey, st.FeedNetworks) {
		http.Error(w, "sign in, or add ?key= with the feed key", http.StatusUnauthorized)
		return false
	}
	return true
}

func (s *Server) guideXML(w http.ResponseWriter, r *http.Request) {
	if !s.feed(w, r) {
		return
	}
	doc, gz := s.Guide.XMLTV()
	if doc == nil {
		http.Error(w, "the guide is being fetched", http.StatusServiceUnavailable)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/xml; charset=utf-8")
	h.Set("Last-Modified", s.Guide.Data().At.Format(http.TimeFormat))
	h.Add("Vary", "Accept-Encoding")
	if len(gz) > 0 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		_, _ = w.Write(gz)
		return
	}
	_, _ = w.Write(doc)
}

// playlistM3U lists the channels of the guide.
//
//	?streams=http  stream addresses through sendeplan (for players outside
//	               the Telekom's network); default rtp:// multicast
//	?all=1         every unencrypted stream, SD next to HD
//
// A playlist read with the feed key carries it on in its stream addresses.
// It answers 503 before the line-up is known rather than an empty list:
// tvheadend drops the muxes a list no longer has.
func (s *Server) playlistM3U(w http.ResponseWriter, r *http.Request) {
	if !s.feed(w, r) {
		return
	}
	chans := s.Guide.Channels()
	if len(chans) == 0 {
		http.Error(w, "the line-up is being fetched", http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	all := q.Get("all") == "1" || q.Get("all") == "true"
	url := func(c *magentatv.Channel, st magentatv.Stream) string { return st.URL() }
	if q.Get("streams") == "http" {
		base := baseURL(r)
		key := ""
		if k := q.Get("key"); k != "" {
			key = "key=" + k
		}
		url = func(c *magentatv.Channel, st magentatv.Stream) string {
			u := base + "/stream/" + c.ID
			params := []string{}
			if all {
				params = append(params, "q="+map[bool]string{true: "hd", false: "sd"}[st.HD])
			}
			if key != "" {
				params = append(params, key)
			}
			if len(params) > 0 {
				u += "?" + strings.Join(params, "&")
			}
			return u
		}
	}
	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="sendeplan.m3u"`)
	_, _ = w.Write(playlist.Build(chans, all, url))
}

// baseURL is the address the client used to reach us.
func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

// stream finds the stream of a channel of the guide: the best unencrypted
// one, or with q=hd or q=sd that one.
func (s *Server) stream(r *http.Request) (*magentatv.Stream, bool) {
	c := s.Guide.Channel(r.PathValue("id"))
	if c == nil || !s.Guide.Enabled(c) {
		return nil, false
	}
	switch q := r.URL.Query().Get("q"); q {
	case "hd", "sd":
		for i := range c.Streams {
			if st := &c.Streams[i]; !st.Encrypted && st.HD == (q == "hd") {
				return st, true
			}
		}
		return nil, false
	}
	st := c.Free()
	return st, st != nil
}

// who names the client on the status page: the user, a guest with the
// address, or the address of a player.
func who(r *http.Request) string {
	ip := auth.RequestFrom(r.Context()).RemoteIP
	if c := auth.CallerFrom(r.Context()); c != nil && !c.Guest {
		return c.User.Name
	} else if c != nil {
		return c.User.Name + " " + ip
	}
	return ip
}

// streamTS is a channel as MPEG-TS for players: a feed.
func (s *Server) streamTS(w http.ResponseWriter, r *http.Request) {
	if !s.feed(w, r) {
		return
	}
	st, ok := s.stream(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.Live.ServeTS(w, r, *st, who(r))
}

// watch lets a signed-in user watch in the browser, when watching is on.
func (s *Server) watch(w http.ResponseWriter, r *http.Request) (*magentatv.Stream, bool) {
	if auth.CallerFrom(r.Context()) == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return nil, false
	}
	st, ok := s.stream(r)
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	return st, true
}

// client is the browser tab (?c=), so a tab that switches channels gives
// up the old stream at once; scoped to the user, so no one ends another's.
func client(r *http.Request) string {
	c := r.URL.Query().Get("c")
	if c == "" {
		return ""
	}
	return who(r) + "/" + c
}

// liveMP4 plays a channel; with ?check=1 it only says whether it could:
// 204, 501 (no ffmpeg) or 503 (too many streams).
func (s *Server) liveMP4(w http.ResponseWriter, r *http.Request) {
	st, ok := s.watch(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("check") != "" {
		switch err := s.Live.Check(client(r)); {
		case errors.Is(err, live.ErrUnavailable):
			http.Error(w, err.Error(), http.StatusNotImplemented)
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	s.Live.Serve(w, r, *st, who(r), client(r))
}

func (s *Server) liveHLS(w http.ResponseWriter, r *http.Request) {
	if st, ok := s.watch(w, r); ok {
		s.Live.ServeHLS(w, r, *st, r.PathValue("file"), who(r), client(r))
	}
}

// liveStop ends the streams of a tab that leaves the player (a beacon).
func (s *Server) liveStop(w http.ResponseWriter, r *http.Request) {
	if auth.CallerFrom(r.Context()) == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	if c := client(r); c != "" {
		s.Live.Stop(c)
	}
	w.WriteHeader(http.StatusNoContent)
}
