// Package live plays the Telekom's multicast streams over HTTP.
//
// For browsers ffmpeg joins the stream itself (source-specific multicast),
// passes HD video through, turns SD video (sometimes interlaced) into
// progressive H.264, makes AAC of the audio (MP2, AC-3 and E-AC-3 do not
// play in browsers) and writes fragmented MP4, which a <video> element
// plays as it arrives; Safari gets HLS instead (hls.go). Players such as
// Kodi or Jellyfin get the stream as it is, MPEG-TS without ffmpeg
// (relay.go).
package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// Server runs one ffmpeg per browser viewer (one per channel for HLS), at
// most max at a time, and one relay per channel for players.
type Server struct {
	FFmpeg string // path of ffmpeg; "" when it is missing
	Log    *slog.Logger

	mu     sync.Mutex
	max    int
	active map[*viewer]bool
	hold   *holder
	hls    map[string]*hlsSession // by stream URL
	hlsDir string
	relays map[string]*relay // by stream URL
}

// Viewer is a running stream, for the status page.
type Viewer struct {
	Stream string
	User   string // or the address of a player
	Kind   string // mp4, hls or ts
	Since  time.Time
	Bytes  int64
}

type viewer struct {
	name   string
	user   string
	client string // the browser tab, see takeover
	kind   string
	since  time.Time
	bytes  int64
	cancel context.CancelFunc
}

// busy is the answer when max streams are open.
const busy = "too many streams open"

// New finds ffmpeg; without it, Available is false.
func New(ffmpeg string, max int, log *slog.Logger) *Server {
	path, err := exec.LookPath(ffmpeg)
	if err != nil {
		log.Warn("no ffmpeg: watching in the browser is off", "ffmpeg", ffmpeg)
		path = ""
	}
	s := &Server{FFmpeg: path, max: max, Log: log, active: map[*viewer]bool{}, hold: newHolder(30*time.Second, log),
		hls: map[string]*hlsSession{}, hlsDir: hlsRoot(), relays: map[string]*relay{}}
	go s.reapHLS()
	return s
}

// Available says whether browsers can watch: ffmpeg is there.
func (s *Server) Available() bool { return s != nil && s.FFmpeg != "" }

// SetMax changes how many browser streams may run at once; 0 allows none.
// Running ones keep running.
func (s *Server) SetMax(n int) {
	s.mu.Lock()
	s.max = n
	s.mu.Unlock()
}

// Max is how many browser streams may run at once.
func (s *Server) Max() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.max
}

// Viewers lists the streams that are playing.
func (s *Server) Viewers() []Viewer {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Viewer
	for v := range s.active {
		out = append(out, Viewer{Stream: v.name, User: v.user, Kind: v.kind, Since: v.since, Bytes: v.bytes})
	}
	for _, h := range s.hls {
		out = append(out, Viewer{Stream: h.st.Name, User: h.user, Kind: "hls", Since: h.since})
	}
	for _, rl := range s.relays {
		rl.mu.Lock()
		for sb := range rl.subs {
			out = append(out, Viewer{Stream: rl.st.Name, User: sb.user, Kind: "ts", Since: sb.since, Bytes: sb.bytes})
		}
		rl.mu.Unlock()
	}
	return out
}

// Args is the ffmpeg command line for a stream as fragmented MP4 on stdout;
// analyze is how long ffmpeg reads before it starts, long enough to see a
// key frame.
func Args(st magentatv.Stream, analyze time.Duration) []string {
	return append(codecArgs(st, analyze), "-f", "mp4", "-movflags", "frag_keyframe+empty_moov+default_base_moof",
		"-frag_duration", "500000", "pipe:1")
}

// codecArgs is the input and the codecs, the part both outputs share.
func codecArgs(st magentatv.Stream, analyze time.Duration) []string {
	in := fmt.Sprintf("rtp://%s:%d?sources=%s&timeout=5000000", st.Group, st.Port, st.Source)
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin",
		"-fflags", "+genpts+discardcorrupt", "-probesize", "5000000",
		"-analyzeduration", fmt.Sprint(analyze.Microseconds()), "-i", in,
		"-map", "0:v:0", "-map", "0:a:0"}
	if st.HD {
		args = append(args, "-c:v", "copy")
	} else {
		// Only frames marked interlaced are deinterlaced, one picture per field.
		args = append(args, "-vf", "yadif=mode=send_field:deint=interlaced",
			"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
			"-crf", "22", "-g", "50", "-pix_fmt", "yuv420p", "-threads", "2")
	}
	return append(args, "-c:a", "aac", "-b:a", "160k", "-ac", "2")
}

