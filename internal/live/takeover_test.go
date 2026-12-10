package live

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestTakeover(t *testing.T) {
	s := &Server{FFmpeg: "/bin/true", max: 2, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		active: map[*viewer]bool{}, hls: map[string]*hlsSession{}}
	cancels := map[string]int{}
	add := func(client string) {
		s.active[&viewer{client: client, cancel: func() { cancels[client]++ }}] = true
	}
	add("ada/a")
	add("ada/b")

	if err := s.Check("ada/c"); !errors.Is(err, ErrBusy) {
		t.Fatalf("third tab: %v, want busy", err)
	}
	if err := s.Check("ada/a"); err != nil {
		t.Fatalf("a tab switching channels: %v, want room (its stream ends)", err)
	}

	s.Stop("ada/a")
	if len(s.active) != 1 || cancels["ada/a"] != 1 {
		t.Fatalf("after Stop: %d active, %v", len(s.active), cancels)
	}

	// An HLS session two tabs watch goes on when one of them switches.
	ended := 0
	now := time.Now()
	s.hls["k"] = &hlsSession{cancel: func() { ended++ }, clients: map[string]time.Time{"ada/b": now, "tom/x": now}}
	s.mu.Lock()
	s.takeover("ada/b", "")
	s.mu.Unlock()
	if len(s.active) != 0 || s.hls["k"] == nil || ended != 0 {
		t.Fatalf("after b switched: %d active, session %v, ended %d", len(s.active), s.hls["k"] != nil, ended)
	}
	// The session a tab moves to stays; the last tab leaving ends the other.
	s.hls["k2"] = &hlsSession{cancel: func() { ended += 10 }, clients: map[string]time.Time{"tom/x": now}}
	s.mu.Lock()
	s.takeover("tom/x", "k2")
	s.mu.Unlock()
	if s.hls["k"] != nil || s.hls["k2"] == nil || ended != 1 {
		t.Fatalf("after x moved to k2: k %v, k2 %v, ended %d", s.hls["k"] != nil, s.hls["k2"] != nil, ended)
	}
	// Tabs without an id are left alone.
	s.mu.Lock()
	s.takeover("", "")
	s.mu.Unlock()
	if s.hls["k2"] == nil {
		t.Fatal("empty client ended a session")
	}
}
