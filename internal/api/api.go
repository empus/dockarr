// Package api exposes dockarr's HTTP API (REST via huma, plus SSE streams)
// and serves the embedded web UI.
package api

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/chat"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/heal"
	"github.com/empus/dockarr/internal/media"
	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/tasks"
	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

// Deps are the services the API needs. Any may be nil when only the OpenAPI
// spec is being generated.
type Deps struct {
	Config config.Config
	Store  store.Store
	Docker *docker.Client
	Stats  *docker.Collector
	// Passkeys is set from DOCKARR_URL. Without it, passkeys use dockarr's
	// name on the domain (see passkeys), or return 503 when there's none.
	Passkeys *auth.Passkeys
	Stack    *stack.Manager
	Setup    *setup.Service
	Wirer    *wiring.Wirer
	Tasks    *tasks.Registry
	Heal     *heal.Job
	// Downloads reads the Downloads page's data.
	Downloads *downloads.Hub
	// Requests reads and decides Seerr's requests.
	Requests *requests.Client
	// Chat runs the IRC bots.
	Chat    *chat.Manager
	Compose ComposeStatus
	Web     fs.FS // built SPA (index.html + assets)
	Version string
	// SetupCode, when set, must accompany the first admin account, so whoever
	// reaches a fresh install first can't take it over. SetupCodeFile holds it
	// for the installer and is removed once used.
	SetupCode, SetupCodeFile string
}

// Server holds the router and dependencies.
type Server struct {
	Deps
	api     huma.API
	mux     *http.ServeMux
	limiter *auth.Limiter
	// starts throttles unauthenticated passkey sign-in starts per IP, so one
	// client can't fill the pending ceremonies and lock everyone else out.
	starts *auth.Limiter
	// tautulli reads the Statistics page's data.
	tautulli *tautulli.Client
	// media gathers an item's details from every app.
	media *media.Service
	// derived is the passkey setup for dockarr's name on the domain, when
	// DOCKARR_URL is unset; rebuilt when that name changes.
	derived derivedPasskeys
}

const securityScheme = "session"

var secured = []map[string][]string{{securityScheme: {}}}

func init() {
	// Handlers always return initialised slices, so arrays are never null.
	huma.DefaultArrayNullable = false
}

// New builds the router and registers every route.
func New(d Deps) *Server {
	s := &Server{Deps: d, mux: http.NewServeMux(), limiter: auth.NewLimiter(5, 15*time.Minute), starts: auth.NewLimiter(20, time.Minute)}

	cfg := huma.DefaultConfig("dockarr API", d.Version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		securityScheme: {Type: "apiKey", In: "cookie", Name: sessionCookie},
	}
	s.api = humago.New(s.mux, cfg)
	s.tautulli = tautulli.New(func(ctx context.Context) (string, string, error) {
		return s.Wirer.Endpoint(ctx, "tautulli")
	})
	s.media = media.New(d.Wirer, s.tautulli)
	s.api.UseMiddleware(s.sessionMiddleware, s.auditMiddleware)

	s.registerAuth()
	s.registerAccount()
	s.registerUsers()
	s.registerPasskeys()
	s.registerContainers()
	s.registerActions()
	s.registerStack()
	s.registerTasks()
	s.registerSetup()
	s.registerPlex()
	s.registerDomain()
	s.registerSystem()
	s.registerIndexers()
	s.registerHeal()
	s.registerStats()
	s.registerDownloads()
	s.registerAdd()
	s.registerRequests()
	s.registerBackups()
	s.registerUpdates()
	s.registerLiveTV()
	s.registerStorage()
	s.registerMedia()
	s.registerChat()
	s.registerEvents()
	s.mux.Handle("GET /api/stream/stats", s.requireRole(viewer, s.streamStats))
	s.mux.Handle("GET /api/stream/downloads", s.requireRole(viewer, s.streamDownloads))
	s.mux.Handle("GET /api/stream/chat", s.requireRole(viewer, s.streamChat))
	s.mux.Handle("GET /api/stream/tasks/{id}", s.requireRole(viewer, s.streamTask))
	s.mux.Handle("GET /api/stream/logs/{id}", s.requireRole(operator, s.streamLogs)) // app logs can hold keys and addresses
	s.mux.Handle("GET /api/stream/logs", s.requireRole(operator, s.streamAllLogs))
	if d.Web != nil {
		s.mux.Handle("/", spaHandler(d.Web))
	}
	return s
}

// Handler returns the root HTTP handler. Cross-origin protection refuses
// state-changing requests from other origins (e.g. a sibling app on the same
// domain), on top of the SameSite cookie.
func (s *Server) Handler() http.Handler {
	protected := http.NewCrossOriginProtection().Handler(s.mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		protected.ServeHTTP(w, r)
	})
}

// OpenAPI returns the generated OpenAPI document.
func (s *Server) OpenAPI() *huma.OpenAPI { return s.api.OpenAPI() }
