// Package tvlink connects sendeplan to a tvheadend server, if one is set
// up: it pairs tvheadend's channels with the line-up, hands the guide to
// tvheadend's "External: XMLTV" grabber and schedules recordings in its
// DVR. Without tvheadend sendeplan works the same, minus recordings.
package tvlink

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/match"
	"github.com/avrilogic/sendeplan/internal/store"
	"github.com/avrilogic/sendeplan/internal/tvh"
)

// ErrOff is returned when no tvheadend is set up.
var ErrOff = errors.New("no tvheadend set up")

type Link struct {
	st  *store.Store
	g   *guide.Guide
	log *slog.Logger

	mu      sync.Mutex
	cli     *tvh.Client
	cfg     store.TVHConfig // the one cli was made with
	status  string          // "" not set up, "ok", or the last error
	chans   []tvh.Channel
	pairs   map[string]string // tvheadend channel uuid → line-up id
	pairsAt time.Time
	recs    []tvh.Recording
	recsAt  time.Time
	marking chan struct{} // closed when the reading under way ends; nil: none
	wait    bool          // the next Marks waits (briefly) for its reading
}

func New(st *store.Store, g *guide.Guide, log *slog.Logger) *Link {
	return &Link{st: st, g: g, log: log, pairs: map[string]string{}, wait: true}
}

// client is the client for the saved settings, nil when tvheadend is not
// set up.
func (l *Link) client(ctx context.Context) (*tvh.Client, store.TVHConfig, error) {
	st, err := l.st.Settings(ctx)
	if err != nil {
		return nil, store.TVHConfig{}, err
	}
	cfg := st.TVH
	l.mu.Lock()
	defer l.mu.Unlock()
	if cfg.URL == "" {
		l.cli, l.status, l.chans, l.pairs = nil, "", nil, map[string]string{}
		return nil, cfg, nil
	}
	if l.cli == nil || l.cfg.URL != cfg.URL || l.cfg.Username != cfg.Username || l.cfg.Password != cfg.Password {
		l.cli = tvh.New(cfg.URL, cfg.Username, cfg.Password)
		l.pairsAt, l.recsAt = time.Time{}, time.Time{}
	}
	l.cfg = cfg
	return l.cli, cfg, nil
}

// Status is "" when tvheadend is not set up, "ok", or the last error.
func (l *Link) Status() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

// On says whether a tvheadend is set up.
func (l *Link) On(ctx context.Context) bool {
	cli, _, _ := l.client(ctx)
	return cli != nil
}

func (l *Link) setStatus(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		l.status = err.Error()
	} else {
		l.status = "ok"
	}
}

// Pair finds the line-up channel of each tvheadend channel: by stream URL
// when tvheadend plays the same multicast, else by name.
func Pair(tv []tvh.Channel, lineup []magentatv.Channel) map[string]string {
	byURL := map[string]string{}
	for _, c := range lineup {
		for _, s := range c.Streams {
			byURL[s.URL()] = c.ID
		}
	}
	out := map[string]string{}
	var rest []tvh.Channel
	for _, t := range tv {
		found := ""
		for _, u := range t.URLs {
			if id := byURL[u]; id != "" {
				found = id
				break
			}
		}
		if found != "" {
			out[t.UUID] = found
		} else {
			rest = append(rest, t)
		}
	}
	for uuid, r := range match.Pair(rest, lineup, nil) {
		if r.Magenta != nil {
			out[uuid] = r.Magenta.ID
		}
	}
	return out
}

// refresh reads tvheadend's channels and pairs them, at most once a
// minute unless forced.
func (l *Link) refresh(ctx context.Context, force bool) error {
	cli, _, err := l.client(ctx)
	if err != nil || cli == nil {
		return err
	}
	l.mu.Lock()
	fresh := time.Since(l.pairsAt) < time.Minute
	l.mu.Unlock()
	if fresh && !force {
		return nil
	}
	chans, err := cli.Channels(ctx)
	l.setStatus(err)
	if err != nil {
		return err
	}
	pairs := Pair(chans, l.g.Data().Lineup)
	l.mu.Lock()
	l.chans, l.pairs, l.pairsAt = chans, pairs, time.Now()
	l.mu.Unlock()
	return nil
}

