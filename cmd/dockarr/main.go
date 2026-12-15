// Command dockarr runs the dockarr web server.
//
// Usage:
//
//	dockarr                  start the server
//	dockarr openapi          print the OpenAPI spec (used to generate web types)
//	dockarr passwd USERNAME  give an account a new random password and print it
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/empus/dockarr/internal/api"
	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/chat"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/heal"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite"
	"github.com/empus/dockarr/internal/tasks"
	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
	"github.com/empus/dockarr/web"
)

// version, commit and committed (the commit's date, RFC 3339) are set at
// build time with -ldflags "-X main.version=…": by make and by the image build.
var version, commit, committed = "dev", "", ""

// build is what dockarr was built from, as the IRC bots' version command shows it.
func build() chat.Build {
	b := chat.Build{Commit: commit, Started: time.Now()}
	b.Committed, _ = time.Parse(time.RFC3339, committed)
	return b
}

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
	if len(os.Args) > 1 && os.Args[1] == "passwd" {
		pw, err := resetPassword(context.Background(), config.Load(), os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "dockarr passwd:", err)
			os.Exit(1)
		}
		fmt.Printf("New password for %s: %s\nSign in with it, then change it on the Account page. Every session was signed out.\n", os.Args[2], pw)
		return
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	host.UseDockerDesktop()
	defer host.Stop() // no script dockarr started outlives it
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	setupCode, setupCodeFile, err := firstRunCode(ctx, st, cfg.ConfigDir)
	if err != nil {
		return err
	}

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

	cat, err := catalog.Load()
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
	}
	if err := macDefaults(cat, cfg); err != nil {
		return err
	}
	box, err := secrets.Open(filepath.Join(cfg.ConfigDir, "secret.key"))
	if err != nil {
		return err
	}
	if !filepath.IsAbs(cfg.HostDir) {
		return fmt.Errorf("DOCKARR_HOST_DIR must be an absolute path, got %q", cfg.HostDir)
	}
	stackDir := filepath.Join(cfg.ConfigDir, "stack")
	stk := stack.NewManager(st, box, cat, stack.Paths{
		Dir:         stackDir,
		AppData:     filepath.Join(cfg.ConfigDir, "appdata"),
		HostAppData: filepath.Join(cfg.HostDir, "appdata"),
		Backups:     filepath.Join(cfg.ConfigDir, "backups"),
		HostBackups: filepath.Join(cfg.HostDir, "backups"),
		Self:        selfURL(cfg),
		// On a Mac, Docker's "host" network is Docker Desktop's VM.
		NoHostNetwork: runtime.GOOS == "darwin",
		Arch:          runtime.GOARCH,
	}, stack.CLI{Dir: stackDir})

	wirer := wiring.New(stk, host.CLI{})
	wizard := setup.New(st, stk, host.CLI{}, machine(), wirer)
	wizard.Self = setup.Self{Version: version, Image: os.Getenv("DOCKARR_IMAGE"), DeployDir: os.Getenv("DOCKARR_DEPLOY_DIR"),
		Log: filepath.Join(cfg.ConfigDir, "update.log"), HostLog: filepath.Join(cfg.HostDir, "update.log")}
	stk.Preflight = wizard.Preflight
	hub := downloads.New(wirer.Access)
	healer := heal.New(wizard, wirer, hub, st)
	seerr := requests.New(wirer.Access)
	chatSys := &chatSystem{docker: dc, setup: wizard, wirer: wirer, healer: healer,
		tautulli: tautulli.New(func(ctx context.Context) (string, string, error) { return wirer.Endpoint(ctx, "tautulli") })}
	bots := chat.New(chat.Deps{Store: st, Box: box, Version: version, Build: build(), Notify: wizard.Notify,
		Downloads: hub, Seerr: seerr, System: chatSys})
	wizard.Alerts = bots.Alert
	go healer.Run(ctx)
	go wizard.RunBackups(ctx)
	go wizard.RunUpdateChecks(ctx)
	go wizard.RecheckAfterUpgrade(ctx)
	go wizard.RecheckDaily(ctx)
	stats := docker.NewCollector(dc, 3*time.Second, stack.Ours)
	go stats.Run(ctx)
	go purgeSessions(ctx, st)

	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	apiSrv := api.New(api.Deps{Config: cfg, Store: st, Docker: dc, Stats: stats, Passkeys: passkeys, Web: dist,
		Stack: stk, Setup: wizard, Wirer: wirer, Heal: healer, Downloads: hub, Requests: seerr, Chat: bots, Tasks: tasks.New(), Compose: composeStatus(ctx), Version: version,
		SetupCode: setupCode, SetupCodeFile: setupCodeFile})
	chatSys.restart = apiSrv.RestartApp
	botsDone := make(chan struct{})
	go func() {
		bots.Run(ctx)
		close(botsDone)
	}()
	defer func() {
		// The bots send QUIT as dockarr stops; give them a moment to.
		select {
		case <-botsDone:
		case <-time.After(3 * time.Second):
		}
	}()
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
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

func composeStatus(ctx context.Context) api.ComposeStatus {
	v, err := stack.ComposeVersion(ctx)
	if err != nil {
		slog.Warn("docker compose unavailable; stack changes can't be applied", "err", err)
		return api.ComposeStatus{Error: err.Error()}
	}
	return api.ComposeStatus{Available: true, Version: v}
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

// firstRunCode returns a one-time code needed to create the first admin
// account, while there's none, so whoever reaches a fresh install first can't
// claim it. It's logged and written to setup-code (0600) for the installer.
func firstRunCode(ctx context.Context, st store.Store, dir string) (code, file string, err error) {
	if n, err := st.CountUsers(ctx); err != nil || n > 0 {
		return "", "", err
	}
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	code, file = hex.EncodeToString(b), filepath.Join(dir, "setup-code")
	if err := os.WriteFile(file, []byte(code+"\n"), 0o600); err != nil {
		return "", "", fmt.Errorf("write setup code: %w", err)
	}
	slog.Warn("no admin account yet: open dockarr and create it with this setup code", "code", code)
	return code, file, nil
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

// macDefaults replaces Linux-only defaults when dockarr runs natively on a
// Mac: macOS has no /data or /scratch, NAS shares mount in /Volumes, and
// Docker Desktop maps file ownership to the Mac user.
func macDefaults(cat *catalog.Catalog, cfg config.Config) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	dir, err := filepath.Abs(cfg.ConfigDir)
	if err != nil {
		return err
	}
	for k, v := range map[string]string{
		"data_dir":    "/Volumes/media",
		"scratch_dir": filepath.Join(dir, "scratch"),
		"puid":        strconv.Itoa(os.Getuid()),
		"pgid":        strconv.Itoa(os.Getgid()),
	} {
		if err := cat.SetGlobalDefault(k, v); err != nil {
			return err
		}
	}
	return nil
}

// machine is where the stack's folders, mounts and ports live: the Mac itself
// when dockarr runs natively there (Docker Desktop), otherwise the Linux
// Docker host, reached through a helper container.
// selfURL is dockarr's web UI as the stack's containers reach it, so Traefik
// can serve it on the domain; empty when dockarr serves HTTPS itself.
func selfURL(cfg config.Config) string {
	_, port, err := net.SplitHostPort(cfg.Addr)
	if cfg.TLS() || err != nil || port == "" {
		return ""
	}
	return "http://host.docker.internal:" + port
}

func machine() host.Machine {
	if runtime.GOOS == "darwin" {
		return host.Local{}
	}
	return host.DockerHost{Docker: host.CLI{}}
}
