# Architecture

dockarr is one Go binary that serves a JSON API, Server-Sent Event (SSE) streams, and an embedded React single-page app (SPA). It runs in its own container with the Docker socket mounted, and manages the media stack as a **separate** set of containers.

## System context

Where dockarr sits relative to everything it manages. Only Seerr is reachable from the internet, through the Cloudflare tunnel. The admin UI stays on the LAN or your VPN.

```mermaid
flowchart TB
  subgraph lan["Home LAN / your VPN (Twingate)"]
    admin["Admin browser"]
    subgraph vm["Linux VM on Proxmox"]
      dockarr["dockarr :8484<br/>(project: dockarr)"]
      engine[("Docker Engine")]
      stack["Media stack containers<br/>(project: dockarr-stack)"]
    end
    nas[("UNAS<br/>NFS /data")]
    plex["Plex<br/>(other machine)"]
  end
  users["Seerr users"] -->|"HTTPS (*.labrix.io)"| edge["Cloudflare edge"]
  edge -->|"tunnel (cloudflared)"| stack
  admin -->|"HTTPS + passkey or password"| dockarr
  dockarr -->|"/var/run/docker.sock"| engine
  engine -->|"runs"| stack
  stack -->|"NFS"| nas
  plex -->|"NFS / SMB"| nas
  stack -->|"WireGuard via gluetun"| proton["ProtonVPN"]
  stack <-->|"API"| plex
```

## Inside dockarr

```
Browser (React SPA)
   │  REST  /api/*            (huma: typed handlers + OpenAPI)
   │  SSE   /api/stream/*     (stats, logs, task output)
   ▼
dockarr (Go)
   ├── api      routing, auth middleware, SSE, SPA fallback
   ├── auth     argon2id passwords, passkeys (WebAuthn), session tokens, login throttling
   ├── store    Store interface; sqlite engine (sqlc + golang-migrate)
   ├── catalog  embedded service manifests (YAML) and shared settings
   ├── stack    settings → compose.yaml render, plan/diff, apply via docker compose
   ├── secrets  AES-256-GCM sealing for secret settings
   ├── tasks    background jobs (apply, update) with streamed output
   ├── docker   Docker Engine client: list, inspect, logs, stats, start/stop/restart
   └── config   environment variables
   ▼
Docker daemon (unix socket)  ◀── docker compose CLI (bundled in the image)
```

```mermaid
flowchart LR
  spa["SPA<br/>TanStack Query + EventSource"] -->|"REST /api/*"| api
  spa -->|"SSE /api/stream/*"| api
  api["api<br/>huma routes + session middleware"] --> auth["auth<br/>passwords · passkeys · tokens"]
  api --> store["store.Store<br/>(interface)"]
  store --> sqlite["store/sqlite<br/>sqlc + migrations"]
  api --> docker["docker<br/>client + stats collector"]
  docker -->|"unix socket"| engine[("Docker Engine")]
  api --> stack["stack<br/>render · plan · apply"]
  stack --> catalog["catalog<br/>manifests/*.yaml"]
  stack --> store
  stack --> secrets["secrets<br/>AES-GCM box"]
  api --> tasks["tasks<br/>background jobs"]
  stack -->|"docker compose -p dockarr-stack"| engine
```

## Repository layout

