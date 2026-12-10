// Package xmltv writes XMLTV documents (https://wiki.xmltv.org/index.php/XMLTVFormat).
package xmltv

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"

	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// Channel is one <channel>.
type Channel struct {
	ID    string
	Names []string // the first is the one tvheadend matches by name
	Icon  string
}

// Listing is the programmes of one channel.
type Listing struct {
	ChannelID  string
	Programmes []magentatv.Programme
}

type doc struct {
	XMLName    xml.Name     `xml:"tv"`
	Generator  string       `xml:"generator-info-name,attr"`
	Channels   []xChannel   `xml:"channel"`
	Programmes []xProgramme `xml:"programme"`
}

type lang struct {
	Lang  string `xml:"lang,attr,omitempty"`
	Value string `xml:",chardata"`
}

type icon struct {
	Src string `xml:"src,attr"`
}

type xChannel struct {
	ID    string `xml:"id,attr"`
	Names []lang `xml:"display-name"`
	Icon  *icon  `xml:"icon,omitempty"`
}

type credits struct {
	Directors []string `xml:"director,omitempty"`
	Actors    []string `xml:"actor,omitempty"`
	Writers   []string `xml:"writer,omitempty"`
	Producers []string `xml:"producer,omitempty"`
}

type episodeNum struct {
	System string `xml:"system,attr"`
	Value  string `xml:",chardata"`
}

type xProgramme struct {
	Start      string       `xml:"start,attr"`
	Stop       string       `xml:"stop,attr"`
	Channel    string       `xml:"channel,attr"`
	Title      lang         `xml:"title"`
	SubTitle   *lang        `xml:"sub-title,omitempty"`
	Desc       *lang        `xml:"desc,omitempty"`
	Credits    *credits     `xml:"credits,omitempty"`
	Date       string       `xml:"date,omitempty"`
	Categories []lang       `xml:"category,omitempty"`
	Country    string       `xml:"country,omitempty"`
	Icon       *icon        `xml:"icon,omitempty"`
	EpisodeNum []episodeNum `xml:"episode-num,omitempty"`
	Previously *struct{}    `xml:"previously-shown,omitempty"`
}

const timeFormat = "20060102150405 -0700"

// Build renders the document.
func Build(channels []Channel, listings []Listing) ([]byte, error) {
	d := doc{Generator: "sendeplan"}
	for _, c := range channels {
		xc := xChannel{ID: c.ID}
		for _, n := range c.Names {
			xc.Names = append(xc.Names, lang{Lang: "de", Value: n})
		}
		if c.Icon != "" {
			xc.Icon = &icon{Src: c.Icon}
		}
		d.Channels = append(d.Channels, xc)
	}
	for _, l := range listings {
		for _, p := range l.Programmes {
			d.Programmes = append(d.Programmes, programme(l.ChannelID, p))
		}
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	buf.WriteString("<!DOCTYPE tv SYSTEM \"xmltv.dtd\">\n")
	enc := xml.NewEncoder(&buf)
	if err := enc.Encode(d); err != nil {
		return nil, fmt.Errorf("xmltv: %w", err)
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

func programme(channel string, p magentatv.Programme) xProgramme {
	x := xProgramme{
		Start:   p.Start.UTC().Format(timeFormat),
		Stop:    p.Stop.UTC().Format(timeFormat),
		Channel: channel,
		Title:   lang{Lang: "de", Value: p.Title},
		Country: p.Country,
	}
	if p.SubTitle != "" {
		x.SubTitle = &lang{Lang: "de", Value: p.SubTitle}
	}
	if p.Description != "" {
		x.Desc = &lang{Lang: "de", Value: p.Description}
	}
	if len(p.Actors)+len(p.Directors)+len(p.Writers)+len(p.Producers) > 0 {
		x.Credits = &credits{Directors: p.Directors, Actors: p.Actors, Writers: p.Writers, Producers: p.Producers}
	}
	if p.Year > 0 {
		x.Date = strconv.Itoa(p.Year)
	}
	for _, g := range p.Genres {
		x.Categories = append(x.Categories, lang{Lang: "de", Value: g})
	}
	if p.Image != "" {
		x.Icon = &icon{Src: p.Image}
	}
	if p.Season > 0 || p.Episode > 0 {
		// xmltv_ns counts from zero: "season.episode.part".
		ns := ""
		if p.Season > 0 {
			ns = strconv.Itoa(p.Season - 1)
		}
		ns += "."
		if p.Episode > 0 {
			ns += strconv.Itoa(p.Episode - 1)
		}
		ns += "."
		x.EpisodeNum = append(x.EpisodeNum, episodeNum{System: "xmltv_ns", Value: ns})
		on := ""
		if p.Season > 0 {
			on = fmt.Sprintf("S%d", p.Season)
		}
		if p.Episode > 0 {
			if on != "" {
				on += " "
			}
			on += fmt.Sprintf("E%d", p.Episode)
		}
		x.EpisodeNum = append(x.EpisodeNum, episodeNum{System: "onscreen", Value: on})
	}
	if p.Rerun {
		x.Previously = &struct{}{}
	}
	return x
}
