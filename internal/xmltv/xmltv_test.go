package xmltv

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

func TestBuild(t *testing.T) {
	start := time.Date(2026, 12, 9, 19, 15, 0, 0, time.UTC)
	doc, err := Build(
		[]Channel{{ID: "hd.daserste.de", Names: []string{"Das Erste", "Das Erste HD"}, Icon: "http://x/logo.png"}},
		[]Listing{{ChannelID: "hd.daserste.de", Programmes: []magentatv.Programme{{
			Title: "Tatort", SubTitle: "Fall & Folge <1>", Description: "Krimi",
			Start: start, Stop: start.Add(90 * time.Minute),
			Genres: []string{"Krimi"}, Season: 3, Episode: 19, Year: 2005, Country: "DE",
			Actors: []string{"A", "B"}, Rerun: true,
		}}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	s := string(doc)
	for _, want := range []string{
		`<channel id="hd.daserste.de"><display-name lang="de">Das Erste</display-name>`,
		`start="20261209191500 +0000" stop="20261209204500 +0000" channel="hd.daserste.de"`,
		`<sub-title lang="de">Fall &amp; Folge &lt;1&gt;</sub-title>`,
		`<episode-num system="xmltv_ns">2.18.</episode-num>`,
		`<episode-num system="onscreen">S3 E19</episode-num>`,
		`<previously-shown></previously-shown>`,
		`<actor>A</actor><actor>B</actor>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in\n%s", want, s)
		}
	}
	var v struct{}
	if err := xml.Unmarshal(doc, &v); err != nil {
		t.Fatalf("not well-formed: %v", err)
	}
}

func TestEpisodeOnly(t *testing.T) {
	p := programme("c", magentatv.Programme{Title: "x", Episode: 5,
		Start: time.Unix(0, 0), Stop: time.Unix(60, 0)})
	if p.EpisodeNum[0].Value != ".4." || p.EpisodeNum[1].Value != "E5" {
		t.Fatalf("got %+v", p.EpisodeNum)
	}
}