// Serve streams st to w as fragmented MP4 until the viewer leaves, or
// until the same client (a browser tab) starts another stream.
func (s *Server) Serve(w http.ResponseWriter, r *http.Request, st magentatv.Stream, user, client string) {
	if !s.Available() {
		http.Error(w, "no ffmpeg", http.StatusNotImplemented)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	v := &viewer{name: st.Name, user: user, client: client, kind: "mp4", since: time.Now(), cancel: cancel}
	s.mu.Lock()
	s.takeover(client, "")
	if s.open() >= s.max {
		s.mu.Unlock()
		http.Error(w, busy, http.StatusServiceUnavailable)
		return
	}
	s.active[v] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.active, v)
		s.mu.Unlock()
		s.Log.Info("stream end", "stream", st.Name, "bytes", v.bytes, "took", time.Since(v.since).Round(time.Second))
	}()
	s.Log.Info("stream start", "stream", st.Name, "url", st.URL(), "viewer", r.RemoteAddr)

	release := s.hold.acquire(st)
	defer release()

	// A short look at the stream may miss the picture size; then once more
	// with a longer one.
	for _, analyze := range []time.Duration{3 * time.Second, 5 * time.Second} {
		started, err := s.run(ctx, w, v, st, analyze)
		if started || ctx.Err() != nil {
			return
		}
		s.Log.Warn("stream did not start", "stream", st.Name, "analyze", analyze, "err", err)
	}
	http.Error(w, "the stream did not start", http.StatusBadGateway)
}

// open counts the browser streams; callers hold s.mu.
func (s *Server) open() int { return len(s.active) + len(s.hls) }

// takeover ends what client watches, but the HLS session of keep: a tab
// that switches channels leaves the old one at once, instead of when its
// connection closes (MP4) or after hlsIdle (HLS). Zapping would otherwise
// fill the limit. An HLS session other tabs watch goes on. Callers hold
// s.mu.
func (s *Server) takeover(client, keep string) {
	if client == "" {
		return
	}
	for v := range s.active {
		if v.client == client {
			v.cancel()
			delete(s.active, v)
		}
	}
	for key, h := range s.hls {
		if key == keep {
			continue
		}
		if _, ok := h.clients[client]; !ok {
			continue
		}
		delete(h.clients, client)
		if !h.watched() {
			h.cancel()
			delete(s.hls, key)
		}
	}
}

// Stop ends what client watches, when the tab leaves the player.
func (s *Server) Stop(client string) {
	s.mu.Lock()
	s.takeover(client, "")
	s.mu.Unlock()
}

// Check says whether client could start a stream now, without starting
// one: nil, ErrUnavailable, or ErrBusy.
func (s *Server) Check(client string) error {
	if !s.Available() {
		return ErrUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.open()
	for v := range s.active {
		if client != "" && v.client == client {
			n--
		}
	}
	for _, h := range s.hls {
		if _, ok := h.clients[client]; ok && client != "" && len(h.clients) == 1 {
			n--
		}
	}
	if n >= s.max {
		return ErrBusy
	}
	return nil
}

var (
	ErrUnavailable = errors.New("no ffmpeg")
	ErrBusy        = errors.New(busy)
)

// run plays one attempt; started reports whether anything reached w.
func (s *Server) run(ctx context.Context, w http.ResponseWriter, v *viewer, st magentatv.Stream, analyze time.Duration) (started bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.FFmpeg, Args(st, analyze)...) // killed with SIGKILL: ffmpeg may ignore SIGTERM
	cmd.WaitDelay = 2 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} // no ffmpeg outlives a restart
	var stderr tail
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	defer func() { _ = cmd.Wait() }()
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 64<<10)
	for {
		n, rerr := out.Read(buf)
		if n > 0 {
			if !started {
				started = true
				h := w.Header()
				h.Set("Content-Type", "video/mp4")
				h.Set("Cache-Control", "no-store")
				h.Set("X-Content-Type-Options", "nosniff")
				w.WriteHeader(http.StatusOK)
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return true, nil // the viewer left
			}
			if flusher != nil {
				flusher.Flush()
			}
			s.mu.Lock()
			v.bytes += int64(n)
			s.mu.Unlock()
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) && ctx.Err() == nil {
				return started, rerr
			}
			if msg := stderr.String(); msg != "" && !started {
				return false, errors.New(msg)
			}
			return started, nil
		}
	}
}

// tail keeps the last lines ffmpeg wrote, without its chatter about
// pictures it cannot decode before the first key frame.
type tail struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for line := range strings.SplitSeq(string(p), "\n") {
		if line == "" || strings.Contains(line, "PPS") || strings.Contains(line, "slice_header") ||
			strings.Contains(line, "no frame") || strings.Contains(line, "Last message") {
			continue
		}
		t.buf.WriteString(line + "\n")
	}
	if t.buf.Len() > 4096 {
		b := t.buf.Bytes()
		t.buf = *bytes.NewBuffer(append([]byte(nil), b[len(b)-2048:]...))
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(t.buf.String())
}
