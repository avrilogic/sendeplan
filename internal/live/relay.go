package live

import (
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// The relay hands a channel to players (Kodi, Jellyfin, VLC, tvheadend) as
// plain MPEG-TS over HTTP: it takes the RTP header off each multicast
// packet and passes the rest on. No ffmpeg, nearly no CPU; one socket per
// channel, shared by every listener.

const (
	maxListeners = 32               // over all channels
	subBuffer    = 2048             // packets a listener may lag behind, about 4 s of HD
	firstPacket  = 8 * time.Second  // a stream that sends nothing by then is not there
	silence      = 10 * time.Second // a stream that stops for that long has ended
)

type relay struct {
	st      magentatv.Stream
	conn    net.PacketConn
	release func()

	mu   sync.Mutex
	subs map[*listener]bool
}

type listener struct {
	user  string
	since time.Time
	bytes int64 // under relay.mu
	ch    chan []byte
	gone  chan struct{} // closed when the relay drops it (too slow, or the stream ended)
}

// ServeTS streams st to w as MPEG-TS until the listener leaves.
func (s *Server) ServeTS(w http.ResponseWriter, r *http.Request, st magentatv.Stream, user string) {
	l := &listener{user: user, since: time.Now(), ch: make(chan []byte, subBuffer), gone: make(chan struct{})}
	rl, err := s.subscribe(st, l)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer s.unsubscribe(rl, l)

	var first []byte
	select {
	case first = <-l.ch:
	case <-l.gone:
	case <-r.Context().Done():
		return
	case <-time.After(firstPacket):
	}
	if first == nil {
		http.Error(w, "the stream sends nothing", http.StatusGatewayTimeout)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "video/mp2t")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	pkt := first
	for {
		if _, err := w.Write(pkt); err != nil {
			return
		}
		rl.mu.Lock()
		l.bytes += int64(len(pkt))
		rl.mu.Unlock()
		if len(l.ch) == 0 && flusher != nil {
			flusher.Flush()
		}
		select {
		case pkt = <-l.ch:
		case <-l.gone:
			return
		case <-r.Context().Done():
			return
		case <-time.After(silence):
			return
		}
	}
}

func (s *Server) subscribe(st magentatv.Stream, l *listener) (*relay, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, rl := range s.relays {
		rl.mu.Lock()
		n += len(rl.subs)
		rl.mu.Unlock()
	}
	if n >= maxListeners {
		return nil, errors.New(busy)
	}
	rl := s.relays[st.URL()]
	if rl == nil {
		conn, err := joinSSM(st)
		if err != nil {
			return nil, err
		}
		rl = &relay{st: st, conn: conn, release: s.hold.acquire(st), subs: map[*listener]bool{}}
		s.relays[st.URL()] = rl
		s.Log.Info("relay start", "stream", st.Name, "url", st.URL())
		go s.pump(rl)
	}
	rl.mu.Lock()
	rl.subs[l] = true
	rl.mu.Unlock()
	return rl, nil
}

// unsubscribe ends the relay with its last listener; the holder keeps the
// group joined a while, so a quick return starts at once.
func (s *Server) unsubscribe(rl *relay, l *listener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rl.mu.Lock()
	delete(rl.subs, l)
	empty := len(rl.subs) == 0
	rl.mu.Unlock()
	if empty && s.relays[rl.st.URL()] == rl {
		delete(s.relays, rl.st.URL())
		_ = rl.conn.Close()
		rl.release()
		s.Log.Info("relay end", "stream", rl.st.Name)
	}
}

// pump reads the multicast until the socket is closed and hands each
// packet's payload to every listener. A listener that falls too far
// behind is dropped rather than fed a stream with holes.
func (s *Server) pump(rl *relay) {
	buf := make([]byte, 2048)
	for {
		n, _, err := rl.conn.ReadFrom(buf)
		if err != nil {
			rl.mu.Lock()
			for l := range rl.subs {
				closeOnce(l)
			}
			rl.mu.Unlock()
			return
		}
		payload, ok := RTPPayload(buf[:n])
		if !ok {
			continue
		}
		pkt := append([]byte(nil), payload...)
		rl.mu.Lock()
		for l := range rl.subs {
			select {
			case l.ch <- pkt:
			default:
				closeOnce(l)
				delete(rl.subs, l)
			}
		}
		rl.mu.Unlock()
	}
}

func closeOnce(l *listener) {
	select {
	case <-l.gone:
	default:
		close(l.gone)
	}
}

// RTPPayload is the MPEG-TS inside one RTP packet (RFC 3550): the header
// with its CSRC list, extension and padding taken off. A packet that is
// TS already (sync byte 0x47) passes as it is.
func RTPPayload(b []byte) ([]byte, bool) {
	if len(b) >= 188 && b[0] == 0x47 {
		return b, true
	}
	if len(b) < 12 || b[0]>>6 != 2 {
		return nil, false
	}
	off := 12 + 4*int(b[0]&0x0f)
	if b[0]&0x10 != 0 { // extension
		if len(b) < off+4 {
			return nil, false
		}
		off += 4 + 4*int(binary.BigEndian.Uint16(b[off+2:]))
	}
	end := len(b)
	if b[0]&0x20 != 0 { // padding
		end -= int(b[end-1])
	}
	if off >= end {
		return nil, false
	}
	return b[off:end], true
}
