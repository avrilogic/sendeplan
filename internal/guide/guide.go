// Package guide holds the programme guide: the Telekom line-up and the
// broadcasts of the channels switched on. It fetches them on a schedule
// and on demand, keeps the last result in a cache file so a restart
// serves at once, and builds the XMLTV document.
package guide

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/store"
	"github.com/avrilogic/sendeplan/internal/xmltv"
)

// Source is where the guide comes from: the Telekom's API.
type Source interface {
	Channels(ctx context.Context) ([]magentatv.Channel, error)
	Programmes(ctx context.Context, channelID string, from, to time.Time) ([]magentatv.Programme, error)
}

// Data is one fetched guide.
type Data struct {
	At     time.Time
	Lineup []magentatv.Channel              // the whole line-up, by number
	Progs  map[string][]magentatv.Programme // by channel id, sorted by start
	Errors map[string]string                // channel id → why its broadcasts are missing
}

// Hook runs after every fetch with the new data and its XMLTV document;
// it reports whether it handed the guide on (to tvheadend).
type Hook func(ctx context.Context, d *Data, doc []byte) (pushed bool, err error)

type Guide struct {
	src     Source
	st      *store.Store
	log     *slog.Logger
	cache   string // path of the cache file
	workers int

	mu     sync.RWMutex
	data   *Data
	doc    []byte          // XMLTV of the channels switched on
	docGz  []byte          // the same, gzipped
	choice map[string]bool // the admin's choice, see Enabled
	state  string          // what runs, "" when idle
	next   time.Time

	runMu sync.Mutex
	kick  chan string
	hook  Hook
}

func New(src Source, st *store.Store, dataDir string, log *slog.Logger) *Guide {
	return &Guide{src: src, st: st, log: log, cache: filepath.Join(dataDir, "guide.cache"), workers: 4,
		data:   &Data{Progs: map[string][]magentatv.Programme{}, Errors: map[string]string{}},
		choice: map[string]bool{}, kick: make(chan string, 1)}
}

// SetHook sets what runs after each fetch.
func (g *Guide) SetHook(h Hook) {
	g.mu.Lock()
	g.hook = h
	g.mu.Unlock()
}

// Load reads the admin's choice and the cache of the last fetch. A missing
// or unreadable cache is no error: the first fetch fills it.
func (g *Guide) Load(ctx context.Context) error {
	choice, err := g.st.ChannelChoice(ctx)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.choice = choice
	g.mu.Unlock()
	d, err := readCache(g.cache)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			g.log.Warn("guide cache unreadable, fetching anew", "err", err)
		}
		return nil
	}
	g.install(d)
	g.log.Info("guide from cache", "fetched", d.At.Format(time.RFC3339), "channels", len(d.Progs))
	return nil
}

// Data returns the current guide. Callers must not change it.
func (g *Guide) Data() *Data {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.data
}

// XMLTV is the document of the channels switched on, nil before the first
// fetch, plainly and gzipped (it is large: 30 MB for 14 days).
func (g *Guide) XMLTV() (doc, gz []byte) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.doc, g.docGz
}

// Enabled says whether a channel is in the guide: the admin's choice, or
// by default when it has a stream that is not encrypted.
func (g *Guide) Enabled(c *magentatv.Channel) bool {
	g.mu.RLock()
	on, set := g.choice[c.ID]
	g.mu.RUnlock()
	if set {
		return on
	}
	return c.Free() != nil
}

// SetEnabled records the admin's choice and fetches soon, so channels
// switched on get their broadcasts.
func (g *Guide) SetEnabled(ctx context.Context, ids []string, on bool) error {
	if err := g.st.SetChannels(ctx, ids, on); err != nil {
		return err
	}
	choice, err := g.st.ChannelChoice(ctx)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.choice = choice
	g.mu.Unlock()
	g.rebuild()
	if on {
		g.Trigger("channels")
	}
	return nil
}

// Channels lists the channels of the guide in line-up order.
func (g *Guide) Channels() []*magentatv.Channel {
	d := g.Data()
	var out []*magentatv.Channel
	for i := range d.Lineup {
		if g.Enabled(&d.Lineup[i]) {
			out = append(out, &d.Lineup[i])
		}
	}
	return out
}

// Channel finds a channel of the line-up.
func (g *Guide) Channel(id string) *magentatv.Channel {
	d := g.Data()
	for i := range d.Lineup {
		if d.Lineup[i].ID == id {
			return &d.Lineup[i]
		}
	}
	return nil
}

// Running says what runs, "" when idle.
func (g *Guide) Running() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.state
}

// NextRun is when the next scheduled fetch is due.
func (g *Guide) NextRun() time.Time {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.next
}

