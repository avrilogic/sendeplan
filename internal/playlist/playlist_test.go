package playlist

import (
	"strings"
	"testing"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

func TestBuild(t *testing.T) {
	hd := magentatv.Stream{Name: "Das Erste HD", Source: "87.141.215.251", Group: "232.0.20.35", Port: 10000, HD: true}
	sd := magentatv.Stream{Name: "Das Erste", Source: "87.141.215.251", Group: "232.0.10.35", Port: 10000}
	crypt := magentatv.Stream{Name: "RTL HD", Source: "87.141.215.251", Group: "232.0.20.1", Port: 10000, HD: true, Encrypted: true}
	chans := []*magentatv.Channel{
		{ID: "1", Number: "1", Name: "Das Erste", Logo: "http://l/1.png", Streams: []magentatv.Stream{sd, hd}},
		{ID: "2", Number: "2", Name: "RTL", Streams: []magentatv.Stream{crypt}},
	}
	url := func(c *magentatv.Channel, s magentatv.Stream) string { return s.URL() }

	best := string(Build(chans, false, url))
	if strings.Count(best, "#EXTINF") != 1 || !strings.Contains(best, "rtp://87.141.215.251@232.0.20.35:10000") ||
		!strings.Contains(best, `tvg-id="1.telekom.de"`) || !strings.Contains(best, `tvg-chno="1"`) {
		t.Errorf("best:\n%s", best)
	}
	all := string(Build(chans, true, url))
	if strings.Count(all, "#EXTINF") != 2 || strings.Index(all, "232.0.20.35") > strings.Index(all, "232.0.10.35") ||
		!strings.Contains(all, ",Das Erste HD\n") || strings.Contains(all, "232.0.20.1") {
		t.Errorf("all:\n%s", all)
	}
}
