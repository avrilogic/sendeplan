// sendeplan is a TV guide for the Telekom's IPTV (MagentaTV): it fetches
// the line-up and the programme of the next weeks, shows them in the
// browser, plays the unencrypted channels there, and hands guide.xml and
// a playlist to tvheadend, Kodi, Jellyfin and other players.
//
//	sendeplan               serve (configuration below)
//	sendeplan passwd NAME   set a user's password (from SENDEPLAN_PASSWORD
//	                        or asked for), e.g. when the admin's is lost
//	sendeplan version
//
// Environment:
//
//	SENDEPLAN_LISTEN          address to listen on, default :8080
//	SENDEPLAN_DATA            directory for the database and the cache, default ./data
//	SENDEPLAN_ADMIN_PASSWORD  password of the first user "admin"; without it
//	                          one is made up and logged once
//	SENDEPLAN_FFMPEG          ffmpeg for watching in the browser, default ffmpeg
//
// Everything else is set in the web UI.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/avrilogic/sendeplan/internal/auth"
	"github.com/avrilogic/sendeplan/internal/guide"
	"github.com/avrilogic/sendeplan/internal/live"
	"github.com/avrilogic/sendeplan/internal/magentatv"
	"github.com/avrilogic/sendeplan/internal/server"
	"github.com/avrilogic/sendeplan/internal/store"
	"github.com/avrilogic/sendeplan/internal/tvlink"
	"github.com/avrilogic/sendeplan/web"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sendeplan:", err)
		os.Exit(1)
	}
}

func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "version", "-version", "--version":
		fmt.Println(version)
		return nil
	case "serve", "passwd":
	default:
		return fmt.Errorf("unknown command %q: serve, passwd NAME or version", cmd)
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	dir := env("SENDEPLAN_DATA", "data")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dir, "sendeplan.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cmd == "passwd" {
		if len(os.Args) != 3 {
			return errors.New("usage: sendeplan passwd NAME")
		}
		return passwd(ctx, st, os.Args[2])
	}
	if err := firstUser(ctx, st, log); err != nil {
		return err
	}
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}

	g := guide.New(magentatv.New(), st, dir, log)
	if err := g.Load(ctx); err != nil {
		return err
	}
	link := tvlink.New(st, g, log)
	g.SetHook(link.Hook)
	lv := live.New(env("SENDEPLAN_FFMPEG", "ffmpeg"), settings.LiveMax, log)

	au := auth.New(st)
	au.SetPolicy(settings)
	srv := &server.Server{Store: st, Guide: g, Link: link, Live: lv, Auth: au, UI: web.FS(),
		Version: version, Log: log}
	hs := &http.Server{Addr: env("SENDEPLAN_LISTEN", ":8080"), Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	go g.Loop(ctx)
	go func() {
		for {
			_ = st.PruneSessions(ctx, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	}()
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", hs.Addr, "version", version, "data", dir)
		errc <- hs.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return hs.Shutdown(shut)
}

// firstUser makes the user "admin" when there is no user yet.
func firstUser(ctx context.Context, st *store.Store, log *slog.Logger) error {
	n, _, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	pw := os.Getenv("SENDEPLAN_ADMIN_PASSWORD")
	made := pw == ""
	if made {
		pw = store.NewKey()[:16]
	} else if err := auth.CheckPassword(pw); err != nil {
		return fmt.Errorf("SENDEPLAN_ADMIN_PASSWORD: %w", err)
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := st.CreateUser(ctx, store.User{Name: "admin", PasswordHash: hash, Role: store.RoleAdmin, Created: time.Now().UTC()}); err != nil {
		return err
	}
	if made {
		log.Warn("first start: sign in as admin with this password and change it", "user", "admin", "password", pw)
	} else {
		log.Info("first start: user admin made with SENDEPLAN_ADMIN_PASSWORD")
	}
	return nil
}

func passwd(ctx context.Context, st *store.Store, name string) error {
	if _, err := st.User(ctx, name); err != nil {
		return fmt.Errorf("user %q: %w", name, err)
	}
	pw := os.Getenv("SENDEPLAN_PASSWORD")
	if pw == "" {
		fmt.Fprintf(os.Stderr, "new password for %s: ", name)
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return err
		}
		pw = strings.TrimRight(line, "\r\n")
	}
	if err := auth.CheckPassword(pw); err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := st.UpdateUser(ctx, name, 0, hash); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "password of %s set; their sessions ended\n", name)
	return nil
}