func (g *Guide) setState(s string) {
	g.mu.Lock()
	g.state = s
	g.mu.Unlock()
}

// Trigger asks for a fetch soon; it never blocks.
func (g *Guide) Trigger(reason string) {
	select {
	case g.kick <- reason:
	default:
	}
}

// Loop fetches when the cache is old or missing, then every refresh
// interval of the settings and when triggered, until ctx ends.
func (g *Guide) Loop(ctx context.Context) {
	reason := "start"
	wait := 2 * time.Second
	if at := g.Data().At; !at.IsZero() {
		if age := time.Since(at); age < g.interval(ctx) {
			wait = g.interval(ctx) - age
			reason = "schedule"
		}
	}
	for {
		g.mu.Lock()
		g.next = time.Now().Add(wait)
		g.mu.Unlock()
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case reason = <-g.kick:
			timer.Stop()
		}
		g.RunOnce(ctx, reason)
		wait = g.interval(ctx)
		reason = "schedule"
	}
}

func (g *Guide) interval(ctx context.Context) time.Duration {
	st, err := g.st.Settings(ctx)
	if err != nil || st.RefreshHours < 1 {
		return 6 * time.Hour
	}
	return time.Duration(st.RefreshHours) * time.Hour
}

// RunOnce fetches once and records the outcome.
func (g *Guide) RunOnce(ctx context.Context, trigger string) store.Run {
	g.runMu.Lock()
	defer g.runMu.Unlock()
	defer g.setState("")
	run := store.Run{Start: time.Now().UTC(), Trigger: trigger}
	err := g.run(ctx, &run)
	run.End = time.Now().UTC()
	if err != nil {
		run.Error = err.Error()
		g.log.Error("fetch failed", "trigger", trigger, "err", err)
	} else {
		g.log.Info("fetch done", "trigger", trigger, "channels", run.Channels, "programmes", run.Programmes,
			"failed", run.Failed, "pushed", run.Pushed, "took", run.End.Sub(run.Start).Round(time.Millisecond))
	}
	if err := g.st.AddRun(context.WithoutCancel(ctx), run); err != nil {
		g.log.Error("save run", "err", err)
	}
	return run
}

func (g *Guide) run(ctx context.Context, run *store.Run) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	st, err := g.st.Settings(ctx)
	if err != nil {
		return err
	}
	days := min(max(st.GuideDays, 1), 21)

	g.setState("line-up")
	lineup, err := g.src.Channels(ctx)
	if err != nil {
		return err
	}
	sort.SliceStable(lineup, func(i, j int) bool { return Number(lineup[i].Number) < Number(lineup[j].Number) })

	var need []string
	for i := range lineup {
		if g.Enabled(&lineup[i]) {
			need = append(need, lineup[i].ID)
		}
	}
	from := time.Now().UTC().Add(-6 * time.Hour).Truncate(time.Hour)
	to := from.Add(time.Duration(days)*24*time.Hour + 6*time.Hour)
	progs, errs := g.fetchAll(ctx, need, from, to)

	// A channel that failed keeps what the last fetch had.
	old := g.Data()
	d := &Data{At: time.Now().UTC(), Lineup: lineup, Progs: map[string][]magentatv.Programme{}, Errors: map[string]string{}}
	for _, id := range need {
		if e := errs[id]; e != nil {
			d.Errors[id] = e.Error()
			if p := old.Progs[id]; len(p) > 0 {
				d.Progs[id] = p
			}
			continue
		}
		d.Progs[id] = progs[id]
	}
	run.Failed = len(errs)
	if len(need) > 0 && len(errs) == len(need) {
		return fmt.Errorf("no channel could be fetched: %v", firstErr(errs))
	}
	g.setState("saving")
	doc := g.install(d)
	for _, id := range need {
		if n := len(d.Progs[id]); n > 0 {
			run.Channels++
			run.Programmes += n
		}
	}
	if err := writeCache(g.cache, d); err != nil {
		g.log.Warn("write guide cache", "err", err)
	}

	g.mu.RLock()
	hook := g.hook
	g.mu.RUnlock()
	if hook != nil {
		g.setState("tvheadend")
		pushed, err := hook(ctx, d, doc)
		run.Pushed = pushed
		if err != nil {
			return fmt.Errorf("tvheadend: %w", err)
		}
	}
	return nil
}

// install makes d the current guide and builds its XMLTV document.
func (g *Guide) install(d *Data) []byte {
	g.mu.Lock()
	g.data = d
	g.mu.Unlock()
	return g.rebuild()
}