// Paired lists the tvheadend channels paired with a line-up channel, the
// one playing its best free stream first.
func (l *Link) Paired(ctx context.Context, id string) []tvh.Channel {
	_ = l.refresh(ctx, false)
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []tvh.Channel
	for _, t := range l.chans {
		if l.pairs[t.UUID] == id {
			out = append(out, t)
		}
	}
	best := ""
	if c := l.g.Channel(id); c != nil {
		if s := c.Free(); s != nil {
			best = s.URL()
		}
	}
	slices.SortStableFunc(out, func(a, b tvh.Channel) int {
		ab, bb := slices.Contains(a.URLs, best), slices.Contains(b.URLs, best)
		switch {
		case ab && !bb:
			return -1
		case bb && !ab:
			return 1
		}
		return 0
	})
	return out
}

// PairedNames maps each line-up id to the name of its first tvheadend
// channel, for the admin's list.
func (l *Link) PairedNames(ctx context.Context) map[string]string {
	_ = l.refresh(ctx, false)
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.names()
}

// names is PairedNames from what is known; l.mu held.
func (l *Link) names() map[string]string {
	out := map[string]string{}
	for _, t := range l.chans {
		if id := l.pairs[t.UUID]; id != "" && out[id] == "" {
			out[id] = t.Name
		}
	}
	return out
}

// Marks is what the guide pages show of tvheadend, without waiting on it:
// the channels it can record (line-up id → name) and its recordings, as
// last read. Older than a few seconds, they are read again in the
// background, one reading at a time; only the first reading, or the one
// after scheduling, is waited for, and briefly. A slow or hung tvheadend
// thus holds up no page: its marks just stay as they were.
func (l *Link) Marks(ctx context.Context) (recordable map[string]string, recs []tvh.Recording) {
	l.mu.Lock()
	stale := time.Since(l.recsAt) >= 10*time.Second || time.Since(l.pairsAt) >= time.Minute
	wait := l.wait
	l.wait = false
	done := l.marking
	if stale && done == nil {
		done = make(chan struct{})
		l.marking = done
		go l.readMarks(done)
	}
	l.mu.Unlock()
	if wait && done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.names(), l.recs
}

func (l *Link) readMarks(done chan struct{}) {
	defer func() {
		l.mu.Lock()
		l.marking = nil
		l.mu.Unlock()
		close(done)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := l.Recordings(ctx); err != nil && !errors.Is(err, ErrOff) {
		l.log.Warn("tvheadend recordings", "err", err)
	}
}

// LineupID is the line-up channel of a tvheadend channel, "" if none.
func (l *Link) LineupID(uuid string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pairs[uuid]
}

// ChannelName is the name of a tvheadend channel.
func (l *Link) ChannelName(uuid string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, t := range l.chans {
		if t.UUID == uuid {
			return t.Name
		}
	}
	return ""
}

// Test tries a connection without saving it.
func (l *Link) Test(ctx context.Context, cfg store.TVHConfig) (channels, paired int, socket string, err error) {
	cli := tvh.New(cfg.URL, cfg.Username, cfg.Password)
	chans, err := cli.Channels(ctx)
	if err != nil {
		return 0, 0, "", err
	}
	pairs := Pair(chans, l.g.Data().Lineup)
	socket, _, err = cli.ExternalXMLTV(ctx, false)
	if err != nil {
		socket = ""
	}
	return len(chans), len(pairs), socket, nil
}

// Hook hands a fetched guide to tvheadend when a socket is set, and links
// every guide channel to the tvheadend channels paired with it.
func (l *Link) Hook(ctx context.Context, d *guide.Data, doc []byte) (bool, error) {
	cli, cfg, err := l.client(ctx)
	if err != nil || cli == nil {
		return false, err
	}
	if err := l.refresh(ctx, true); err != nil {
		return false, err
	}
	if cfg.XMLTVSocket == "" || len(doc) == 0 {
		return false, nil
	}
	if _, _, err := cli.ExternalXMLTV(ctx, true); err != nil {
		l.setStatus(err)
		return false, err
	}
	before, err := cli.XMLTVChannels(ctx)
	if err != nil {
		return false, err
	}
	if err := push(ctx, cfg.XMLTVSocket, doc); err != nil {
		l.setStatus(err)
		return false, err
	}
	// tvheadend keeps broadcasts only for guide channels linked to one of
	// its channels, and links new ones only after the import that brings
	// them: then a second import carries their broadcasts.
	fresh := false
	for _, c := range l.g.Channels() {
		if _, ok := before[guide.XMLTVID(c)]; !ok && len(d.Progs[c.ID]) > 0 {
			fresh = true
			break
		}
	}
	if fresh {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(5 * time.Second):
		}
		if err := push(ctx, cfg.XMLTVSocket, doc); err != nil {
			return false, err
		}
	}
	l.link(ctx, cli, cfg.Logos)
	return true, nil
}

