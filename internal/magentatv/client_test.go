package magentatv

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTime(t *testing.T) {
	got, err := ParseTime("2026-12-08 23:55:00 UTC+01:00")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 8, 22, 55, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := ParseTime("gestern"); err == nil {
		t.Fatal("no error for junk")
	}
}

// A fake API: hands out a token, expires the first session once, and
// answers PlayBillList only with the token.
func TestClientRenewsSession(t *testing.T) {
	auths := 0
	expired := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Authenticate":
			auths++
			_ = json.NewEncoder(w).Encode(map[string]any{"retcode": "0", "csrfToken": "tok" + string(rune('0'+auths))})
		case "/PlayBillList":
			if !expired {
				expired = true
				_ = json.NewEncoder(w).Encode(map[string]any{"retcode": "-2", "desc": "session timeout"})
				return
			}
			if r.Header.Get("X_CSRFToken") != "tok2" {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"playbilllist": []map[string]any{
				{"id": "1", "name": "Tagesschau", "starttime": "2026-12-09 19:00:00 UTC+00:00", "endtime": "2026-12-09 19:15:00 UTC+00:00",
					"seasonNum": "", "subNum": "12", "genres": "Nachrichten, Info", "cast": map[string]string{"actor": "X"}},
				{"id": "-1", "name": "Platzhalter", "starttime": "2026-12-09 19:15:00 UTC+00:00", "endtime": "2026-12-09 20:00:00 UTC+00:00"},
				{"id": "2", "name": "", "starttime": "2026-12-09 19:15:00 UTC+00:00", "endtime": "2026-12-09 20:00:00 UTC+00:00"},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New()
	c.Base = srv.URL
	got, err := c.Programmes(context.Background(), "373", time.Now(), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if auths != 2 {
		t.Fatalf("authenticated %d times, want 2", auths)
	}
	if len(got) != 1 || got[0].Title != "Tagesschau" || got[0].Episode != 12 || len(got[0].Genres) != 2 || got[0].Actors[0] != "X" {
		t.Fatalf("got %+v", got)
	}
}

func TestStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/Authenticate"):
			_, _ = io.WriteString(w, `{"retcode":"0","csrfToken":"t"}`)
		default:
			_, _ = io.WriteString(w, `{"retcode":"0","channellist":[
			 {"contentId":"373","chanNo":"1","name":"Das Erste","physicalChannels":[
			  {"mediaName":"Das Erste SD","externalCode":"de-sd","multicastsourceip":"87.141.215.251","definition":"0","encrypt":"0","bitrate":"4000","embmsInfo":{"fluteMulticastIP":"232.0.10.35","fluteMulticastPort":"10000"}},
			  {"mediaName":"Das Erste HD","externalCode":"de-hd","multicastsourceip":"87.141.215.251","definition":"1","encrypt":"0","bitrate":"9000","embmsInfo":{"fluteMulticastIP":"232.0.20.35","fluteMulticastPort":"10000"}}]},
			 {"contentId":"5","chanNo":"3","name":"RTL","physicalChannels":[
			  {"mediaName":"RTL HD","multicastsourceip":"87.141.215.251","definition":"1","encrypt":"1","embmsInfo":{"fluteMulticastIP":"232.0.20.135","fluteMulticastPort":"10000"}},
			  {"mediaName":"RTL SD","multicastsourceip":"87.141.215.251","definition":"0","encrypt":"0","embmsInfo":{"fluteMulticastIP":"232.0.10.135","fluteMulticastPort":"10000"}}]},
			 {"contentId":"9","chanNo":"11","name":"Pay","physicalChannels":[
			  {"mediaName":"Pay HD","multicastsourceip":"87.141.215.251","definition":"1","encrypt":"1","embmsInfo":{"fluteMulticastIP":"232.0.20.9","fluteMulticastPort":"10000"}}]},
			 {"contentId":"10","chanNo":"12","name":"OTT only","physicalChannels":[{"mediaName":"OTT","definition":"1","encrypt":"0"}]}]}`)
		}
	}))
	defer srv.Close()
	c := New()
	c.Base = srv.URL
	chans, err := c.Channels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(chans) != 4 || len(chans[0].Streams) != 2 || len(chans[3].Streams) != 0 {
		t.Fatalf("streams: %+v", chans)
	}
	if f := chans[0].Free(); f == nil || !f.HD || f.URL() != "rtp://87.141.215.251@232.0.20.35:10000" || f.Bitrate != 9000 {
		t.Errorf("Das Erste: %+v", f)
	}
	if f := chans[1].Free(); f == nil || f.HD || f.Name != "RTL SD" {
		t.Errorf("RTL: %+v", f)
	}
	if f := chans[2].Free(); f != nil {
		t.Errorf("pay channel is free: %+v", f)
	}
}
