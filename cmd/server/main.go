// Command server runs the portfolio API.
//
//	server [serve]   start the HTTP server (default)
//	server seed [file]  fill an empty database from a JSON file (default: built-in initial.json)
//	server hashpw    read a password on stdin, print a hash for PORTFOLIO_ADMIN_PASSWORD_HASH
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"portfolio-api/internal/api"
	"portfolio-api/internal/auth"
	"portfolio-api/internal/config"
	"portfolio-api/internal/notify"
	"portfolio-api/internal/seed"
	"portfolio-api/internal/store"
)

// version is stamped at build time: go build -ldflags "-X main.version=1.2.3"
var version = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "seed":
		err = seedCmd()
	case "hashpw":
		err = hashpw(os.Stdin, os.Stdout, os.Stderr)
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		usage(os.Stdout)
	default:
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `portfolio-api

Usage:
  server [serve]   start the HTTP server (default)
  server seed [file]  fill an empty database from a JSON file (default: built-in initial.json)
  server hashpw    read a password on stdin and print its hash
  server version   print the version

Configuration is read from PORTFOLIO_* environment variables; see .env.example.
`)
}

func setupLogger(cfg config.Config) {
	if cfg.IsProduction() {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version
	setupLogger(cfg)

	var notifier notify.Notifier = notify.Nop{}
	if cfg.NotifyWebhook != "" {
		u, perr := url.Parse(cfg.NotifyWebhook)
		if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("PORTFOLIO_NOTIFY_WEBHOOK must be an http(s) URL")
		}
		notifier = notify.NewWebhook(cfg.NotifyWebhook)
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	srv, err := api.New(api.Options{Config: cfg, Store: st, Notifier: notifier})
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	if cfg.GeneratedPassword {
		fmt.Fprintf(os.Stderr, "\n  No admin password configured. Generated one for this run:\n\n      %s\n\n"+
			"  Set PORTFOLIO_ADMIN_PASSWORD_HASH (see `server hashpw`) to make it permanent.\n\n", cfg.AdminPassword)
	}
	if cfg.TokenSecretEphemer {
		slog.Warn("PORTFOLIO_TOKEN_SECRET not set: using a random secret, admin tokens will not survive a restart")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "version", cfg.Version, "docs", "/docs")
		if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

func seedCmd() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	data := seed.Initial
	source := "built-in initial.json"
	if len(os.Args) > 2 {
		if data, err = os.ReadFile(os.Args[2]); err != nil {
			return err
		}
		source = os.Args[2]
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	ctx := context.Background()
	empty, err := seed.ShouldSeed(ctx, st)
	if err != nil {
		return err
	}
	if !empty {
		fmt.Println("Database already has projects; nothing seeded.")
		return nil
	}
	srv, err := api.New(api.Options{Config: cfg, Store: st})
	if err != nil {
		return err
	}
	token, err := srv.AdminToken()
	if err != nil {
		return err
	}
	if err := seed.Apply(srv.Handler(), token, data); err != nil {
		return fmt.Errorf("seeding from %s: %w", source, err)
	}
	fmt.Println("Seeded profile, projects and case studies from", source, "into", cfg.DBPath)
	return nil
}

func hashpw(in io.Reader, out, errw io.Writer) error {
	if f, ok := in.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprint(errw, "Password (input is visible; you can also pipe it in on stdin): ")
		}
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 12 {
		return errors.New("use a password of at least 12 characters")
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, hash)
	fmt.Fprintln(errw, "\nPut it in your environment as PORTFOLIO_ADMIN_PASSWORD_HASH (single-quote it in shell files).")
	return nil
}
