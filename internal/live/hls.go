package live

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// HLS is for Safari on the iPhone and iPad, which plays no endless MP4:
// one ffmpeg per channel writes two-second segments into RAM, every HLS
// viewer of the channel reads them, and the session ends 30 s after the
// last request. It is some seconds further behind live than the MP4.

const hlsIdle = 30 * time.Second

type hlsSession struct {
	st     magentatv.Stream
	dir    string
	since  time.Time
	cancel context.CancelFunc
	user   string        // who started it
	ready  chan struct{} // closed once the playlist exists, or ffmpeg gave up
	done   chan struct{} // closed when ffmpeg is gone
	err    error         // why it gave up, set before ready closes

	// under Server.mu
	last    time.Time            // last request
	clients map[string]time.Time // tab → its last request; "" for clients without one
}

// watched says whether a client asked within hlsIdle.
func (h *hlsSession) watched() bool {
	for _, t := range h.clients {
		if time.Since(t) <= hlsIdle {
			return true
		}
	}
	return false
}

// hlsRoot is where the segments go: RAM if there is /dev/shm.
func hlsRoot() string {
	if st, err := os.Stat("/dev/shm"); err == nil && st.IsDir() {
		return "/dev/shm/sendeplan-hls"
	}
	return filepath.Join(os.TempDir(), "sendeplan-hls")
}

// HLSArgs is the ffmpeg command line that writes an HLS stream into dir.
func HLSArgs(st magentatv.Stream, analyze time.Duration, dir string) []string {
	return append(codecArgs(st, analyze), "-f", "hls", "-hls_time", "2", "-hls_list_size", "6",
		"-hls_flags", "delete_segments+independent_segments+omit_endlist+temp_file",
		"-hls_segment_type", "mpegts", "-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"),
		filepath.Join(dir, "index.m3u8"))
}

var hlsFile = regexp.MustCompile(`^(index\.m3u8|seg\d{5}\.ts)$`)

// ServeHLS answers a request for the playlist or a segment of st,
// starting the session when needed; what else client watched ends.
func (s *Server) ServeHLS(w http.ResponseWriter, r *http.Request, st magentatv.Stream, file, user, client string) {
	if !s.Available() {
		http.Error(w, "no ffmpeg", http.StatusNotImplemented)
		return
	}
	if !hlsFile.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	// Safari asks for segments without the playlist's query: only the
	// playlist says which tab is watching.
	h, err := s.hlsSession(st, user, client, strings.HasSuffix(file, ".m3u8"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	select {
	case <-h.ready:
	case <-r.Context().Done():
		return
	case <-time.After(20 * time.Second):
		http.Error(w, "the stream does not start", http.StatusGatewayTimeout)
		return
	}
	if h.err != nil {
		http.Error(w, "the stream did not start", http.StatusBadGateway)
		return
	}
	if strings.HasSuffix(file, ".m3u8") {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Content-Type", "video/mp2t")
		w.Header().Set("Cache-Control", "max-age=60")
	}
	http.ServeFile(w, r, filepath.Join(h.dir, file))
}

// hlsSession finds the running session of st or starts one.
func (s *Server) hlsSession(st magentatv.Stream, user, client string, playlist bool) (*hlsSession, error) {
	key := st.URL()
	s.mu.Lock()
	defer s.mu.Unlock()
	if playlist {
		s.takeover(client, key)
	}
	if h := s.hls[key]; h != nil {
		select {
		case <-h.done: // it ended; start afresh
		default:
			h.last = time.Now()
			if playlist {
				h.clients[client] = h.last
			}
			return h, nil
		}
	}
	if s.open() >= s.max {
		return nil, errors.New(busy)
	}
	dir := filepath.Join(s.hlsDir, strings.NewReplacer(".", "-", ":", "-").Replace(st.Group+":"+fmt.Sprint(st.Port)))
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &hlsSession{st: st, user: user, dir: dir, since: time.Now(), last: time.Now(), cancel: cancel,
		ready: make(chan struct{}), done: make(chan struct{}), clients: map[string]time.Time{client: time.Now()}}
	s.hls[key] = h
	go s.runHLS(ctx, h)
	return h, nil
}

// runHLS runs ffmpeg for a session, once more with a longer look at the
// stream if the first try ends before the first playlist.
func (s *Server) runHLS(ctx context.Context, h *hlsSession) {
	release := s.hold.acquire(h.st)
	defer func() {
		release()
		_ = os.RemoveAll(h.dir)
		close(h.done)
		s.mu.Lock()
		if s.hls[h.st.URL()] == h {
			delete(s.hls, h.st.URL())
		}
		s.mu.Unlock()
		s.Log.Info("hls end", "stream", h.st.Name, "took", time.Since(h.since).Round(time.Second))
	}()
	s.Log.Info("hls start", "stream", h.st.Name, "url", h.st.URL())
	readyOnce := false
	markReady := func(err error) {
		if !readyOnce {
			readyOnce = true
			h.err = err
			close(h.ready)
		}
	}
	for _, analyze := range []time.Duration{3 * time.Second, 5 * time.Second} {
		cmd := exec.CommandContext(ctx, s.FFmpeg, HLSArgs(h.st, analyze, h.dir)...)
		cmd.WaitDelay = 2 * time.Second
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		var stderr tail
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			markReady(err)
			return
		}
		// Wait for the playlist while ffmpeg runs.
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		tick := time.NewTicker(200 * time.Millisecond)
		var err error
	wait:
		for {
			select {
			case err = <-exited:
				break wait
			case <-tick.C:
				if !readyOnce {
					if _, e := os.Stat(filepath.Join(h.dir, "index.m3u8")); e == nil {
						markReady(nil)
					}
				}
			}
		}
		tick.Stop()
		if readyOnce || ctx.Err() != nil {
			if ctx.Err() == nil {
				s.Log.Warn("hls stopped", "stream", h.st.Name, "err", err, "ffmpeg", stderr.String())
			}
			markReady(errors.New("ended"))
			return
		}
		s.Log.Warn("hls did not start", "stream", h.st.Name, "analyze", analyze, "err", err, "ffmpeg", stderr.String())
	}
	markReady(errors.New("did not start"))
}

// reapHLS ends sessions nobody asked for in a while.
func (s *Server) reapHLS() {
	for range time.Tick(5 * time.Second) {
		s.mu.Lock()
		for _, h := range s.hls {
			if time.Since(h.last) > hlsIdle {
				h.cancel()
			}
		}
		s.mu.Unlock()
	}
}
