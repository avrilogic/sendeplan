package match

import (
	"testing"

	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/tvh"
)

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"Das Erste HD":         "daserste",
		"das erste":            "daserste",
		"SAT.1 Gold":           "sat1gold",
		"BR Fernsehen Süd":     "brfernsehensued",
		"ProSieben MAXX HD":    "prosiebenmaxx",
		"Kabel Eins Doku":      "kabeleinsdoku",
		"NIEDERBAYERN TV - LA": "niederbayerntvla",
		"RTL Bremen & Nds.":    "rtlbremenundnds",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPair(t *testing.T) {
	mg := []magentatv.Channel{
		{ID: "373", Number: "1", Name: "Das Erste"},
		{ID: "9", Number: "9", Name: "Super RTL"},
		{ID: "493", Number: "493", Name: "RTL Nordrhein-Westfalen"},
		{ID: "517", Number: "517", Name: "rheinlOKal"},
		{ID: "381", Number: "4", Name: "SAT.1"},
	}
	tv := []tvh.Channel{
		{UUID: "a", Name: "Das Erste", Number: 1},
		{UUID: "b", Name: "DW", Number: 9},        // number of Super RTL, nothing alike
		{UUID: "c", Name: "RTL NRW", Number: 493}, // number and first word
		{UUID: "d", Name: "OK-TV Ludwigshafen", Number: 517, // first word from the service
			Services: []string{"RheinLokal SD ex OKTV Ludwigshafen"}},
		{UUID: "e", Name: "Sat 1", Number: 4, Services: []string{"SAT.1 HD"}},
		{UUID: "f", Name: "Das Erste", Number: 1},  // switched off by hand
		{UUID: "g", Name: "Irgendwas", Number: 77}, // chosen by hand
	}
	got := Pair(tv, mg, map[string]string{"f": "", "g": "9"})
	want := map[string]struct{ id, how string }{
		"a": {"373", ByName},
		"b": {"", None},
		"c": {"493", ByNumber},
		"d": {"517", ByNumber},
		"e": {"381", ByName},
		"f": {"", Off},
		"g": {"9", ByHand},
	}
	for uuid, w := range want {
		r := got[uuid]
		id := ""
		if r.Magenta != nil {
			id = r.Magenta.ID
		}
		if id != w.id || r.How != w.how {
			t.Errorf("%s: got %q/%q, want %q/%q", uuid, id, r.How, w.id, w.how)
		}
	}
}
