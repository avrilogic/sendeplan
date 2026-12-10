package tvh

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A digest-only server like tvheadend: basic credentials get 403, not a
// challenge, and the digest response is checked.
func TestDigest(t *testing.T) {
	const user, pass, realm, nonce = "u", "p", "tvheadend", "abc"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if strings.HasPrefix(h, "Basic") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !strings.HasPrefix(h, "Digest ") {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Digest realm="%s", qop=auth, nonce="%s", opaque="o"`, realm, nonce))
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		p := map[string]string{}
		for _, part := range splitParams(h[len("Digest "):]) {
			k, v, _ := strings.Cut(part, "=")
			p[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
		ha1 := md5hex(user + ":" + realm + ":" + pass)
		ha2 := md5hex(r.Method + ":" + p["uri"])
		want := md5hex(ha1 + ":" + nonce + ":" + p["nc"] + ":" + p["cnonce"] + ":auth:" + ha2)
		if p["response"] != want || p["opaque"] != "o" || p["uri"] != r.URL.Path {
			http.Error(w, "bad digest", http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"entries": []map[string]any{}})
	}))
	defer srv.Close()
	c := New(srv.URL, user, pass)
	for range 3 { // the challenge is kept; nc counts up
		if _, err := c.Channels(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	c = New(srv.URL, user, "wrong")
	if _, err := c.Channels(context.Background()); err == nil {
		t.Fatal("wrong password accepted")
	}
}

// tvheadend sends numbers where one might expect text (errors is a count).
func TestUpcoming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"entries":[{"uuid":"r1","channel":"c1","start":1796911800,"stop":1796914800,
			"disp_title":"Die Rosenheim-Cops","disp_subtitle":"x","sched_status":"scheduled","errors":0,"data_errors":0}],"total":1}`))
	}))
	defer srv.Close()
	recs, err := New(srv.URL, "", "").Upcoming(context.Background())
	if err != nil || len(recs) != 1 || recs[0].Title != "Die Rosenheim-Cops" || recs[0].Running() {
		t.Fatalf("%v %+v", err, recs)
	}
}
