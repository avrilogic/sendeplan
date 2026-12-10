package live

import (
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

func TestArgs(t *testing.T) {
	hd := magentatv.Stream{Source: "87.141.215.251", Group: "232.0.20.35", Port: 10000, HD: true}
	a := Args(hd, 3*time.Second)
	if !slices.Contains(a, "rtp://232.0.20.35:10000?sources=87.141.215.251&timeout=5000000") ||
		!slices.Contains(a, "3000000") || a[slices.Index(a, "-c:v")+1] != "copy" || a[len(a)-1] != "pipe:1" {
		t.Errorf("HD: %v", a)
	}
	sd := hd
	sd.HD = false
	if a := Args(sd, time.Second); a[slices.Index(a, "-c:v")+1] != "libx264" || !slices.Contains(a, "yadif=mode=send_field:deint=interlaced") {
		t.Errorf("SD: %v", a)
	}
}

// The holder keeps a group after the last viewer for the linger time, and a
// viewer who comes back in time finds it still held. Skipped where the host
// cannot join a multicast group.
func TestHolder(t *testing.T) {
	h := newHolder(150*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	st := magentatv.Stream{Name: "t", Source: "127.0.0.1", Group: "232.255.1.1", Port: 47123}
	c, err := joinSSM(st)
	if err != nil {
		t.Skipf("no multicast join here: %v", err)
	}
	_ = c.Close()
	r1 := h.acquire(st)
	r2 := h.acquire(st)
	if h.held() != 1 {
		t.Fatalf("held %d", h.held())
	}
	r1()
	r2()
	r2() // twice is once
	time.Sleep(50 * time.Millisecond)
	r3 := h.acquire(st) // back in time
	time.Sleep(200 * time.Millisecond)
	if h.held() != 1 {
		t.Fatalf("gone while in use")
	}
	r3()
	time.Sleep(300 * time.Millisecond)
	if h.held() != 0 {
		t.Fatalf("still held after linger")
	}
}

func TestHLSArgs(t *testing.T) {
	st := magentatv.Stream{Source: "87.141.215.251", Group: "232.0.10.135", Port: 10000}
	a := HLSArgs(st, 3*time.Second, "/dev/shm/x")
	if a[len(a)-1] != "/dev/shm/x/index.m3u8" || !slices.Contains(a, "/dev/shm/x/seg%05d.ts") ||
		!slices.Contains(a, "libx264") || !slices.Contains(a, "hls") {
		t.Errorf("%v", a)
	}
	for name, ok := range map[string]bool{"index.m3u8": true, "seg00012.ts": true, "../state.json": false, "seg1.ts": false, "x.m3u8": false} {
		if hlsFile.MatchString(name) != ok {
			t.Errorf("%s: %v", name, !ok)
		}
	}
}

func TestRTPPayload(t *testing.T) {
	ts := make([]byte, 188*7)
	for i := 0; i < len(ts); i += 188 {
		ts[i] = 0x47
	}
	plain := append([]byte{0x80, 33, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1}, ts...)
	// with one CSRC, an extension of one word and two bytes of padding
	ext := append([]byte{0xb1, 33, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 9, 9, 9, 9, 0xbe, 0xde, 0, 1, 7, 7, 7, 7}, ts...)
	ext = append(ext, 0, 2)
	for name, pkt := range map[string][]byte{"plain": plain, "extension": ext, "raw ts": ts} {
		got, ok := RTPPayload(pkt)
		if !ok || len(got) != len(ts) || got[0] != 0x47 || got[188] != 0x47 {
			t.Errorf("%s: ok %v, %d bytes", name, ok, len(got))
		}
	}
	if _, ok := RTPPayload([]byte{0x80, 33, 0}); ok {
		t.Error("short packet taken")
	}
}
