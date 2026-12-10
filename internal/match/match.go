// Package match pairs tvheadend channels with MagentaTV channels.
package match

import (
	"strconv"
	"strings"

	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/tvh"
)

// How a pair was found.
const (
	ByName   = "name"   // same name once normalised
	ByNumber = "number" // same line-up number and the same first word
	ByHand   = "manual" // chosen in the web UI
	Off      = "off"    // switched off in the web UI
	None     = ""       // nothing found
)

// Result is the MagentaTV channel for one tvheadend channel.
type Result struct {
	Magenta *magentatv.Channel // nil: none
	How     string
}

// Pair finds a MagentaTV channel for every tvheadend channel. overrides maps
// a tvheadend channel UUID to a MagentaTV channel id; "" switches it off.
func Pair(tv []tvh.Channel, mg []magentatv.Channel, overrides map[string]string) map[string]Result {
	byID := map[string]*magentatv.Channel{}
	byName := map[string]*magentatv.Channel{}
	byNumber := map[string]*magentatv.Channel{}
	for i := range mg {
		c := &mg[i]
		byID[c.ID] = c
		if k := Normalize(c.Name); k != "" {
			if _, dup := byName[k]; !dup {
				byName[k] = c
			}
		}
		if c.Number != "" {
			byNumber[c.Number] = c
		}
	}
	out := make(map[string]Result, len(tv))
	for _, t := range tv {
		if id, ok := overrides[t.UUID]; ok {
			if id == "" {
				out[t.UUID] = Result{How: Off}
			} else if c := byID[id]; c != nil {
				out[t.UUID] = Result{Magenta: c, How: ByHand}
			} else {
				out[t.UUID] = Result{How: None} // the chosen channel is gone
			}
			continue
		}
		names := append([]string{t.Name}, t.Services...)
		var found *magentatv.Channel
		for _, n := range names {
			if c := byName[Normalize(n)]; c != nil {
				found = c
				break
			}
		}
		if found != nil {
			out[t.UUID] = Result{Magenta: found, How: ByName}
			continue
		}
		if c := byNumber[strconv.Itoa(t.Number)]; c != nil && t.Number > 0 {
			fw := FirstWord(c.Name)
			for _, n := range names {
				if fw != "" && FirstWord(n) == fw {
					found = c
					break
				}
			}
		}
		if found != nil {
			out[t.UUID] = Result{Magenta: found, How: ByNumber}
			continue
		}
		out[t.UUID] = Result{How: None}
	}
	return out
}

var replacer = strings.NewReplacer(
	"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "&", "und", "+", "plus",
)

// words lowers, spells out umlauts and splits into words of letters and
// digits. "SAT.1" stays one word ("sat1").
func words(s string) []string {
	s = replacer.Replace(strings.ToLower(s))
	s = strings.ReplaceAll(s, ".", "")
	return strings.FieldsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

// Normalize makes "Das Erste HD" and "das erste" the same key.
func Normalize(s string) string {
	var b strings.Builder
	for _, w := range words(s) {
		switch w {
		case "hd", "sd", "uhd", "4k":
			continue
		}
		b.WriteString(w)
	}
	return b.String()
}

// FirstWord is the first word of a name, normalised.
func FirstWord(s string) string {
	if w := words(s); len(w) > 0 {
		return w[0]
	}
	return ""
}
