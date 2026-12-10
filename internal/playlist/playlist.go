// Package playlist writes the M3U playlist of the guide's channels, as
// tvheadend, Kodi (IPTV Simple), Jellyfin and VLC read it.
package playlist

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/magentatv"
)

// URLFunc is the address a stream gets in the list: rtp:// for players in
// the Telekom's network, http:// through sendeplan for the others.
type URLFunc func(c *magentatv.Channel, s magentatv.Stream) string

// Build lists, for every channel, its best unencrypted stream, or with
// all every unencrypted one (HD and SD). Channels without one are left
// out. tvg-id is the channel's id in guide.xml.
func Build(chans []*magentatv.Channel, all bool, url URLFunc) []byte {
	var b bytes.Buffer
	b.WriteString("#EXTM3U\n")
	for _, c := range chans {
		var streams []magentatv.Stream
		if all {
			for _, hd := range []bool{true, false} {
				for _, s := range c.Streams {
					if !s.Encrypted && s.HD == hd {
						streams = append(streams, s)
					}
				}
			}
		} else if s := c.Free(); s != nil {
			streams = append(streams, *s)
		}
		for _, s := range streams {
			name := c.Name
			if all && s.Name != "" {
				name = s.Name
			}
			fmt.Fprintf(&b, "#EXTINF:-1 tvg-id=%q tvg-chno=%q tvg-name=%q tvg-logo=%q group-title=\"TV\",%s\n%s\n",
				guide.XMLTVID(c), strings.TrimSpace(c.Number), name, c.Logo, name, url(c, s))
		}
	}
	return b.Bytes()
}
