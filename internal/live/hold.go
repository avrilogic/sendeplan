package live

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// holder keeps a multicast group joined from the first viewer until a
// while after the last one left. The network passes a leave on at once,
// and a join right after it brings nothing for about six seconds: without
// the hold, reloading the player or zapping back would wait that long.
// While the host is a member, ffmpeg's own join and leave stay local.
type holder struct {
	linger time.Duration
	log    *slog.Logger

	mu     sync.Mutex
	groups map[string]*hold
}

type hold struct {
	users int
	conn  net.PacketConn
	timer *time.Timer
}

func newHolder(linger time.Duration, log *slog.Logger) *holder {
	return &holder{linger: linger, log: log, groups: map[string]*hold{}}
}

// acquire joins the stream's group if it is not held yet; release lets go
// of it, and the group is left linger later unless someone came back.
func (h *holder) acquire(st magentatv.Stream) (release func()) {
	key := st.URL()
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.groups[key]
	if g == nil {
		conn, err := joinSSM(st)
		if err != nil {
			h.log.Warn("hold multicast group", "stream", st.Name, "err", err)
			return func() {}
		}
		g = &hold{conn: conn}
		h.groups[key] = g
		go drain(conn)
	}
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	g.users++
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			g.users--
			if g.users > 0 {
				return
			}
			g.timer = time.AfterFunc(h.linger, func() {
				h.mu.Lock()
				defer h.mu.Unlock()
				if g.users == 0 && h.groups[key] == g {
					_ = g.conn.Close()
					delete(h.groups, key)
				}
			})
		})
	}
}

// held is the number of groups held, for tests and the status page.
func (h *holder) held() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.groups)
}

// joinSSM opens a socket on the group's port and joins (source, group).
// It binds to the group address, so it sees no other group on that port.
func joinSSM(st magentatv.Stream) (net.PacketConn, error) {
	group := net.ParseIP(st.Group).To4()
	source := net.ParseIP(st.Source).To4()
	if group == nil || source == nil {
		return nil, fmt.Errorf("not IPv4: %s from %s", st.Group, st.Source)
	}
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_UDP)
	if err != nil {
		return nil, err
	}
	fail := func(what string, err error) (net.PacketConn, error) {
		syscall.Close(fd)
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		return fail("SO_REUSEADDR", err)
	}
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF, 64<<10); err != nil {
		return fail("SO_RCVBUF", err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Port: st.Port, Addr: [4]byte(group)}); err != nil {
		return fail("bind", err)
	}
	// struct ip_mreq_source: group, interface (any: the route decides), source.
	mreq := make([]byte, 0, 12)
	mreq = append(append(append(mreq, group...), 0, 0, 0, 0), source...)
	if err := syscall.SetsockoptString(fd, syscall.IPPROTO_IP, syscall.IP_ADD_SOURCE_MEMBERSHIP, string(mreq)); err != nil {
		return fail("IP_ADD_SOURCE_MEMBERSHIP", err)
	}
	f := os.NewFile(uintptr(fd), "multicast "+st.Group)
	defer f.Close() // FilePacketConn holds its own copy of the socket
	return net.FilePacketConn(f)
}

// drain reads and drops what arrives, until the socket closes.
func drain(c net.PacketConn) {
	buf := make([]byte, 2048)
	for {
		if _, _, err := c.ReadFrom(buf); err != nil {
			return
		}
	}
}