// rebuild makes the XMLTV document anew, after a fetch or a change of the
// choice.
func (g *Guide) rebuild() []byte {
	d := g.Data()
	var chans []xmltv.Channel
	var lists []xmltv.Listing
	for i := range d.Lineup {
		c := &d.Lineup[i]
		p := d.Progs[c.ID]
		if !g.Enabled(c) || len(p) == 0 {
			continue
		}
		chans = append(chans, xmltv.Channel{ID: XMLTVID(c), Names: Names(c), Icon: c.Logo})
		lists = append(lists, xmltv.Listing{ChannelID: XMLTVID(c), Programmes: p})
	}
	doc, err := xmltv.Build(chans, lists)
	if err != nil {
		g.log.Error("build xmltv", "err", err)
		return nil
	}
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
	_, _ = zw.Write(doc)
	_ = zw.Close()
	g.mu.Lock()
	g.doc, g.docGz = doc, gz.Bytes()
	g.mu.Unlock()
	return doc
}

// XMLTVID is a channel's id in the XMLTV document and the playlist's
// tvg-id: the Telekom's content id, which stays when names change.
func XMLTVID(c *magentatv.Channel) string { return c.ID + ".telekom.de" }

// Names are the names a channel goes by, the line-up's first, then those
// of its streams ("Das Erste HD"), which helps players that pair by name.
func Names(c *magentatv.Channel) []string {
	names := []string{c.Name}
	seen := map[string]bool{strings.ToLower(c.Name): true}
	for _, s := range c.Streams {
		if k := strings.ToLower(s.Name); s.Name != "" && !seen[k] {
			seen[k] = true
			names = append(names, s.Name)
		}
	}
	return names
}

func (g *Guide) fetchAll(ctx context.Context, ids []string, from, to time.Time) (map[string][]magentatv.Programme, map[string]error) {
	work := make(chan string)
	var mu sync.Mutex
	progs := map[string][]magentatv.Programme{}
	errs := map[string]error{}
	done := 0
	var wg sync.WaitGroup
	for range g.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range work {
				p, err := g.fetchOne(ctx, id, from, to)
				mu.Lock()
				if err != nil {
					errs[id] = err
				} else {
					progs[id] = p
				}
				done++
				g.setState(fmt.Sprintf("broadcasts %d/%d", done, len(ids)))
				mu.Unlock()
			}
		}()
	}
	for _, id := range ids {
		work <- id
	}
	close(work)
	wg.Wait()
	return progs, errs
}

// fetchOne asks in slices of four days, which keeps answers small, and
// tries a failed slice again a few times.
func (g *Guide) fetchOne(ctx context.Context, id string, from, to time.Time) ([]magentatv.Programme, error) {
	var all []magentatv.Programme
	seen := map[string]bool{}
	for a := from; a.Before(to); a = a.Add(4 * 24 * time.Hour) {
		b := a.Add(4 * 24 * time.Hour)
		if b.After(to) {
			b = to
		}
		var got []magentatv.Programme
		var err error
		for attempt := range 3 {
			if got, err = g.src.Programmes(ctx, id, a, b); err == nil {
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 2 * time.Second):
			}
		}
		if err != nil {
			return nil, err
		}
		for _, p := range got {
			key := p.ID + p.Start.String()
			if !seen[key] {
				seen[key] = true
				all = append(all, p)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Start.Before(all[j].Start) })
	// Drop the overlaps the API sometimes has at slice edges.
	out := all[:0]
	for _, p := range all {
		if n := len(out); n > 0 && !p.Start.After(out[n-1].Start) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// Number is a line-up position as a number; channels without one go last.
func Number(n string) int {
	v, err := strconv.Atoi(strings.TrimSpace(n))
	if err != nil {
		return 1 << 30
	}
	return v
}

func firstErr(m map[string]error) error {
	for _, e := range m {
		return e
	}
	return errors.New("unknown")
}

// The cache is the Data, gob in gzip, written atomically.

const cacheVersion = 1

type cacheFile struct {
	Version int
	Data    Data
}

func writeCache(path string, d *Data) error {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := gob.NewEncoder(zw).Encode(cacheFile{Version: cacheVersion, Data: *d}); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readCache(path string) (*Data, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var c cacheFile
	if err := gob.NewDecoder(zr).Decode(&c); err != nil {
		return nil, err
	}
	if c.Version != cacheVersion {
		return nil, fmt.Errorf("cache version %d", c.Version)
	}
	if c.Data.Progs == nil {
		c.Data.Progs = map[string][]magentatv.Programme{}
	}
	if c.Data.Errors == nil {
		c.Data.Errors = map[string]string{}
	}
	return &c.Data, nil
}
