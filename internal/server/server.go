// Package server is sendeplan's HTTP side: the Connect API under /api,
// the feeds (guide.xml, playlist.m3u), the streams and the web UI.
package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/avrilogic/sendeplan/gen/sendeplan/v1/sendeplanv1connect"
	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/live"
	"github.com/avrilogic/sendeplan/internal/store"
	"github.com/avrilogic/sendeplan/internal/tvlink"
)

type Server struct {
	Store   *store.Store
	Guide   *guide.Guide
	Link    *tvlink.Link
	Live    *live.Server
	Auth    *auth.Auth
	UI      fs.FS
	Version string
	Log     *slog.Logger
	Clock   func() time.Time // for tests; nil: time.Now
}

func (s *Server) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

// Handler is everything the server answers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	opts := connect.WithInterceptors(auth.Interceptor())
	for _, mount := range []func() (string, http.Handler){
		func() (string, http.Handler) { return sendeplanv1connect.NewAuthServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewUserServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewGuideServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewRecordingServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewChannelAdminServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewSettingsServiceHandler(s, opts) },
		func() (string, http.Handler) { return sendeplanv1connect.NewSystemServiceHandler(s, opts) },
	} {
		p, h := mount()
		mux.Handle("/api"+p, http.StripPrefix("/api", h))
	}
	mux.HandleFunc("GET /guide.xml", s.guideXML)
	mux.HandleFunc("GET /playlist.m3u", s.playlistM3U)
	mux.HandleFunc("GET /stream/{id}", s.streamTS)
	mux.HandleFunc("GET /live/{id}", s.liveMP4)
	mux.HandleFunc("GET /hls/{id}/{file}", s.liveHLS)
	mux.HandleFunc("POST /live/stop", s.liveStop)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.Handle("/", s.ui())
	return s.Auth.Middleware(mux)
}

// ui serves the built SvelteKit app: files as they are, every other path
// index.html, which routes in the browser.
func (s *Server) ui() http.Handler {
	files := http.FileServer(http.FS(s.UI))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" {
			if st, err := fs.Stat(s.UI, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "_app/immutable/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.UI, "index.html")
		if err != nil {
			http.Error(w, "no UI built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

// settings reads the settings or fails the call.
func (s *Server) settings(ctx context.Context) (store.Settings, error) {
	st, err := s.Store.Settings(ctx)
	if err != nil {
		return st, connect.NewError(connect.CodeInternal, err)
	}
	return st, nil
}

func invalid(msg string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(msg))
}

func notFound(msg string) error {
	return connect.NewError(connect.CodeNotFound, errors.New(msg))
}

func internal(err error) error {
	return connect.NewError(connect.CodeInternal, err)
}