```
cmd/dockarr/           entrypoint (server, `openapi` subcommand)
internal/
  api/                 HTTP routes: auth, passkeys, containers, actions, stack, tasks, stream, spa
  auth/                password hashing, passkey ceremonies, tokens, rate limiter
  catalog/             service catalog: catalog.go, validate.go, global.yaml, manifests/<id>.yaml
  config/              env-based configuration
  docker/              client.go (list/inspect/logs), stats.go (collector), control.go (start/stop/restart)
  secrets/             AES-256-GCM box for secret settings (key in secret.key)
  stack/               config.go (settings), render.go, compose.go, manager.go (plan/apply), runner.go (compose CLI)
  tasks/               in-memory background tasks with line output
  store/               store.go: the Store interface every engine implements
    storetest/         shared contract tests run against every engine
    sqlite/            SQLite engine
      schema.sql       master schema (fresh installs)
      migrations/      NNNNNN_name.up.sql / .down.sql (upgrades)
      queries/         SQL for sqlc
      sqlitedb/        sqlc-generated Go (do not edit)
web/                   React app (Vite); embed.go embeds web/dist
  src/
    app/               router, nav config
    api/               generated OpenAPI types, client, queries, live stats
    components/ui/     reusable primitives (Button, Field, Select, Switch, Badge, Panel, Card, Led, Kbd,
                       Tooltip, Modal, ConfirmDialog, Sparkline, Icon)
    components/layout/ AppShell, Sidebar, BottomNav, PageHeader
    features/<name>/   pages and feature components (auth, overview, apps, stack, tasks, palette, settings, shortcuts)
    lib/               hotkeys, prefs, list navigation, SSE hook, passkey ceremonies, formatting
    styles/            tokens.css (design tokens), global.css
deploy/compose.yaml    runs dockarr itself (compose project "dockarr")
docs/                  this documentation
```

## Updating dockarr without disrupting the stack

dockarr is a **control plane**, not part of the data path. You can update, restart or stop it, and downloads, seeding, imports, Plex and Seerr keep running. While it is down you only lose the dashboard, alerts and scheduled jobs. Six rules make this hold:

1. **Two compose projects.** dockarr runs as project `dockarr` (`deploy/compose.yaml`). The stack it generates runs as project `dockarr-stack` (`/opt/dockarr/stack/compose.yaml`). Compose only recreates containers in the project it is run against, so `up -d --build` on dockarr never touches the stack.
2. **The stack never depends on dockarr at runtime.** Stack services have no `depends_on` on dockarr and don't share its network namespace. The Docker daemon handles restarts (`restart: unless-stopped`), not dockarr. Anything that must run continuously lives in a stack container, never in dockarr's process:
   - VPN port forwarding: gluetun's up-command
   - seeding rules: qbit_manage
   - stalled-download cleanup: Cleanuparr
   - unpacking: Unpackerr
3. **No apply on start.** At startup dockarr only reads state. If a new dockarr version would render the stack differently (new defaults, newer pinned images), it shows a pending diff. Nothing changes until you apply it.
4. **Minimal apply.** Applying runs `docker compose -p dockarr-stack up -d`. Compose compares each service's config hash and recreates only services whose definition changed. You can also apply a single service.
5. **Stable rendering.** Labels and env that dockarr writes into the stack never include dockarr's own version or build info. The only label is `io.dockarr.service`. Otherwise every dockarr release would change every service's hash and recreate the whole stack.
6. **Self-update from the UI (planned).** A process can't replace its own container, so dockarr will pull the new image and start a short-lived helper container that recreates only the `dockarr` service, then exits.

```mermaid
flowchart LR
  subgraph p1["compose project: dockarr"]
    d["dockarr"]
  end
  subgraph p2["compose project: dockarr-stack"]
    g["gluetun"] --- q["qbittorrent"]
    s["sonarr · radarr · prowlarr · bazarr"]
    e["seerr · cloudflared · tautulli"]
    m["unpackerr · recyclarr · cleanuparr · qbit_manage · …"]
  end
  d -. "Docker API: read state, apply on request" .-> p2
```

```mermaid
sequenceDiagram
  actor You
  participant C as docker compose (project dockarr)
  participant D as dockarr
  participant S as stack containers
  You->>C: up -d --build
  C->>D: replace the dockarr container only
  Note over S: keep running: different project
  D->>D: migrate dockarr.db
  D->>S: read state (list, inspect, stats)
  D-->>You: dashboard, plus a diff if the stack definition changed
  You->>D: Apply (optional)
  D->>S: compose up -d: recreates only changed services
```

## Stack engine

The stack is described by **desired state** in the database and **applied state** on disk. dockarr renders one from the other and lets you apply the difference.