// link makes sure each guide channel is linked to its tvheadend channels
// (tvheadend links by name or EPG id only, which misses some) and that it
// may set their logos when Logos is on.
func (l *Link) link(ctx context.Context, cli *tvh.Client, logos bool) {
	guides, err := cli.XMLTVChannels(ctx)
	if err != nil {
		l.log.Warn("tvheadend guide channels", "err", err)
		return
	}
	l.mu.Lock()
	chans := slices.Clone(l.chans)
	pairs := l.pairs
	l.mu.Unlock()
	for _, c := range l.g.Channels() {
		gc, ok := guides[guide.XMLTVID(c)]
		if !ok {
			continue
		}
		if logos != slices.Contains(gc.Update, tvh.UpdateIcon) {
			update := slices.DeleteFunc(slices.Clone(gc.Update), func(u string) bool { return u == tvh.UpdateIcon })
			if logos {
				update = append(update, tvh.UpdateIcon)
			}
			if err := cli.SetUpdate(ctx, gc.UUID, update); err != nil {
				l.log.Warn("tvheadend logo option", "channel", c.Name, "err", err)
			}
		}
		for _, t := range chans {
			if pairs[t.UUID] != c.ID || slices.Contains(gc.Channels, t.UUID) {
				continue
			}
			if err := cli.Link(ctx, t.UUID, t.EPGGrab, gc.UUID); err != nil {
				l.log.Warn("tvheadend link guide", "channel", t.Name, "err", err)
				continue
			}
			l.log.Info("linked guide", "channel", t.Name, "xmltv", guide.XMLTVID(c))
		}
	}
}

// push hands the document over; tvheadend opens the socket a moment after
// the grabber is switched on, so a refused connection is tried again.
func push(ctx context.Context, socket string, doc []byte) error {
	var err error
	for range 5 {
		if err = tvh.Push(ctx, socket, doc); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return err
}

// Recordings lists the scheduled and running recordings, cached briefly:
// every guide page asks.
func (l *Link) Recordings(ctx context.Context) ([]tvh.Recording, error) {
	cli, _, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	if cli == nil {
		return nil, ErrOff
	}
	l.mu.Lock()
	if time.Since(l.recsAt) < 10*time.Second {
		recs := l.recs
		l.mu.Unlock()
		return recs, nil
	}
	l.mu.Unlock()
	_ = l.refresh(ctx, false)
	recs, err := cli.Upcoming(ctx)
	if err != nil {
		l.setStatus(err)
		return nil, err
	}
	l.mu.Lock()
	l.recs, l.recsAt = recs, time.Now()
	l.mu.Unlock()
	return recs, nil
}

func (l *Link) forgetRecordings() {
	l.mu.Lock()
	l.recsAt, l.wait = time.Time{}, true
	l.mu.Unlock()
}

// Record schedules the broadcast of a line-up channel that starts at start.
func (l *Link) Record(ctx context.Context, id string, start time.Time) error {
	cli, _, err := l.client(ctx)
	if err != nil {
		return err
	}
	if cli == nil {
		return ErrOff
	}
	paired := l.Paired(ctx, id)
	if len(paired) == 0 {
		return errors.New("tvheadend has no channel for this one")
	}
	defer l.forgetRecordings()
	return cli.Record(ctx, paired[0].UUID, start)
}

// Remove cancels a scheduled recording or stops a running one.
func (l *Link) Remove(ctx context.Context, uuid string) error {
	cli, _, err := l.client(ctx)
	if err != nil {
		return err
	}
	if cli == nil {
		return ErrOff
	}
	recs, err := l.Recordings(ctx)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if r.UUID == uuid {
			defer l.forgetRecordings()
			return cli.RemoveRecording(ctx, uuid, r.Running())
		}
	}
	return errors.New("no such recording")
}
