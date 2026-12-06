// Command dockarr runs the dockarr web server.
//
// Usage:
//
//	dockarr            start the server
//	dockarr openapi    print the OpenAPI spec (used to generate web types)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/empus/dockarr/internal/api"
	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite"
	"github.com/empus/dockarr/web"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "openapi" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(api.New(api.Deps{Version: version}).OpenAPI()); err != nil {
			slog.Error("encode openapi", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	dc, err := docker.New()
	if err != nil {
		return err
	}
	defer dc.Close()

	var passkeys *auth.Passkeys
	if cfg.URL != "" {
		if passkeys, err = auth.NewPasskeys(cfg.URL); err != nil {
			return err
		}
	}

	stats := docker.NewCollector(dc, 3*time.Second)
	go stats.Run(ctx)
	go purgeSessions(ctx, st)

	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(api.Deps{Config: cfg, Store: st, Docker: dc, Stats: stats, Passkeys: passkeys, Web: dist, Version: version}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: SSE streams are long-lived.
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	slog.Info("dockarr listening", "addr", cfg.Addr, "tls", cfg.TLS(), "url", cfg.URL, "version", version, "config", cfg.ConfigDir)
	serve := srv.ListenAndServe
	if cfg.TLS() {
		serve = func() error { return srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey) }
	}
	if err := serve(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// openStore picks the database engine from DOCKARR_DATABASE_URL.
func openStore(ctx context.Context, cfg config.Config) (store.Store, error) {
	switch u := cfg.DatabaseURL; {
	case u == "":
		return sqlite.Open(ctx, cfg.DBPath())
	case strings.HasPrefix(u, "postgres://"), strings.HasPrefix(u, "postgresql://"):
		return nil, errors.New("postgres is not supported yet; unset DOCKARR_DATABASE_URL to use SQLite")
	default:
		return nil, fmt.Errorf("DOCKARR_DATABASE_URL: unsupported scheme in %q", strings.SplitN(u, "://", 2)[0])
	}
}

func purgeSessions(ctx context.Context, st store.Store) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := st.PurgeExpiredSessions(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("purge sessions", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