- **Catalog** (`internal/catalog`): one embedded YAML manifest per service (`manifests/<id>.yaml`) plus `global.yaml` for shared settings (PUID, PGID, time zone, data and scratch paths). A manifest gives the image and a **pinned tag**, category, default on/off, dependencies (`requires`), network (`network: gluetun` puts a service in gluetun's network namespace and publishes its ports on gluetun), ports, volumes, environment templates and the settings it exposes. Env values are Go templates with `setting`, `secret`, `global` and `enabled` functions. Every port gets an automatic `port_<container>` setting, so host ports can be changed. Adding a service is adding a manifest.
- **Settings** (`settings` table): a key/value store with keys `global.<key>`, `service.<id>.enabled` and `service.<id>.<key>`. Unset keys fall back to the manifest default. Values are validated by type on the way in (int, port, path, bool, enum, string, secret), and quotes and line breaks are rejected so they can't break the generated files.
- **Secrets** (`internal/secrets`): secret settings are sealed with AES-256-GCM before they reach the database, using a random key in `$DOCKARR_CONFIG_DIR/secret.key` (mode 0600) and the setting key as associated data. The API never returns a secret, only whether one is set. Secrets marked `generate` (for example Recyclarr's API key) are created automatically.
- **Rendering** (`internal/stack/render.go`): builds `compose.yaml` for project `dockarr-stack`. Each service gets `restart: unless-stopped`, capped `json-file` logs (10 MB × 3), app data under `/opt/dockarr/appdata/<id>`, and `depends_on` with `service_healthy` for services with a healthcheck. Secret env vars go to `secrets/<id>.env` (mode 0600) referenced with `env_file`, so `compose.yaml` itself holds no secrets and stays readable. `$` in values is escaped for compose.
- **Plan:** the rendered file is compared with the one on disk, service by service. Each change is an add, update or remove, plus whether only its secrets changed. The plan also lists issues (for example a required secret not set) and a unified diff of `compose.yaml`. Secret values never appear in the diff.
- **Apply** (`internal/stack/manager.go`): one at a time (a second apply gets 409). You can apply everything or chosen services; services they need that aren't deployed yet are included. Only the chosen services are merged into the on-disk file, so other pending edits stay pending.

```mermaid
sequenceDiagram
  actor You
  participant UI as Stack page
  participant M as stack.Manager
  participant FS as /config/stack
  participant C as docker compose
  You->>UI: Review & apply
  UI->>M: GET /api/stack/plan
  M->>FS: read compose.yaml + secrets/*.env
  M-->>UI: changes, issues, diff
  You->>UI: Apply
  UI->>M: POST /api/stack/apply {services}
  M-->>UI: 202 {taskId}
  UI->>M: SSE /api/stream/tasks/{id}
  M->>C: rm --stop --force (services turned off)
  M->>FS: write compose.yaml + secrets (atomic)
  M->>FS: create appdata/<id>, chown PUID:PGID
  M->>C: up --detach --pull missing [services | --remove-orphans]
  alt compose fails
    M->>FS: restore previous files (change stays pending)
  end
  M-->>UI: output lines, then end {state}
```

- **Tasks** (`internal/tasks`): long operations (apply, image update) run in the background with their output kept in memory (last 20 tasks). The browser follows one over `GET /api/stream/tasks/{id}`, which replays earlier lines and closes with an `end` event. Closing the dialog doesn't stop the task.
- **Container actions:** start, stop and restart go straight to the Docker API and work on any container, except that dockarr refuses to stop itself. **Update** (`compose pull` then `up` for one service) is only offered for stack services, because only they have a compose definition dockarr owns.
- **Compose CLI:** the image bundles the static `docker` CLI and the compose plugin. dockarr runs `docker compose --project-name dockarr-stack --project-directory /config/stack`. Bind mounts use host paths (`DOCKARR_HOST_DIR`), because the Docker daemon resolves them on the host, not inside dockarr's container.

## Backend

- **HTTP:** the standard library `net/http` mux. [huma v2](https://huma.rocks) registers typed operations on it and generates the OpenAPI 3.1 spec at `/api/openapi` (interactive docs at `/api/docs`). With `DOCKARR_TLS_CERT` and `DOCKARR_TLS_KEY` set, it serves HTTPS itself.
- **API types for the web:** `dockarr openapi` prints the spec. `npm run gen:api` turns it into `web/src/api/schema.d.ts`, and `openapi-fetch` uses those types, so frontend and backend types can't drift apart.
- **Streams:** `GET /api/stream/stats`, `GET /api/stream/logs/{id}?tail=N` and `GET /api/stream/tasks/{id}` use SSE. The data only flows server → browser, so SSE is simpler than WebSockets and reconnects automatically. WebSockets will be added only for interactive container shells.
- **Stats collector:** every 3 seconds it takes a one-shot sample of each running container in parallel and computes CPU % from the previous sample. Memory is usage minus inactive page cache, matching `docker stats`. Each sample set is fanned out to subscribers.
- **Logs:** the Docker log stream (demultiplexed unless the container uses a TTY), split into timestamp and line.

### Storage

- **Abstraction:** handlers and background jobs depend only on the `store.Store` interface.
  - `main.go` picks the engine from `DOCKARR_DATABASE_URL`. Empty means SQLite at `$DOCKARR_CONFIG_DIR/dockarr.db`.
  - A `postgres://` URL is reserved for a future PostgreSQL engine and is currently rejected with a clear error.
- **SQLite engine:** `modernc.org/sqlite` (pure Go, no cgo) with WAL, foreign keys and a 5 s busy timeout. One open connection serialises writes.
- **Queries:** written as SQL in `queries/*.sql`. [sqlc](https://sqlc.dev) generates type-safe Go into `sqlitedb/`, and the engine adapts those types to the interface.
- **Schema versions:** [golang-migrate](https://github.com/golang-migrate/migrate) tracks the version in `schema_migrations`. Migrations and `schema.sql` are embedded in the binary.
- **Drift guard:** `TestSchemaMatchesMigrations` builds one database from `schema.sql` and one by running every migration. It then compares tables, columns, indexes, collations and foreign keys.
- **Adding PostgreSQL later:**
  1. Add `internal/store/postgres` with its own `schema.sql`, `migrations/` and `queries/`.
  2. Add an `engine: postgresql` entry in `sqlc.yaml`.
  3. Run `storetest.Run` against the new engine.
  4. Add the case in `openStore`.

```mermaid
flowchart TD
  open["Open database"] --> v{"Version recorded in<br/>schema_migrations?"}
  v -- "no (fresh install)" --> load["Load schema.sql<br/>in one transaction"] --> force["Record latest<br/>migration version"]
  v -- yes --> dirty{"Dirty?"}
  dirty -- yes --> stop["Stop with an error<br/>(restore backup)"]
  dirty -- no --> up["Apply pending<br/>migrations in order"]
```

### Auth model

- **Accounts:** the first admin is created via `POST /api/auth/setup`. This works only while no users exist, enforced atomically in SQL.
- **Passwords:** hashed with argon2id (OWASP baseline parameters).
- **Sessions:** 32-byte random tokens in an `HttpOnly`, `SameSite=Strict` cookie. Only the SHA-256 of each token is stored, so a leaked database can't be used to hijack sessions. Sessions expire after 30 days and are purged hourly.
- **Protected routes:** operations marked with the `session` security scheme are enforced by one huma middleware. SSE handlers use the same check.
- **Login throttling:** 5 failed sign-ins (password or passkey) per IP per 15 minutes. `X-Forwarded-For` is ignored, because dockarr is LAN-only and not meant to sit behind a proxy.
- **CSRF:** `SameSite=Strict` cookies plus JSON-only request bodies.

### Passkeys

Passkeys use WebAuthn through [go-webauthn](https://github.com/go-webauthn/webauthn). Each admin can register any number of them, typically one per device, and list or remove each one. Passwords keep working alongside them.

- **Origin binding:**
  - Passkeys are enabled only when `DOCKARR_URL` is set.
  - The relying party ID is that URL's host name, and only that exact origin is accepted.
  - Browsers allow WebAuthn only in a secure context (HTTPS, or `localhost`) and only on a domain name, never an IP address. That's why passkeys need `https://dockarr.example.com`, not `http://192.168.1.10:8484`.
- **One step, no username:**
  - Registration requires discoverable credentials (resident keys) and user verification (biometric or PIN).
  - Sign-in therefore asks only for the passkey, and is a full replacement for the password, not a second factor.
  - The WebAuthn user handle is the 8-byte account ID.
- **Challenges:** held in memory for 5 minutes, used once, and capped at 1000 pending. Restarting dockarr cancels any ceremony in progress.
- **Storage:** the `passkeys` table holds the credential ID, owner, name, created and last-used times, and the credential record as opaque JSON. Store engines never interpret it. Sign-in saves the updated record (sign count, flags).
- **Attestation:** not verified (`none`). Any authenticator the user trusts is accepted, including iCloud Keychain, Google Password Manager, 1Password, Windows Hello and security keys.
- **Browser side:** the browser's own `PublicKeyCredential.parse*OptionsFromJSON` and `toJSON()` do the encoding, so no client library is needed.
- **Tests:** `internal/api/passkeys_test.go` drives the real HTTP API with a software authenticator (ES256), covering registration, sign-in, replay rejection and removal.

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as dockarr API
  participant P as auth.Passkeys (memory)
  participant DB as store
  Note over B,DB: Add a passkey (signed in)
  B->>A: POST /api/passkeys/begin
  A->>DB: load existing passkeys (excluded)
  A->>P: remember challenge
  A-->>B: creation options
  B->>B: navigator.credentials.create() (Touch ID, phone, key…)
  B->>A: POST /api/passkeys {name, credential}
  A->>P: take challenge (single use)
  A->>A: verify origin, RP ID, user verification
  A->>DB: insert passkey
  Note over B,DB: Sign in (no username)
  B->>A: POST /api/auth/passkey/begin
  A->>P: remember challenge
  A-->>B: request options
  B->>B: navigator.credentials.get()
  B->>A: POST /api/auth/passkey/finish {credential}
  A->>P: take challenge
  A->>DB: user + passkeys for the user handle
  A->>A: verify signature, origin, user verification
  A->>DB: save updated record, last used
  A-->>B: Set-Cookie: dockarr_session
```

## Frontend

- **Routing:** TanStack Router with code-based routes. The root route is an auth gate that shows first-run setup, sign-in, or the app shell.
- **Data:** TanStack Query for REST. `useStats` keeps **one shared** EventSource for live stats, with CPU history for sparklines and network rates derived from counters.
- **Keyboard system** (`lib/hotkeys.ts`):
  - a single global listener supporting chords (`mod+k`), sequences (`g o`) and plain keys
  - shortcuts are ignored while typing unless marked `global`
  - components register shortcuts with `useHotkeys` while mounted
  - page shortcuts override shell-level ones (`{ fallback: true }`)
  - the `?` overlay lists whatever is currently registered, so it's always accurate
- **List navigation:** `useListNav` moves focus between `[data-nav-item]` elements with `j`/`k`/arrows. Items are real links, so `↵` and clicks behave natively.
- **Preferences:** density and sidebar state are saved in `localStorage` per browser. Density is applied as `<html data-density>`, which switches the spacing and type tokens.

### Design system

Tokens live in `web/src/styles/tokens.css`. Components never hard-code colours or fonts; translucent tints use `color-mix()` on a token.

| Token | Value | Use |
|---|---|---|
| `--bg` / `--panel` / `--inset` / `--line` | `#0b0d10` / `#12161b` / `#0e1115` / `#242b34` | Ground, surfaces, input and log wells, borders |
| `--text` / `--muted` / `--light` | `#e7eaee` / `#8d97a5` / `#c9cfd8` | Text, secondary text, tooltips and key caps |
| `--accent` / `--on-accent` | `#f26a1b` / `#fff` | Primary actions only, and text on them |
| `--focus` | `#5fd7ff` | Focus rings and keyboard selection |
| `--ok` / `--warn` / `--err` / `--idle` | green / amber / red / grey | Status |
| Fonts | IBM Plex Sans, IBM Plex Sans Condensed, JetBrains Mono | UI text, uppercase labels, data and keys |

Fonts are bundled through Fontsource, so the UI makes no external requests.

## Packaging

The multi-stage `Dockerfile` builds the web app (Node), then the Go binary with `web/dist` embedded (`CGO_ENABLED=0`), and copies it into `distroless/static` together with the static `docker` CLI and compose plugin from the official `docker:cli` image.

The container runs as root because it needs the Docker socket, which is root-equivalent anyway. This is one reason the admin UI must stay on the LAN.
