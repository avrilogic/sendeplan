package guide

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// Hit is a broadcast with its channel.
type Hit struct {
	Channel *magentatv.Channel
	P       *magentatv.Programme
}

// At is the broadcast running at t on a channel, and the one after it;
// either may be nil.
func (g *Guide) At(channelID string, t time.Time) (cur, next *magentatv.Programme) {
	progs := g.Data().Progs[channelID]
	// The first broadcast that ends after t.
	i := sort.Search(len(progs), func(i int) bool { return progs[i].Stop.After(t) })
	if i == len(progs) {
		return nil, nil
	}
	if !progs[i].Start.After(t) {
		cur = &progs[i]
		if i+1 < len(progs) {
			next = &progs[i+1]
		}
		return cur, next
	}
	return nil, &progs[i]
}

// Range is a channel's broadcasts that overlap [from, to).
func (g *Guide) Range(channelID string, from, to time.Time) []magentatv.Programme {
	progs := g.Data().Progs[channelID]
	i := sort.Search(len(progs), func(i int) bool { return progs[i].Stop.After(from) })
	j := sort.Search(len(progs), func(j int) bool { return !progs[j].Start.Before(to) })
	if i >= j {
		return nil
	}
	return progs[i:j]
}

// Find is one broadcast of a channel by id.
func (g *Guide) Find(channelID, id string) *magentatv.Programme {
	progs := g.Data().Progs[channelID]
	for i := range progs {
		if progs[i].ID == id {
			return &progs[i]
		}
	}
	return nil
}

// FindAt is the broadcast of a channel that starts at t.
func (g *Guide) FindAt(channelID string, t time.Time) *magentatv.Programme {
	progs := g.Data().Progs[channelID]
	i := sort.Search(len(progs), func(i int) bool { return !progs[i].Start.Before(t) })
	if i < len(progs) && progs[i].Start.Equal(t) {
		return &progs[i]
	}
	return nil
}

// Query is what Search looks for.
type Query struct {
	Text         string
	Genre        string
	Descriptions bool
	Limit        int
}

// Search finds broadcasts that have not ended yet, earliest first. more
// reports hits beyond the limit.
func (g *Guide) Search(q Query, now time.Time) (hits []Hit, more bool) {
	words := strings.Fields(Fold(q.Text))
	if len(words) == 0 && q.Genre == "" {
		return nil, false
	}
	for _, c := range g.Channels() {
		progs := g.Data().Progs[c.ID]
		i := sort.Search(len(progs), func(i int) bool { return progs[i].Stop.After(now) })
		for ; i < len(progs); i++ {
			p := &progs[i]
			if q.Genre != "" && !slices.Contains(p.Genres, q.Genre) {
				continue
			}
			if !matches(p, words, q.Descriptions) {
				continue
			}
			hits = append(hits, Hit{Channel: c, P: p})
		}
	}
	slices.SortStableFunc(hits, func(a, b Hit) int {
		if c := a.P.Start.Compare(b.P.Start); c != 0 {
			return c
		}
		return cmp.Compare(Number(a.Channel.Number), Number(b.Channel.Number))
	})
	if q.Limit > 0 && len(hits) > q.Limit {
		return hits[:q.Limit], true
	}
	return hits, false
}

func matches(p *magentatv.Programme, words []string, desc bool) bool {
	text := Fold(p.Title + " " + p.SubTitle)
	if desc {
		text += " " + Fold(p.Description)
	}
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Fold makes text comparable: lower case, accents off, ß as ss, so
// "Tatort Münster" finds "tatort munster" and the other way round.
func Fold(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss").Replace(s)
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// GenreCount is a genre and how many upcoming broadcasts have it.
type GenreCount struct {
	Genre string
	Count int
}

// Genres counts the genres of the broadcasts that have not ended, the
// most frequent first; genres of fewer than min broadcasts are left out.
func (g *Guide) Genres(now time.Time, minCount int) []GenreCount {
	counts := map[string]int{}
	for _, c := range g.Channels() {
		progs := g.Data().Progs[c.ID]
		i := sort.Search(len(progs), func(i int) bool { return progs[i].Stop.After(now) })
		for ; i < len(progs); i++ {
			for _, gn := range progs[i].Genres {
				counts[gn]++
			}
		}
	}
	var out []GenreCount
	for gn, n := range counts {
		if n >= minCount {
			out = append(out, GenreCount{gn, n})
		}
	}
	slices.SortFunc(out, func(a, b GenreCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Genre, b.Genre)
	})
	return out
}

// OtherDates are other broadcasts with the same title that have not ended,
// on any channel of the guide, earliest first, at most limit.
func (g *Guide) OtherDates(p *magentatv.Programme, now time.Time, limit int) []Hit {
	title := Fold(p.Title)
	var out []Hit
	for _, c := range g.Channels() {
		progs := g.Data().Progs[c.ID]
		i := sort.Search(len(progs), func(i int) bool { return progs[i].Stop.After(now) })
		for ; i < len(progs); i++ {
			q := &progs[i]
			if q.ID == p.ID && q.Start.Equal(p.Start) {
				continue
			}
			if Fold(q.Title) == title {
				out = append(out, Hit{Channel: c, P: q})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Hit) int { return a.P.Start.Compare(b.P.Start) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Span is the time the guide covers, over all its channels.
func (g *Guide) Span() (from, to time.Time, count int) {
	for _, c := range g.Channels() {
		progs := g.Data().Progs[c.ID]
		if len(progs) == 0 {
			continue
		}
		count += len(progs)
		if from.IsZero() || progs[0].Start.Before(from) {
			from = progs[0].Start
		}
		if last := progs[len(progs)-1].Stop; last.After(to) {
			to = last
		}
	}
	return from, to, count
}
