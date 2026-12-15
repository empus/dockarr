# Architecture

dockarr is one Go binary that serves a JSON API, Server-Sent Event (SSE) streams, and an embedded React single-page app (SPA). It runs in its own container with the Docker socket mounted, and manages the media stack as a **separate** set of containers. Package doc comments and the files named below hold the detail; this page is the map.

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
    nas[("NAS share (NFS or SMB) or local disk<br/>/data")]
    plex["Plex<br/>(other machine)"]
  end
  users["Seerr users"] -->|"HTTPS (*.labrix.io)"| edge["Cloudflare edge"]
  edge -->|"tunnel (cloudflared)"| stack
  admin -->|"HTTPS + passkey or password"| dockarr
  dockarr -->|"/var/run/docker.sock"| engine
  engine -->|"runs"| stack
  stack -->|"NFS / SMB"| nas
  plex -->|"NFS / SMB"| nas
  stack -->|"WireGuard or OpenVPN via gluetun"| vpnp["VPN provider (ProtonVPN, PIA, …)"]
  stack <-->|"API"| plex
```

## Inside dockarr

The browser talks to dockarr over REST (`/api/*`, typed huma handlers with an OpenAPI spec) and SSE (`/api/stream/*`: stats, one app's or every app's logs, downloads, task output, IRC bots). dockarr drives Docker through its socket and the bundled `docker compose` CLI.

```mermaid
flowchart LR
  spa["SPA<br/>TanStack Query + EventSource"] -->|"REST /api/*"| api
  spa -->|"SSE /api/stream/*"| api
  api["api<br/>huma routes + session middleware"] --> auth["auth<br/>passwords · passkeys · sessions"]
  api --> store["store.Store<br/>(interface)"]
  store --> sqlite["store/sqlite<br/>sqlc + migrations"]
  api --> docker["docker<br/>client + stats collector"]
  docker -->|"unix socket"| engine[("Docker Engine")]
  api --> stack["stack<br/>render · plan · apply"]
  stack --> catalog["catalog<br/>manifests/*.yaml"]
  stack --> store
  stack --> secrets["secrets<br/>AES-GCM box"]
  api --> tasks["tasks<br/>background jobs"]
  api --> setup["setup<br/>Settings steps: checks + actions"]
  api --> chat["chat<br/>IRC bots"]
  setup -->|"alerts"| chat
  chat --> irc["irc<br/>IRCv3 client"]
  irc -->|"TCP/TLS, or a proxy"| ircnet[("IRC networks")]
  heal["heal<br/>self-heal job"] --> setup
  setup --> stack
  setup --> wiring["wiring<br/>the apps' own APIs"]
  setup --> hostpkg["host<br/>helper containers"]
  hostpkg -->|"docker run / exec"| engine
  stack -->|"docker compose -p dockarr-stack"| engine
```

## Repository layout

Described by package; see each package's doc comment for its files.

```
cmd/dockarr/         entrypoint (server, `openapi` and `passwd` subcommands)
internal/
  api/               HTTP routes (huma), SSE streams, roles, the SPA fallback
  chat/              the IRC bots: settings, users, commands, alerts, request watching (networks.yaml: presets)
  irc/               an IRCv3 client: registration, SASL, flood control, channels, account tracking, proxies
  irctext/           IRC text: formatting codes, emoji, tables, units, splitting lines to fit
  auth/              password hashing, passkeys, session tokens, login throttling
  catalog/           service manifests (manifests/<id>.yaml), shared settings (global.yaml), VPN providers
  cloudflare/        Cloudflare API: zones, DNS records, tunnels
  config/            environment variables
  docker/            Docker Engine client: list, inspect, logs, stats, start/stop/restart
  downloads/         the Downloads page: client and Sonarr/Radarr readers, the live hub, actions
  heal/              the self-heal job and what it notifies
  host/              commands on the Docker host and in helper containers
  media/             an item's details from every app, for the details panel
  nas/               a NAS's health through its own API (UniFi, TrueNAS, Unraid, Synology), read-only
  notify/            alerts to Discord and Pushover
  plex/              plex.tv sign-in and servers; Plex Media Server libraries and Live TV
  registry/          image tags from registries, for updates
  requests/          the Requests page: Seerr's requests, approve and decline
  safehttp/          HTTP clients that drop credential headers on cross-host redirects
  secrets/           AES-256-GCM sealing of secret settings
  setup/             the Settings steps (setup.go lists them; one *_step.go each), backups, updates, storage, self-heal repairs
  stack/             settings → compose.yaml, plan and diff, apply via docker compose
  store/             the Store interface
    storetest/       shared contract tests run against every engine
    sqlite/          SQLite engine: schema.sql, migrations/, queries/, sqlitedb/ (sqlc-generated, do not edit)
  sysstat/           the whole machine's CPU and memory
  tasks/             background tasks with streamed output
  tautulli/          Tautulli API client and the Statistics charts
  version/           comparing image tags of the same shape
  wiring/            connects the apps through their own APIs: a file per app, indexers, Live TV
web/                 React app (Vite); embed.go embeds web/dist
  src/
    app/             router and nav
    api/             generated OpenAPI types, client, queries, live stats
    components/      ui/ (shared primitives), layout/ (shell, top bar, sidebar, bottom nav)
    features/<name>/ a folder per page or feature (setup/ is the Settings page)
    lib/             hotkeys, preferences, themes, list navigation, SSE, passkeys, formatting
    styles/          tokens.css (design tokens), global.css
    themes/          one JSON file per colour theme
deploy/compose.yaml  runs dockarr itself (compose project "dockarr")
install.sh           installs or updates dockarr on a host
docs/                this documentation
```

## Updating dockarr without disrupting the stack

dockarr is a **control plane**, not part of the data path. You can update, restart or stop it, and downloads, seeding, imports, Plex and Seerr keep running; while it's down you only lose the dashboard, alerts and scheduled jobs. Six rules make this hold:

1. **Two compose projects.** dockarr is project `dockarr` (`deploy/compose.yaml`); the stack is `dockarr-stack` (`/opt/dockarr/stack/compose.yaml`). Compose only recreates containers in the project it runs against.
2. **The stack never depends on dockarr at runtime.** No `depends_on` on dockarr, no shared network namespace; dockarr joins the stack's network, never the other way round. Docker handles restarts (`restart: unless-stopped`). Anything that must run continuously lives in a stack container: VPN port forwarding (gluetun's up-command), seeding rules (qbit_manage), stalled-download clean-up (Cleanuparr), unpacking (Unpackerr). [Self-heal](#self-heal) is a repair layer on top, in dockarr's process; nothing depends on it.
3. **No apply on start.** At startup dockarr only reads state. If a new version would render the stack differently, it shows a pending diff; nothing changes until you apply it.
4. **Minimal apply.** `docker compose -p dockarr-stack up -d` recreates only services whose config hash changed. You can apply a single service.
5. **Stable rendering.** No dockarr version or build info in stack labels or env (the only label is `io.dockarr.service`, plus a config fingerprint, below). Otherwise every release would recreate the whole stack.
6. **Self-update from the UI** uses a short-lived helper container that recreates only the `dockarr` service (see [Updates](#updates)). `DOCKARR_IMAGE` tells a release image (`ghcr.io/empus/dockarr:vX.Y.Z`) from a source build (`dockarr:local`).

```mermaid
sequenceDiagram
  actor You
  participant C as docker compose (project dockarr)
  participant D as dockarr
  participant S as stack containers (project dockarr-stack)
  You->>C: pull, up -d (install.sh or Update dockarr)
  C->>D: replace the dockarr container only
  Note over S: keep running: different project
  D->>D: migrate dockarr.db
  D->>S: read state (list, inspect, stats)
  D-->>You: dashboard, plus a diff if the stack definition changed
  You->>D: Apply (optional)
  D->>S: compose up -d: recreates only changed services
```

## Stack engine

The stack is **desired state** in the database and **applied state** on disk. dockarr renders one from the other and applies the difference on request.

- **Catalog** (`internal/catalog`): one embedded manifest per service (`manifests/<id>.yaml`) plus `global.yaml` for shared settings. A manifest gives the image and a **pinned tag** (never `latest`; `arm64_tag` for images with a separate arm64 tag), dependencies, network (`network: gluetun`, or `vpn: gluetun` to follow the service's `vpn` setting; `host_network`), ports, volumes, env templates, config `files`, `ini` patches and the settings it exposes. Env values and files are Go templates (`setting`, `secret`, `secretOf`, `global`, `routes`, `provider`, `perMinute`…; see `internal/stack/render.go`). Every port gets a `port_<container>` setting (a port can be `protocol: both`, `same_inside` when the app announces it so host and container ports must match, and `without_vpn` to publish it only while the service isn't routed, with its setting shown only then), and every service a `container_name` setting (default its ID, validated as a Docker name, unique across the stack). Code that names a container (`docker exec`, `inspect`, `stop`, `logs`…) uses `stack.Manager.Container(id)`, the name in the applied `compose.yaml`, so a rename counts once it's applied; lists of the stack's containers go by the `com.docker.compose.service` label. **Adding a service is adding a manifest** ([development](development.md#adding-a-service-to-the-catalog)).
- **Settings** (`settings` table): keys `global.<key>`, `service.<id>.enabled`, `service.<id>.<key>`; unset keys use the manifest default. Values are validated by type on the way in, and quotes and line breaks are rejected so they can't break the generated files.
- **Secrets** (`internal/secrets`): sealed with AES-256-GCM before they reach the database, with a random key in `$DOCKARR_CONFIG_DIR/secret.key` (0600) and the setting key as associated data. The API only says whether a secret is set. `generate` secrets (apps' API keys) are created automatically. Password hashes dockarr renders (Tautulli's login, `pbkdf2` in a manifest) are salted with an HMAC of the password under a key derived from `secret.key`, so they're stable between renders but the salt can't be used to check guesses.
- **Rendering** (`render.go`): `compose.yaml` for `dockarr-stack`, with `restart: unless-stopped`, capped `json-file` logs (10 MB × 3), app data in `/opt/dockarr/appdata/<id>`, and `depends_on: service_healthy` where there's a healthcheck. **Any value that uses a secret goes to `secrets/<id>.env` (0600) via `env_file`**, so `compose.yaml` holds no secrets. Bind mounts use host paths (`DOCKARR_HOST_DIR`), since the daemon resolves them on the host.
- **Config files and INI patches:** manifest `files` (e.g. Traefik's routes, `recyclarr.yml`, gluetun's control-server auth) are rendered into app data on each apply; they can't use secrets, and their fingerprint goes in the `io.dockarr.config` label so a change recreates the container. `ini` sets keys in a file the app writes itself (`sabnzbd.ini`), keeping every other line, and stops the app first if it changes a deployed app's file.
- **Plan:** rendered vs on-disk file, service by service (add, update, remove, secrets-only), plus issues (e.g. a required secret unset, a routed service with gluetun off) and a unified diff. **Secret values never appear in the diff.**
- **Preflight:** before starting a service that mounts `data_dir` or `scratch_dir`, `setup.Service.Preflight` checks the folder exists and, with a NAS, that the share is mounted, or Docker would create an empty root-owned folder on the system disk and the apps would fill it. It also refuses (before writing anything) when something outside the stack listens on one of those services' TCP host ports (`setup/clashes.go`: `/proc/net/tcp*` on the host, `lsof` on a Mac, minus what `dockarr-stack` containers publish), naming the next free port, or when a container outside `dockarr-stack` already has one of their container names, naming it and a free name (`dockarr-<id>`). The Host step's checks offer **Use free ports** (`host/freeports`) and **Rename ours** (`host/rename`), which save those as the services' port or `container_name` settings; the other program or container is never touched. The Plex step reports a Plex container outside the stack (by the stack's Plex container name, or a Plex image) and marks servers at `lan_ip` as on this machine.
- **Apply** (`manager.go`): one at a time (a second gets 409), everything or chosen services plus their undeployed dependencies. Only the chosen services are merged into the on-disk file, so other edits stay pending. A failure restores the previous files.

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

- **Tasks** (`internal/tasks`): long operations run in the background with output in memory (the last 20). `GET /api/stream/tasks/{id}` replays earlier lines and ends with an `end` event; the dialog starts its output afresh when the stream reconnects. Closing the dialog doesn't stop the task, and a task is stopped after 3 hours. Each task's end (its name, how long it took, and the error if it failed) goes to dockarr's log, so it outlives a restart.
- **VPN routing** (`vpn.go`): `NetworkOf`, `RequiresOf`, `WebPortOf` and `InternalURL` answer for the current settings. A routed service gets `network_mode: service:gluetun`, its ports published by gluetun, and no `hostname`; with gluetun off it's an issue and can't be applied, so it never runs outside the tunnel by accident. Providers live in `catalog/vpn_providers.yaml` (port forwarding `native`, `manual` or `none`); gluetun's settings may offer only those.
- **Routes** (`routes.go`): with a `domain`, each enabled web service gets `<subdomain>.<domain>` plus its **Other names**, pointing at its internal URL. `public` services (Seerr) go through the tunnel when cloudflared is on; the rest through Traefik on the LAN.
- **Shared networks** (`sharing.go`): a `network_mode: service:<owner>` container is tied to one owner container and loses its network when the owner is replaced. So applying, updating, starting or restarting an owner also recreates its sharers (`Manager.Recreate`, `up --no-deps --force-recreate`), and a stack service that fails to start is recreated the same way.
- **Which containers:** dockarr lists, samples, shows logs for and acts on only its own containers (`stack.Ours`): itself, the `dockarr-stack` project, and a Plex server on this machine. Any other container is not found, so it can't be shown or stopped from dockarr. Setup's clash checks still read every container's name and ports, read-only.
- **Container actions:** start, stop and restart work on dockarr's containers (dockarr refuses to stop itself); **update** only on stack services, whose definition dockarr owns.
- **Compose CLI:** the image bundles the static `docker` CLI and compose plugin; dockarr runs `docker compose --project-name dockarr-stack --project-directory /config/stack`.

## Settings steps

The Settings page is a fixed list of steps in `internal/setup/setup.go`, one `*_step.go` each. Each step has **checks** that test the real system and **actions** that fix what they find. A step names the services it's for; if all are off it's *skipped* (and counts as complete).

- Every check run and action is a background task with streamed output. **Only one setup task runs at a time**; `GET /api/setup` reports it as `running` so the page can show it after a reload. Backups and restores take the same lock. Self-heal waits for every task except a backup, which can take long: during one it skips the app the backup stopped (`Service.held`), and the copy to the share stops after 2 hours. A backup that stopped an app starts it again, twice if needed, and fails saying so if it won't start. A full backup that fails is kept open in the event log (source `backups`) until one works.
- An action always ends by re-running its step's checks. A step can be marked done only when its latest checks have no failures. Progress is `setup.done.<step>` in the settings table; check results live in memory.
- `POST /api/setup/steps/{id}/check` needs operator; every other step action is admin-only.

| ID | Step | Actions |
|---|---|---|
| `services` | Services | — (choose services) |
| `host` | Host | — (Docker, Compose, CPU, memory, disk, ports, clock) |
| `scratch` | Scratch disk | `prepare` |
| `nas` | Media share (`nas_step.go`, `local_share.go`, `smb_mount.go`, `macos_*.go`) | `mount`, `prepare` (create folders), `startup`, `owner` |
| `vpn` | VPN | `deploy`, `killswitch`, `switch` |
| `downloads` | qBittorrent (`qbit_step.go`) | `deploy`, `syncport` |
| `usenet` | Usenet (SABnzbd) | `deploy` |
| `apps` | Apps | `deploy`, `moveshows`, `movemovies` |
| `indexers` | Indexers | `sync` |
| `plex` | Plex | `signin`, `connect` |
| `livetv` | Live TV | `deploy`, `register` |
| `domain` | Domain (`domain_*.go`, `dns_sync.go`) | `connect`, `tunnel`, `sync` |
| `requests` | Requests (Seerr) | `connect` |
| `notify` | Notifications | `test`, `seerr` |
| `backups` | Backups | `run` |

### Reaching the host

On Linux dockarr runs in a container, so host work runs in a short-lived helper container (`internal/host`, image `alpine:3.23.2`):

- **Host shell:** `docker run --privileged --pid=host --net=host … nsenter -t 1 …`, root in the host's namespaces; no more power than the Docker socket already gives. Values are validated and shell-quoted; **secrets never go on a command line** (`Machine.ShellInput` passes them on stdin).
- **User test:** `docker run --user PUID:PGID` with the folder mounted, so share and scratch tests run exactly as the stack will.
- **Exec:** in the setup steps, gluetun's control server (`:8000`, never published) and qBittorrent's API are reached with `docker exec … wget` on their own localhost. dockarr's calls into gluetun use `wget -t 1`.
- **`host.Machine`** is `host.DockerHost` on Linux and `host.Local` (plain `/bin/sh`) on macOS, where dockarr runs natively next to Docker Desktop. Steps branch on `Machine.OS()` only for ports, mounts and mounting.
- **Host commands can't outlive dockarr** (`host.go`): each runs in its own process group, killed when its context ends or dockarr stops, with output waited for at most 5 seconds, because a child stuck in a hung NFS mount ignores `SIGKILL`. Scripts on the share time out after 2 minutes, disk usage reads after 20 seconds.

### Existing data is never changed

Shares usually already hold a library, so:

- **Folders are settings** (`torrents_dir`, `tv_dir`, `movies_dir`, `usenet_dir`, `recycle_dir`, plus `<torrents>/<category>`). dockarr looks only at these.
- **Checks only read.** **Names match case-insensitively**, one path part at a time: an existing `Movies/` is used, never duplicated as `movies/`. Paths are shell-quoted.
- **Create folders** runs as PUID:PGID and makes only missing folders with a plain `mkdir`.
- **dockarr never runs `chown`, `chmod`, `mv` or `rm` on anything it didn't create.** An unwritable folder fails its check with advice, and no button.
- **Write tests** use a fresh `.dockarr-check-<12 hex>` folder and remove only the files they wrote. A later test tidies leftovers (NFS keeps open deleted files as `.nfs.*`) matching only those exact names, and `.dockarr-probe-<12 hex>` probe files; a folder holding anything else is left alone.
- `setup_test.go` checks every script that touches the share against a list of forbidden commands.

### Media share

- **Exports** are listed by asking the NAS's portmapper and mountd over ONC RPC (`nfs_exports.go`), so no NFS client is needed.
- **Mount on Linux** (NFS, or SMB with `media_protocol: smb`): install the client if missing; refuse a folder that already has an fstab entry, a mount or contents; for SMB write the login to `/etc/dockarr/smb-<mount point>.cred` (0600, from stdin); test-mount; **back up `/etc/fstab`** to `/etc/fstab.dockarr-<timestamp>` and append the entry (always `_netdev,nofail`, so a NAS that's down never holds up boot); add a systemd drop-in so Docker starts `After=` and `Wants=` the mount unit (a `nofail` mount isn't ordered before `remote-fs.target`, and `Wants=` keeps Docker starting when the NAS is down); mount.
- **On macOS** it mounts into `/Volumes` and installs a launch daemon, in one administrator prompt (NAS NFS servers usually accept only privileged ports). Over SMB the password goes in the System keychain, and the mount runs as the Mac user via `su`, not `sudo`, which logs command lines.
- **Media on this machine** (`media_storage: local`): nothing is mounted; checks find the disk, warn on the system disk, and use the same Docker drop-in for a `nofail` disk.

### VPN and qBittorrent

- gluetun's control server gets an access file allowing only the routes dockarr uses. The **kill switch test** refuses while gluetun has unapplied changes, stops the tunnel, checks `1.1.1.1` is unreachable from gluetun's namespace, and always starts the tunnel again.
- qBittorrent is deployed once so it writes its own config, then stopped and edited in place (`[BitTorrent]` paths and queue, `[WebUI]` login as a PBKDF2 hash and localhost auth bypass; CSRF protection stays on). Categories are created through its API, saving to the existing folders.
- gluetun's port-forward up and down commands keep the listen port in sync, but the down command binds qBittorrent to `lo`, which it saves. So dockarr syncs the port and `tun0` itself (`setup.Service.SyncQbit`) after deploying, after **Connect**, after applies that touch gluetun or qBittorrent, and after starting or restarting either. Off the VPN, the same sync binds it to any interface and sets its listen port to `port_6881`, the port published for incoming peers.

```mermaid
sequenceDiagram
  participant UI as Settings page
  participant S as setup.Service
  participant H as helper container (host ns)
  participant G as gluetun (exec)
  UI->>S: POST /api/setup/steps/nas/mount
  S->>H: install client · (SMB) login file from stdin · test mount · back up + edit /etc/fstab · mount
  S->>H: (as PUID:PGID) write · read · hardlink · df
  S-->>UI: task output, then checks
  UI->>S: POST /api/setup/steps/vpn/deploy
  S->>S: stack apply gluetun
  S->>G: wget :8000/v1/publicip/ip, /v1/portforward
  UI->>S: POST /api/setup/steps/vpn/killswitch
  S->>G: PUT /v1/vpn/status stopped → wget 1.1.1.1 must fail → running
```

### Plex, Live TV and domain

- **Plex** (`internal/plex`, `plex_step.go`): plex.tv PIN sign-in; the token is the secret `plex_token`. A new server in the stack gets a claim token just before first start, and *TV Shows* and *Movies* libraries if missing. Plex mounts the share read-only.
- **Live TV** (`livetv_step.go`, `wiring/livetv.go`, `plex/livetv.go`): Tunarr and Dispatcharr are added to Plex as HDHomeRun tuners at the LAN IP and host ports (Plex may run on another machine), reusing a tuner Plex already has. **dockarr never deletes a DVR**: Plex's Live TV can hang when one in use is removed. Needs Plex Pass.
- **Domain** (`internal/cloudflare`): one API token ([permissions](reference.md#domain)). LAN names get unproxied `A` records; public names a proxied `CNAME` to the tunnel. dockarr marks its records `managed by dockarr` and **only changes its own**; another record in the way is reported, and replaced only when the user names it in the action's `replace` input. Unused dockarr records are removed only if they point at the LAN IP or the tunnel. `setup.SyncDNS` (the `sync` action, and `POST /api/stack/apply` with `dns: true`) does LAN records, tunnel ingress and public records without deploying anything. Traefik gets a wildcard certificate by DNS-01 through the same token.

## App wiring

`internal/wiring` connects the apps through their own APIs, so nothing needs configuring by hand except indexers. It runs from the Usenet, Apps, Plex and Live TV steps and after every stack apply that touches a wired service. Seerr's first setup belongs to the Requests step.

- **Reaching the apps:** dockarr connects itself to `dockarr-stack_default` and calls apps by name (`http://sonarr:8989`); that changes nothing in the stack. Failing that, or natively on a Mac, it uses each app's published port. The apps reach each other by name, through `gluetun:<port>` for routed ones, and wiring follows an app moving into or out of the VPN.
- **Idempotent and non-destructive:** each step reads the current resource, changes only dockarr's fields and writes it back. Providers are matched by implementation and created from `/schema` when missing. **Nothing is ever deleted**, and only running targets are connected. A download client is added only once its web UI answers (up to 2 minutes), and a save the app refuses with "Unable to connect" (the other app restarting) is tried 4 times, 10 seconds apart.
- **Keys and logins:** Sonarr, Radarr, Prowlarr (and Tautulli) get a generated `api_key` secret through their env file, which always wins over the app's config. Bazarr's key is read from its `config.yaml`; SABnzbd's from `sabnzbd.ini`. The shared app login (`app_username`, `app_password`) is set through each app's API or config.
- **Settings that need no apply** (folders, categories, subtitles, SABnzbd's server, `rename`…) change nothing in `compose.yaml`. After each pass setup saves `wiring.fingerprint` (and `qbit.fingerprint` from the qBittorrent sync); the plan reports `unsent: true` when either differs, or when the Apps step is done but nothing was saved (an install from before these notes), and `POST /api/stack/connect` runs a pass without restarting anything. The Domain step's actions run a pass themselves when the plan is unsent, since Seerr's address depends on the domain.

| App | File | What it sets |
|---|---|---|
| Sonarr, Radarr | `servarr.go`, `plex.go` | Login, root folder, download clients, recycle bin, hardlinks on, permission changes off, renaming, Plex notification |
| Prowlarr | `servarr.go` | Login, Sonarr and Radarr as apps (full sync), FlareSolverr proxy for the `flaresolverr` tag |
| Bazarr | `bazarr*.go` | Login, Sonarr and Radarr, `general.hostname` (its random hex default can read back as infinity), subtitle languages and its own profile; languages are only ever turned on |
| SABnzbd | `sabnzbd.go` | Folders, categories, news server, its domain names in `host_whitelist` |
| qbit_manage | `maintenance.go`, `seeding.go` | `config.yml`: tags and share limits, with every delete or move command off; the plan diffs it against `.dockarr-config.yml` (`config_files.go`) |
| Cleanuparr | `maintenance.go` | Login, apps; cleaners stay off except the *Stalled (dockarr)* rule with `replace_stalled` |
| Recyclarr | `quality.go` | `recyclarr sync` of the profile its `quality`, `uhd` and `anime` settings pick |
| Seerr | `seerr*.go` | Plex, Sonarr and Radarr with the quality profile, public URL, Discord and Pushover agents; no 4K server |
| Tunarr, Dispatcharr, MediaMTX | `tunarr.go`, `dispatcharr.go`, `mediamtx.go` | Plex source and transcode profile; admin and private-range access lists; streams and publishing password |

- **Checks** read the same resources back, try the app login, run the app's own `testall`, and pass on its `/health` warnings.
- **Indexers** (`wiring/indexer*.go`, `/api/indexers`): forms are built from Prowlarr's definitions and submitted values are checked against them. **Credentials pass through to Prowlarr; dockarr doesn't store, log or return them** (editing returns secrets empty, and an empty secret keeps Prowlarr's). Prowlarr's terse errors are enriched from its log; a Cloudflare refusal is retried through FlareSolverr.
- **IPTV sources** (`wiring/iptv.go`): logins pass through to Dispatcharr and are never stored; listings return only a source's host, and every message is redacted of passwords and `user:pass@` URLs. The MediaMTX streaming password is never returned.

```mermaid
sequenceDiagram
  participant D as dockarr
  participant S as sonarr / radarr
  participant P as prowlarr
  participant B as bazarr
  D->>D: docker network connect dockarr-stack_default (or use host ports)
  D->>S: PUT config/host · POST rootfolder · POST/PUT downloadclient · PUT mediamanagement
  S->>S: test qBittorrent at gluetun:8080
  D->>P: PUT config/host · POST/PUT applications · tag + indexerProxy
  P->>S: test http://sonarr:8989 with Sonarr's key
  D->>B: POST system/settings (login, sonarr, radarr)
```

## Pages that read the apps

All of these find apps like the wiring does (`wiring.Wirer.Access` or `Endpoint`). **Keys, tokens and logins never reach the browser**; Plex and app posters go through dockarr's own endpoints (TMDB posters load from `image.tmdb.org`). They answer 404 while the app is off and 502 when it can't be reached.

- **Downloads** (`internal/downloads`): `downloads.Hub` reads qBittorrent and SABnzbd every 2 seconds and Sonarr's and Radarr's queues every 10, only while someone subscribes to `GET /api/stream/downloads`, matching on the download ID. After one failed qBittorrent sign-in it waits ten minutes (qBittorrent bans addresses). **Remove refuses (409) anything finished, seeding or unpacking unless it failed**: dockarr deletes only partial or failed downloads, and for a torrent whose files qBittorrent lost (`missingFiles`), only the torrent. Recheck asks qBittorrent to check a torrent's files again. Held imports can be imported or rejected through the apps.
- **Requests** (`internal/requests`): Seerr's requests, with titles from Seerr cached for a day; approve and decline.
- **Statistics** (`internal/tautulli`): Tautulli's API v2 with a generated key. dockarr builds the charts itself from `get_history` in the viewer's time zone, caches answers briefly, and draws SVG charts with `--series-*` colours.
- **Media details** (`internal/media`, `GET /api/media`): one item from Plex, Sonarr, Radarr, Tautulli and Seerr, found through its TVDB, TMDB or IMDb ID; the naming app's failure fails the request, others go in `errors`.

## Backups

`setup/backup*.go`. Backups live in `<config>/backups/<app>/` as `<app>-<YYYYMMDD-HHMMSS>.tar.gz`, or `dockarr-<time>.db`; only files matching that pattern are listed or pruned.

- **An app** is stopped unless others share its network, packed by a helper container (minus the manifest's `backup_exclude`), and started again only if it was running.
- **dockarr's database** uses SQLite's online backup (`store.Store.Backup`), so dockarr keeps running.
- **The share copy** runs as the stack user, optionally `age`-encrypted (`backup_encrypt`), creating missing folders case-insensitively and writing through `.part` files.
- **Pruning** keeps the newest `backup_keep` per app, locally and on the share.
- **Restore** backs the app up first, unpacks beside the current folder, and swaps them.
- **Schedule:** daily at `backup_hour` with `backup_daily`; failures are notified.

## Updates

- `internal/registry` lists an image's tags, retrying a 429 up to 3 times (its `Retry-After`, else 5 s doubling, at most a minute); `internal/version` compares tags of the same shape, so a tag only moves to a newer one like it (never `latest`). `setup/updates.go` checks 5 minutes after start and every 12 hours, and notifies each new version once (`updates.notified`), recording it in the event log as an `update`. Two images are checked at a time, each within 3 minutes (LinuxServer's images list thousands of tags a page at a time); an app whose check fails keeps its earlier result and has an open warning (source `updates/check`) until a check works.
- The running tag is `stack.TagOf`: the catalog's, or the setting `image.<id>` while that's newer, so a dockarr release that pins a later version wins.
- **Update** backs the app up, sets the tag and applies it; the old tag, setting and backup are saved as `rollback.<id>`. **Rollback** restores that backup with the app stopped, so the newer version never starts on old data. `roomFor` (`setup/system_disk.go`) first checks the system disk has room for the backup (the app's newest backup's size) and the image (the current one's size) plus 2 GB, pruning old images first if not. After a successful update `PruneImages` (`setup/images.go`) removes other tags of the catalog's images and dockarr's (keeping the running tag, the rollback `from`, a pending update's tag, dockarr's running release and the one before; `docker image rm` refuses images a container uses; nothing else is touched). `prepull` pulls pending updates one at a time after each check while the Docker disk stays over 5 GB free and under 85%, and marks them `ready`. **Update all** (`setup/update_all.go`) checks room the same way, pulls every image not yet pulled (three at a time), then runs the same update per app in order (services others share the network of, then those sharing one, then the rest), waiting up to 3 minutes for each to be running (and healthy if it has a check) before the next.
- **dockarr itself** (`setup/self_update.go`): only for a release image with `DOCKARR_DEPLOY_DIR` set, on Linux. A detached helper pulls the image, rewrites `DOCKARR_IMAGE` in `deploy/.env` and runs `docker compose up -d --no-build dockarr`, logging to `update.log`. A failed pull changes nothing. It then waits up to 3 minutes for dockarr to run 30 seconds without a restart; if it doesn't, it puts the old `DOCKARR_IMAGE` back and recreates dockarr on it. The stack isn't touched.

## Self-heal

How each repair looks to users is in [reference](reference.md#self-heal). `internal/heal` runs a round every minute (the first 30 seconds after start), skipping it while a setup task other than a backup runs, and keeps the last 50 events in memory for the Overview (`GET /api/heal`) and every event in the event log (below). **Each repair acts only after confirming its cause is gone**, because a failed test lengthens the apps' backoff and trackers lock accounts after failed logins. Self-heal never applies stack changes and never deletes anything.

| Repair | File | What it does |
|---|---|---|
| Pinned VPN server | `setup/vpn_pin.go` | Pins the connected server (private trackers dislike a changing IP); moves a server failing for 5 minutes, at most every 15 minutes, never back to one that failed in the last day. Its problem notes say since when (a time of day), so a long outage is one event and one alert, and it notes the VPN working again, which closes them. Moves live through gluetun's control server, then `stack.Manager.Record` writes the env into the applied `compose.yaml` without running compose |
| qBittorrent, SABnzbd | `setup/heal.go` | Recreates a routed one whose network isn't gluetun's current one; syncs qBittorrent's port; re-announces torrents with no working tracker |
| Apps' backoff | `wiring/heal.go` | Tests a backed-off download client or indexer only when it works, then the app clears the backoff. Stops testing a tracker whose failure looks like a login problem |
| Missing download clients | `wiring/heal.go` | Once the Apps step is done (`setup.done.apps`), adds qBittorrent or SABnzbd back to Sonarr or Radarr when it's missing there and answering, through the same upsert as wiring, at most every 10 minutes per app and client |
| SABnzbd | `wiring/sab_heal.go` | Once the Apps step is done. While its queue runs, notes the time, and sets `download_dir` to `/scratch/usenet` once `sabBusy` is 0 (checked every round, set at most hourly; reads it back, as SABnzbd keeps the old one when it can't write the new one). While paused, resumes it (`mode=resume`, hourly) only when its newest low-space warning (`diskspace` or `disk full`, under 12 hours old) is newer than the last time it was seen running, so a pause by hand stays, and `diskspace1` is at least `download_free` + 5 GB; otherwise notes a problem saying why |
| Live TV channels | `wiring/livetv_heal.go` | Turns on new tuner channels in Plex; ones the user turned off stay off |
| Requests not in Plex | `wiring/plex_scan.go` | Every 5 minutes, reads Seerr's processing requests; for one whose film or series Radarr or Sonarr has files for, maps its folder to the Plex library's path and asks Plex to scan only that folder (`/library/sections/{key}/refresh?path=`), at most every 6 hours per folder. Radarr and Sonarr only notify Plex on an import, so a file already on the share when it was added never reaches Plex |
| System disk | `setup/system_disk.go` | `df` of `HostAppData` and `docker info`'s `DockerRootDir` through the host helper (on a Mac only the data folder), every 10 minutes, every round while past 85%. Past 85% or under 3 GB free, runs `PruneImages` at most hourly, then notes a problem with `docker image` sizes and backup sizes; notes when it's a point below 85% again. `backupAll` and the update tasks call `roomFor` first |
| Scratch guard | `setup/guard.go` | Pauses unfinished downloads at `scratch_pause_pct` and resumes exactly those (`guard.paused`) below `scratch_resume_pct` |
| Share writes | `setup/share_watch.go`, `setup/share_mount_watch.go` | With a NAS, first checks `/proc/self/mounts` for the data folder (not mounted counts at once). A write failing with "Read-only file system" or "Stale file handle" counts at once too, with its own message; `stuckWhy` carries it to the Storage page. Once a write works, `remountApps` compares `df /data` in each running app with the host's mount and restarts an app that sees another filesystem, at most hourly. Every 5 minutes writes and removes a `.dockarr-probe-<12 hex>` in a helper labelled `io.dockarr.helper=probe`. The 30 seconds count from the script's first line, so a slow container start isn't blamed on the share. Creating the helper checks the folder it mounts, so a stalled NAS can hold Docker up before the script runs: a helper that doesn't start in 2 minutes counts as a failure while Docker otherwise answers, and is skipped if Docker doesn't (the image is pulled first, outside the limits). Two failures in a row, a minute apart, mark the share stuck and pause downloads (`guard.share_paused`); a probe helper still running counts as a failure without starting another. While stuck or after a failure it checks every round (a minute) and resumes on the first write that works, including what it paused before a restart (the list is saved, the stuck flag is not). Slow and failed checks are logged. Each round also prunes helper containers (`io.dockarr.helper`) stopped or never started for 10 minutes, as a create that stalled on the share leaves one in Created, which `--rm` doesn't remove |
| Held imports | `heal/imports.go` | One notification per held download |
| Imports that already happened | `downloads/stale.go` | Removes a Sonarr or Radarr queue entry only when the client finished it, the app says its folder doesn't exist, and every episode or the film has a file (`removeFromClient=false`, no blocklist, no search). `heal/imports.go` keeps what it cleared for 180 days (setting `heal.cleared`); one cleared again is a problem event, sent outside the per-app problem and fixed pairing, so it stays open until dismissed |
| Apps not answering | `wiring/answer_watch.go` | Every 5 minutes, `GET /` on each running web app (15 s limit). After 3 misses in a row from an app that answered since dockarr started, `docker restart`, at most every 6 hours per app; otherwise a problem note, closed by "Answering again". Skips an app routed through a VPN that isn't running and healthy (the VPN check handles that) |
| Apps' health | `setup/heal_apps.go` | Reports an app unhealthy or restarting for two rounds. One exited or created with a `State.Error` (Docker couldn't start it) is reported with that error and `docker start`ed at most hourly; one stopped without an error, or held by a backup, is left alone |
| Storage | `setup/storage.go` | Reads `df`, saves one `share_usage` row per day, forecasts when the share fills, alerts at `share_warn_pct` and `share_full_pct` |
| NAS | `internal/nas`, `setup/nas_monitor.go` | Reads the NAS through its provider and alerts once per pool or disk problem |

- **NAS providers** (`internal/nas`: `unifi.go`, `truenas.go`, `unraid.go`, `synology.go`) only read, never follow redirects, and time out after 10 seconds. A refused key (`ErrAuth`) isn't tried again until the settings change; other failures are told only after 5 minutes. A Synology is read every 15 minutes (`nas.Every`). TrueNAS needs `https`, since it revokes a key sent in the clear. The TrueNAS, Unraid and Synology providers are tested against documented answers, not real devices.
- **Event log** (`heal/events.go`, `api/events.go`, the `events` table): every self-heal note is stored as a `problem` (open), `fixed` (closes that app's open problems) or `repair`; a repeat within 6 hours updates the same row and counts it. At start dockarr closes what was left open, since the watchers start afresh and reopen the same row within a few minutes if it's still wrong. Every 5 minutes `wiring.AppHealth` reads Sonarr, Radarr and Prowlarr's `/health` and SABnzbd's `mode=warnings`; `store.SyncEvents` keeps each app's open rows (source `health/<app>`) equal to what it reports, so an app that didn't answer keeps its own. An audit middleware records each non-GET API call by a signed-in user (operation summary, method, path, status; never the body), except signing in and out, tests and marking events seen. A done step's failed checks are kept open under source `checks/<step>` each time its checks run (`setup/recheck.go`), and close when they pass; one notification goes out when a check starts failing, not when a failing check's wording changes; `RecheckAfterUpgrade` runs every done step's checks once per new version (`version.checked`), 2 minutes after start, and `RecheckDaily` once a day in the hour after `backup_hour` (`checks.daily`), each waiting out any running task. The HTTPS check fails, with **Set up names** as its fix, when the certificate expired or has under 14 days left, as Traefik renews 30 days ahead. Rows that are over are pruned after 90 days; `event_seen` holds each user's last seen ID for the bell, which counts problems after it.
- **Notifications** (`heal/notify.go`, `internal/notify`): a problem is sent once per app and message until that app has an `ok` event; other repairs only with `notify_repairs`. Targets are secret settings; only Discord's own webhook URLs are accepted, and errors never include URLs or keys. The step's checks send nothing.

## IRC Bots

`internal/chat` runs the bots in dockarr's process (they're optional and do nothing until one is added), each with an `internal/irc` client in its own goroutine. What users see is in [reference](reference.md#irc-bots).

- **Storage:** `chat_bots` holds each bot's settings as JSON and its secrets as JSON sealed with the bot's ID in the associated data; `chat_users` its users; `chat_audit` the last 1000 commands that changed something. The API only says which secrets are set.
- **Live settings:** saving diffs the old and new settings. Nick, channels, flood limits and messages change on the running connection; servers, login, TLS, ident and the route need a reconnect. The API returns which happened.
- **Alerts:** `setup.Service.Notify` (the single alert path) hands every message to the manager before Discord and Pushover. A message's `Topic` (`vpn`, `storage`, `backups`, `downloads`) or kind (repair, update) picks the category; anything else is about an app. Batches are per channel and 5 seconds long. New and finished requests and imports come from polling Seerr and Sonarr/Radarr once a minute while a bot runs, and the first poll only records what's there. A bot's own trouble goes to Discord and Pushover with the topic `chat`, which IRC skips.
- **The client:** CAP LS 302, SASL PLAIN or EXTERNAL, account-notify, account-tag, extended-join, WHOX, MONITOR, STS, chathistory batches (skipped) and `server-time`. Senders' accounts come from the account tag, then tracked logins, then a WHOX or WHOIS lookup; without account-notify (Undernet), a tracked login is trusted for a minute before it's looked up again; a WHOIS that says *identified* without naming an account (OFTC, Rizon, DALnet) counts as the nick. Output goes through a token bucket (a line costs 1 + bytes/240 tokens, which at the default 2 seconds a token is ircu's limit of 2 seconds a line plus 1 per 120 bytes) with three priorities: control lines skip it, replies come next, and alerts are dropped first when the queue is long. Lines are split for the 512-byte limit using the bot's own prefix once the server reports it.
- **Commands:** `registry.go` lists every command once; it drives `help`, the IRC Bots page's command list (`GET /api/chat/commands`) and the table in the reference, which `TestDocsListEveryCommand` keeps in step. Requests go to Seerr with `X-Api-User` set to the user's linked Seerr user, so Seerr applies that user's permissions, auto-approval and quotas.
- **Restarts** from IRC use the API's restart logic (`api.Server.RestartApp`), so a service others share the network of is recreated with them. dockarr itself isn't in the stack and can't be restarted from IRC.
- **Through the VPN:** gluetun's HTTP proxy listens on `:8888` inside the stack's network only, never published, when its `http_proxy` setting is on, with the user `dockarr` and a generated password in `stack/secrets/gluetun.env`. dockarr reaches it by name on the stack's network. Off it (dockarr running natively, on a Mac or in development), it runs `nc` inside the gluetun container through `docker exec -i` and speaks to the proxy over that command's input and output (`host.ExecConn`), first checking with `nc -z` that the proxy is listening, since `nc` reports nothing when it isn't. The proxy's address and password are looked up on every connection attempt, so a bot picks the proxy up once it's applied; `GET /api/chat/vpn-proxy` says whether it's usable, for the bot form. The client waits 300 ms after the CONNECT reply before sending, as gluetun v3.41 can drop the first bytes otherwise.
- **Testing:** `internal/irc` and `internal/chat` run against a scripted server over `net.Pipe`, with fuzz tests for the parser, line splitting and cleaning. `make irc-dev` starts a local [ergo](https://ergo.chat) server and `make irc-test` runs the client against it.

## Backend

- **HTTP:** standard library `net/http` mux with [huma v2](https://huma.rocks) operations; OpenAPI 3.1 at `/api/openapi`, docs at `/api/docs`. HTTPS itself with `DOCKARR_TLS_CERT` and `DOCKARR_TLS_KEY`.
- **API types for the web:** `dockarr openapi` prints the spec and `npm run gen:api` turns it into `web/src/api/schema.d.ts` for `openapi-fetch`, so the types can't drift.
- **Every global setting has a home** in some step's form in `web/src/features/setup/steps.ts`; `TestSettingsHaveAHome` fails otherwise. Other pages link to the setting's section rather than repeat it.
- **Streams:** SSE for stats, logs, downloads and tasks (one-way, auto-reconnecting). WebSockets only if interactive shells are added.
- **Stats:** every 3 seconds a one-shot sample per container; CPU as a share of all the host's cores (0–100), memory minus inactive page cache. `internal/sysstat` gives the whole machine's.

### Storage

- **Abstraction:** handlers and jobs depend only on `store.Store`. `main.go` picks the engine from `DOCKARR_DATABASE_URL`: empty means SQLite at `$DOCKARR_CONFIG_DIR/dockarr.db`; `postgres://` is reserved and currently rejected.
- **SQLite engine:** `modernc.org/sqlite` (pure Go) with WAL, foreign keys and a 5 s busy timeout; one connection serialises writes.
- **Queries** are SQL in `queries/*.sql`; [sqlc](https://sqlc.dev) generates `sqlitedb/`. **Schema** changes are new [golang-migrate](https://github.com/golang-migrate/migrate) migrations plus an updated `schema.sql` (both embedded); `TestSchemaMatchesMigrations` compares the two. The rules are in [AGENTS.md](../AGENTS.md#database).
- **Adding PostgreSQL later:** add `internal/store/postgres` with its own schema, migrations and queries, an `engine: postgresql` entry in `sqlc.yaml`, run `storetest.Run` against it, and add the case in `openStore`.

```mermaid
flowchart TD
  open["Open database"] --> v{"Version recorded in<br/>schema_migrations?"}
  v -- "no (fresh install)" --> load["Load schema.sql<br/>in one transaction"] --> force["Record latest<br/>migration version"]
  v -- yes --> dirty{"Dirty?"}
  dirty -- yes --> stop["Stop with an error<br/>(restore backup)"]
  dirty -- no --> up["Apply pending<br/>migrations in order"]
```

### Auth model

- **First admin:** `POST /api/auth/setup`, only while no users exist (enforced atomically in SQL), and only with the one-time **setup code** logged at startup and written to `setup-code` (0600) in the data folder, so whoever reaches a fresh install first can't claim it.
- **Roles:** `admin`, `operator` or `viewer`. Admins manage accounts through `/api/users`. A role change or password reset deletes that account's sessions; removal cascades to sessions and passkeys. The store refuses to demote or remove the last admin in the same SQL statement (`store.ErrLastAdmin`), and the API refuses an admin's change to their own role, password reset or removal.
- **Access:** every operation is registered with `register(s, need, op, handler)` in `internal/api/roles.go`, declaring its least role (`public`, `viewer`, `operator`, `admin`). One middleware answers 401 or 403; an operation without a level needs admin. Plain handlers use `requireRole` (app logs need operator, since they can hold keys). `TestEveryOperationDeclaresAccess` and `TestRoleMatrix` guard this. The UI hides what a role can't use, but the server is the authority.
- **Passwords:** argon2id, at most four hashes at once; unknown usernames are checked against a dummy hash. Changing one needs the current password and signs out other sessions. `dockarr passwd USERNAME` resets one from the host.
- **Sessions:** 32-byte random tokens in an `HttpOnly`, `SameSite=Strict` cookie; only their SHA-256 is stored. 30 days, purged hourly.
- **Throttling:** 5 attempts (password, passkey, setup code or current password) per client per 15 minutes, counted before each attempt; passkey starts are limited to 20 a minute. Behind the stack's Traefik, dockarr trusts `X-Real-Ip` only with Traefik's secret `X-Dockarr-Proxy` key; `X-Forwarded-For` alone is ignored.
- **CSRF and headers:** `SameSite=Strict`, JSON-only bodies and Go's `http.CrossOriginProtection`; `frame-ancestors 'none'`, `nosniff` and `Referrer-Policy: same-origin` on every response.
- **Outgoing requests** that carry app keys use `internal/safehttp`, which drops `X-Api-Key` and `X-Plex-Token` when a redirect leaves the host.

### Passkeys

WebAuthn through [go-webauthn](https://github.com/go-webauthn/webauthn). Any number per account, alongside passwords.

- **Origin:** `DOCKARR_URL`, or else `https://<dockarr_subdomain>.<domain>` while Traefik is on and both are set (`internal/api/passkey_origin.go`); without either, passkeys are off. The relying party ID is that host and only that exact origin is accepted. `/api/auth/status` returns it as `passkeyOrigin`, and the UI links there from other addresses. Browsers allow WebAuthn only over HTTPS (or `localhost`) and on a domain name, never an IP.
- **One step, no username:** discoverable credentials and user verification are required, so a passkey replaces the password rather than being a second factor. The user handle is the 8-byte account ID.
- **Challenges:** in memory, 5 minutes, single use, at most 1000 pending; a restart cancels ceremonies.
- **Storage:** the `passkeys` table keeps the credential record as opaque JSON that engines never interpret. Attestation isn't verified (`none`).
- **Tests:** `internal/api/passkeys_test.go` drives the real API with a software authenticator.

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as dockarr API
  participant P as auth.Passkeys (memory)
  participant DB as store
  B->>A: POST /api/passkeys/begin (signed in) or /api/auth/passkey/begin
  A->>P: remember challenge
  A-->>B: options (adding excludes the account's existing passkeys)
  B->>B: navigator.credentials.create() or .get()
  B->>A: POST /api/passkeys {name, credential} or /api/auth/passkey/finish
  A->>P: take challenge (single use)
  A->>A: verify origin, RP ID, user verification (and signature on sign-in)
  alt add a passkey
    A->>DB: insert passkey
  else sign in (no username)
    A->>DB: user + passkeys for the user handle, save updated record
    A-->>B: Set-Cookie: dockarr_session
  end
```

## Frontend

- **Installable** via `web/public/manifest.webmanifest`. No service worker: dockarr is only useful while it reaches the server, and a cache risks a stale UI after upgrades.
- **Routing:** TanStack Router; the root route is an auth gate (first-run setup, sign-in, or the shell). **Data:** TanStack Query, with one shared EventSource for live stats (`useStats`).
- **Settings page** (`features/setup/SettingsPage.tsx`) is a guided wizard until every step is done, then sections (`sections.ts`).
- **Keyboard** (`lib/hotkeys.ts`): one global listener with chords, sequences and plain keys; components register with `useHotkeys` while mounted, page shortcuts override shell ones, and the `?` overlay lists what's registered. `useListNav` moves between `[data-nav-item]` links with `j`/`k`.
- **Preferences** (density, sidebar, mode, theme) are per browser in `localStorage`. Busy colours (`lib/busy.ts`) need a level held for 30 seconds.

### Design system and themes

- Fonts, radii and spacing are in `web/src/styles/tokens.css`; colours come from the theme. Components never hard-code colours or fonts (tints use `color-mix()` on a token). Fonts (IBM Plex Sans, IBM Plex Sans Condensed, JetBrains Mono) are bundled through Fontsource, so the UI makes no external requests.
- Colour tokens: `--bg`, `--panel`, `--inset`, `--line`, `--text`, `--muted`, `--light`, `--accent` (primary actions only), `--on-accent`, `--focus`, status `--ok`/`--warn`/`--err`/`--idle`, and chart `--series-1`…`--series-5` (fixed order, colour-blind safe, never status) and `--grid`.
- Each `web/src/themes/<name>.json` is a theme with `name`, `description`, and `dark` and `light` maps of token names (without `--`) to values. `dockarr.json` defines every token and is the default; other themes fall back to it. `lib/theme.ts` loads them at build time and sets the colours on `<html>`. To add one, add a file and rebuild; keep text at 4.5:1 against `--panel`, and `--bg` on `--accent` at 3:1.

## Packaging

- The multi-stage `Dockerfile` builds the web app, then the Go binary with `web/dist` embedded (`CGO_ENABLED=0`), into `distroless/static` with the static `docker` CLI and compose plugin. Go cross-compiles, so one build makes linux/amd64 and linux/arm64 without emulation. Base images are pinned by digest.
- **Releases:** a `vX.Y.Z` tag runs `.github/workflows/release.yml`, which pushes `ghcr.io/empus/dockarr:vX.Y.Z` (no `latest`) with a provenance attestation ([steps](development.md#releases)).
- **Install:** `deploy/compose.yaml` runs `${DOCKARR_IMAGE:-dockarr:local}`. `install.sh` writes the release image to `deploy/.env` and runs `up -d --no-build`; with `--build`, a branch, or a failed pull it builds `dockarr:local` from source (`DOCKARR_BUILD=1` keeps upgrades building until `--ref vX.Y.Z`). On a Mac, dockarr runs natively from `make build`.
- The container runs as root because it needs the Docker socket, which is root-equivalent anyway; one reason the admin UI must stay on the LAN.
