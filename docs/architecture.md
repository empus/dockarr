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

The browser talks to dockarr over REST (`/api/*`, typed huma handlers with an OpenAPI spec) and SSE (`/api/stream/*`: stats, logs, task output). dockarr drives Docker through its socket and the bundled `docker compose` CLI.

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
cmd/dockarr/         entrypoint (server, `openapi` subcommand)
internal/
  api/               HTTP routes (huma), SSE streams, the SPA fallback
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

dockarr is a **control plane**, not part of the data path. You can update, restart or stop it, and downloads, seeding, imports, Plex and Seerr keep running. While it is down you only lose the dashboard, alerts and scheduled jobs. Six rules make this hold:

1. **Two compose projects.** dockarr runs as project `dockarr` (`deploy/compose.yaml`). The stack it generates runs as project `dockarr-stack` (`/opt/dockarr/stack/compose.yaml`). Compose only recreates containers in the project it is run against, so `up -d` on dockarr never touches the stack.
2. **The stack never depends on dockarr at runtime.** Stack services have no `depends_on` on dockarr and don't share its network namespace. dockarr joins the stack's network to call the apps, never the other way round. The Docker daemon handles restarts (`restart: unless-stopped`), not dockarr. Anything that must run continuously lives in a stack container, never in dockarr's process:
   - VPN port forwarding: gluetun's up-command
   - the self-heal job is a repair layer on top: dockarr's process runs it, and the stack never depends on it (see [Self-heal](#self-heal))
   - seeding rules: qbit_manage
   - stalled-download cleanup: Cleanuparr
   - unpacking: Unpackerr
3. **No apply on start.** At startup dockarr only reads state. If a new dockarr version would render the stack differently (new defaults, newer pinned images), it shows a pending diff. Nothing changes until you apply it.
4. **Minimal apply.** Applying runs `docker compose -p dockarr-stack up -d`. Compose compares each service's config hash and recreates only services whose definition changed. You can also apply a single service.
5. **Stable rendering.** Labels and env that dockarr writes into the stack never include dockarr's own version or build info. The only label is `io.dockarr.service`. Otherwise every dockarr release would change every service's hash and recreate the whole stack.
6. **Self-update from the UI.** A process can't replace its own container, so dockarr pulls the new image and starts a short-lived helper container that recreates only the `dockarr` service, then exits (see [Updates](#updates)). Compose passes `DOCKARR_IMAGE` into the container, so dockarr can tell a released image (`ghcr.io/empus/dockarr:vX.Y.Z`) from a source build (`dockarr:local`).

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
  You->>C: pull, up -d (install.sh)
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

- **Catalog** (`internal/catalog`): one embedded YAML manifest per service (`manifests/<id>.yaml`) plus `global.yaml` for shared settings (PUID, PGID, time zone, data and scratch paths). A manifest gives the image and a **pinned tag**, category, default on/off, dependencies (`requires`), network (`network: gluetun` puts a service in gluetun's network namespace and publishes its ports on gluetun; `vpn: gluetun` does that only while the service's `vpn` bool setting is on, see *VPN routing* (below)), ports, volumes, environment templates, config files and the settings it exposes. `host_network` runs a service on the host's network (Plex, for discovery on the LAN; its ports are then not published). On a Mac (`Paths.NoHostNetwork`), Docker's host network is Docker Desktop's VM, which the LAN can't reach, so such a service publishes its ports instead. `arm64_tag` gives another tag for arm64 machines, for images published under a separate tag rather than a multi-arch manifest (Tunarr); `Paths.Arch` (dockarr's own `GOARCH`) picks it, and it's pinned like `tag`. `hostname` and `extra_hosts` pass through to compose. `tmpfs` gives in-memory folders any user can write, for an image that writes inside its own files and so fails under another PUID (Seerr's image cache, `/app/.next/cache`). `public` marks a service reached from the internet through the Cloudflare tunnel (Seerr). Env values and config files are Go templates with `setting`, `secret`, `secretOf` (another service's secret, e.g. Sonarr's API key for Unpackerr), `global`, `enabled`, `routes` (the domain routes below), `pbkdf2` (a stable PBKDF2-SHA256 hash, for Tautulli's password; the salt is derived from the password so the output doesn't change between renders), `routed` (whether a service goes through its VPN), `webPort` (the service's web port where it runs), `provider` (a field of the chosen VPN provider, or the chosen connection type when the provider supports it), `perMinute` (a size setting in GB over a running time, as MB per minute for Sonarr's and Radarr's quality sizes; 1 to 50 GB) and `hasSuffix` functions. A setting can have `when` (shown, required and rendered only while other settings of the service have one of the listed values; otherwise `setting` and `secret` give an empty string), `option_labels` (names for an enum's options), and on a bool `confirm_off` (asked before turning it off, and shown as a warning while it's off) and `off_badge` (marks the service on the Stack page while it's off). Any value that uses a secret goes to the env file, not `compose.yaml`. `needs_global` lists shared settings the service can't be applied without (the app login password); the plan reports them as issues. Every port gets an automatic `port_<container>` setting, so host ports can be changed. Adding a service is adding a manifest.
- **Preflight:** before an apply or update starts a service that mounts `data_dir` or `scratch_dir`, `Manager.Preflight` (the setup service's) checks the folder exists and, with media on a NAS, that the share is mounted there. Otherwise Docker would create the missing folder, empty and owned by root, on the system disk, and the apps would fill it.
- **Settings** (`settings` table): a key/value store with keys `global.<key>`, `service.<id>.enabled` and `service.<id>.<key>`. Unset keys fall back to the manifest default. Values are validated by type on the way in (int, port, path, bool, enum, `list`: an ordered, comma-separated choice of its options, string, secret, and `trackerlimits`: a JSON list of per-tracker seeding limits), and quotes and line breaks are rejected so they can't break the generated files.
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
- **Config files:** a manifest can list `files` that dockarr renders and writes into the service's app data folder on every apply of that service, e.g. gluetun's control server access file, Traefik's routes (`dynamic/dockarr.yml`) and `recyclarr.yml`. They're templates like env values but can't use secrets (Recyclarr reads its API keys from env with `!env_var`). A fingerprint of the rendered content goes in the `io.dockarr.config` label, so a changed file shows up as a pending change and recreates the container.
- **INI patches:** a manifest's `ini` sets keys in a config file the app writes itself (`sabnzbd.ini`'s `[misc]` `port` and `host_whitelist`), keeping every other line. Values are templates without secrets; `add` adds items to a comma-separated value. On an apply of that service, before compose starts it, dockarr patches the file (creating it, owned by PUID:PGID, if the app hasn't written one yet). If that changes a file the deployed app already has, dockarr stops the app first, since it rewrites its config while running. A file that exists keeps its owner and mode.
- **VPN routing** (`internal/stack/vpn.go`): `stack.NetworkOf`, `RequiresOf`, `WebPortOf` and `InternalURL` give a service's network, dependencies, web port and internal URL for the current settings. A routed service gets `network_mode: service:gluetun`, depends on gluetun (with `restart`), has its ports published by gluetun and loses its `hostname` (compose doesn't allow one on a shared network). If gluetun is off, a routed service is an issue (“needs Gluetun”) and can't be applied, so it never runs without the tunnel by accident. A service's `vpn_port` is its web port inside the VPN, where it shares localhost with the other routed apps (SABnzbd uses 8085, since qBittorrent has 8080); its host port stays the same. The VPN providers are listed in `internal/catalog/vpn_providers.yaml`: gluetun's name for each, the connection types it supports, its port forwarding (`native`: gluetun asks the provider; `manual`: a port reserved in the provider's account, opened with `FIREWALL_VPN_INPUT_PORTS`; `none`), whether servers are chosen by country or region, and where to get the login. gluetun's settings must offer only providers from that file. The default (ProtonVPN over WireGuard, qBittorrent routed) renders exactly as before these were choices, so upgrading shows no pending change.
- **Routes** (`internal/stack/routes.go`): with a `domain` set, every enabled service with a web port gets `<subdomain>.<domain>` (the service's **Subdomain** setting, e.g. `sonarr`), pointing at its internal URL (`http://sonarr:8989`, `http://gluetun:8080` for qBittorrent inside the VPN, `http://host.docker.internal:32400` for Plex on the host network). A web service's **Other names** setting (`aliases`, comma-separated; a manifest's `aliases` give its default, e.g. `request` for Seerr) adds more names for the same app. dockarr adds itself (`dockarr_subdomain`, reached at `host.docker.internal:<port>`, left out when dockarr serves its own TLS) and an existing Plex server (`plex_host`). A `public` service goes through the tunnel when cloudflared is on; every other route goes through Traefik on the LAN. `GET /api/routes` lists the apps' `https://` addresses (LAN ones only with Traefik on) for the open-app links.
- **Container actions:** start, stop and restart go straight to the Docker API and work on any container, except that dockarr refuses to stop itself. **Shared networks:** a service with `network_mode: service:<owner>` (qBittorrent, and SABnzbd when routed, in gluetun) is tied to one container of its owner; when the owner is replaced or restarted, it is left with no network, and Docker can't start it once the old owner is gone. So applying or updating an owner includes its sharers in the `up`, which makes compose recreate them, and starting or restarting a stack service with sharers runs `up --no-deps --force-recreate` for it and them (`stack.Manager.Recreate`). If starting a stack service fails, dockarr recreates it the same way, which repairs a sharer whose owner was replaced. The setup steps start gluetun and qBittorrent the same way. **Update** (`compose pull` then `up` for one service) is only offered for stack services, because only they have a compose definition dockarr owns.
- **Compose CLI:** the image bundles the static `docker` CLI and the compose plugin. dockarr runs `docker compose --project-name dockarr-stack --project-directory /config/stack`. Bind mounts use host paths (`DOCKARR_HOST_DIR`), because the Docker daemon resolves them on the host, not inside dockarr's container.

## Settings steps

The Settings page is a fixed list of steps (`internal/setup`, in order in `setup.go`): **services**, **host**, **scratch disk**, **media share**, **VPN**, **qBittorrent**, **Usenet**, **apps**, **indexers**, **Plex**, **Live TV**, **domain**, **requests**, **notifications** and **backups**. Each step names the services it's for; a step whose services are all off is *skipped*: `GET /api/setup` reports it, the page mutes it and next/previous pass over it, and it counts as complete. Each step has *checks* that test the real system and *actions* that fix what the checks find. Every check run and action is a background task, with its output streamed to the browser. Slow checks print a `›` line as each part starts, and the task dialog shows the elapsed time. Only one setup task runs at a time. `GET /api/setup` reports it as `running` (step, action, start time, task ID), and the setup page shows it in a banner with a link to its output, even after you move to another step or reload. While waiting on the VPN, dockarr also prints gluetun's own log lines, leaving out the control server's request lines. An action always ends by re-running its step's checks. A step can only be marked done when its latest checks have no failures. Progress is saved in the settings table (`setup.done.<step>`); check results live in memory.

**Reaching the host.** On Linux dockarr runs in a container, so anything that must happen on the host runs in a short-lived helper container (`internal/host`, image `alpine:3.23.2`):

- **Host shell:** `docker run --privileged --pid=host --net=host … nsenter -t 1 -m -u -i -n -- sh -c '<script>'`. It runs as root in the host's namespaces, so it sees and changes the host's files, mounts and listening ports. Values are shell-quoted and validated before they reach a script. Secrets never do: `Machine.ShellInput` gives them to the script on standard input (`docker run -i`), so they're in no command line. This is no more power than the Docker socket already gives dockarr.
- **User test:** `docker run --user PUID:PGID --volume <host path>:<path> …`. The share and scratch tests run exactly as the stack's containers will, so ownership and permission problems show up here first.
- **Machine:** `host.Machine` is where the stack's folders, mounts and ports live. On Linux it's `host.DockerHost`, the host shell above. On macOS dockarr runs natively next to Docker Desktop, and it's `host.Local`, a plain `/bin/sh`. Steps branch on `Machine.OS()` only where the platforms really differ: listening ports (`/proc/net/tcp` or `lsof`), the share's mount (`/proc/self/mounts` or `mount`), and mounting it (`/etc/fstab`, or `mount -o resvport` or `mount_smbfs` into `/Volumes` behind an administrator prompt). User tests and execs run in containers on both, except the share tests on a Mac, which run directly as the Mac user: Docker Desktop's file sharing keeps deleted files open, so NFS would keep them as `.nfs.*` files.
- **Exec:** `docker exec gluetun wget …` for gluetun's control server (`:8000`), which listens only inside gluetun's network namespace and is never published. qBittorrent's API is called with `docker exec qbittorrent wget …` on its own localhost, which qBittorrent trusts; that works inside the VPN or not, and even while it has lost gluetun's network.

| Step | Checks | Actions |
|---|---|---|
| Services | — (the services you choose: a switch and a short description per service, grouped by category; saved as `service.<id>.enabled`) | — |
| Host | Platform, Docker ≥ 24, Compose ≥ 2, CPU, memory, free space where Docker keeps images, stack host ports not used by other programs (`/proc/net/tcp`, or `lsof` on a Mac), clock skew against Cloudflare's trace endpoint | — |
| Scratch disk | Folder exists, on its own disk, size, 256 MB write test as PUID:PGID inside `incomplete/`, guard thresholds sane, and how many downloads the guard has paused | **Prepare**: create `incomplete/` if it doesn't exist, recording that dockarr made it (`setup.scratch.created`); if it did, hand it to PUID:PGID after they change |
| Media share | Where the media lives (`media_storage`: a NAS or this machine). On a NAS: mounted (NFS/SMB); on this machine: the folder exists, and which disk holds it. Then: mounted again at startup (`/etc/fstab`, or a launch daemon on macOS), which of the configured folders exist (matched case-insensitively), whether it takes writes at all (an empty file within 30 seconds), existing folders writable by PUID:PGID, 8 MB write speed, read, **hardlink**, download and library folders on one filesystem, file ownership, free space | **Mount** (over NFS or SMB, by `media_protocol`; also fills in the NAS monitoring address if empty), **Create folders** (missing ones only), **Mount at startup** (macOS, for a share mounted another way), **Use the NAS's owner** (a NAS that stores new files as its own user: sets PUID/PGID to it, hands the scratch disk's `incomplete/` to it if dockarr made it, and re-runs the scratch disk's checks) |
| VPN | gluetun running and healthy with its current settings applied, tunnel up (with the provider and connection), exit IP and country, leak test (exit IP ≠ your IP), forwarded port (native port forwarding), or the reserved one (manual), or skipped (none), pinned server (not for a custom server), kill switch (when tested) | **Connect** (apply gluetun; it refuses a connection type the provider doesn't support), **Test kill switch**, **Switch server**. `GET /api/setup/vpn` reads gluetun's state (container, tunnel, exit IP, forwarded port) from its control server only, plus the provider and its kind of port forwarding, with no outside lookups; the step polls it every 5 seconds and re-runs its checks when it changes and no task is running |
| qBittorrent | Running inside gluetun's network (a warning when it's set not to use the VPN), API reachable from localhost, Web UI login = the app login (checked against the PBKDF2 hash in its config), folders and queue, categories saving to their folders, listen port = forwarded port on `tun0` (only `tun0` without a forwarded port; not `tun0` off the VPN) | **Deploy and configure** (it needs the VPN connected only when qBittorrent is routed), **Sync port** |
| Usenet | SABnzbd running, its API key (read from `sabnzbd.ini`) accepted, folders, categories, the news server and its connection, its names on the domain allowed in its `host_whitelist`; inside gluetun's network when routed through the VPN | **Deploy and connect** |
| Apps | App login set; how dockarr reaches the apps; per app: running, API key accepted, the app login works on its login form, root folder accessible, download client and Prowlarr apps pass the app's own connection test, recycle bin and file handling, the app's health warnings | **Deploy and connect** ([wiring](#app-wiring)); **Move shows/movies to the profile**, offered only as fixes |
| Indexers | Prowlarr's indexers, any it has seen failing (from `/indexerstatus`, not a fresh test: testing signs in to every tracker), and whether Sonarr and Radarr have received them | **Sync now** (Prowlarr's `ApplicationIndexerSync` command), offered only as a fix |
| Plex | Signed in to plex.tv, the chosen server answers with the token, its TV and Movies libraries, Tautulli connected | **Sign in** (a plex.tv PIN, polled until you approve it), **Set up Plex** with the chosen server (one of yours, or a new one in the stack) |
| Live TV | Shown while Tunarr, Dispatcharr or MediaMTX is on. Each app running and wired (below); for Tunarr and Dispatcharr, that Plex has the tuner at this server's LAN address, it's alive, and every channel is mapped; MediaMTX's streams and which are live | **Deploy and connect** (finds the LAN IP, deploys the Live TV apps, wires them, registers them in Plex), **Register in Plex** |
| Domain | Domain and Cloudflare token set, the zone found, the LAN routes' DNS records, dockarr's records that no name uses (a warning), HTTPS on the LAN IP (a TLS dial to `:443`), a name whose record is right resolving on the LAN (DNS rebinding); with the tunnel on, the tunnel (and whether the token may manage tunnels) and the public routes' records; with it off, that cloudflared isn't still deployed | **Connect** (LAN records, then Traefik) and **Tunnel** (the tunnel named by cloudflared's `tunnel_name` setting, found or created, then public records, then cloudflared; with the tunnel turned off, removes cloudflared and re-points the names at the LAN), each with `replace` for its own records the user chose to replace, and **Sync** (both, deploying nothing) |
| Requests | Seerr set up: Plex as its admin, libraries on, Sonarr and Radarr added | **Set up Seerr** |
| Notifications | The Discord webhook (`GET`, its name) and Pushover's keys (`users/validate.json`, its devices), sending nothing; a warning if neither is set up; with Seerr on, whether Seerr sends to the same places | **Send a test**, **Send Seerr's requests here** (offered only as a fix) |
| Backups | The daily schedule (a warning when it's off), the latest backup (a warning when there's none, or the daily one hasn't run for 2 days), the copy on the share | **Back up now** ([backups](#backups)) |

**Plex** (`internal/plex`, `plex_step.go`). Sign-in uses plex.tv's PIN flow with a client ID dockarr keeps in `plex.client_id`; the token is saved as the secret `plex_token`. dockarr lists your own servers from `clients.plex.tv/api/v2/resources` and picks each one's local, non-relay address. For a new server in the stack it fetches a claim token just before Plex's first start (claim tokens expire in minutes), waits for the server to answer, sets `customConnections` to its LAN address and creates *TV Shows* and *Movies* libraries on the share's folders if they're missing. Plex mounts the share read-only. Sonarr and Radarr then get a Plex notification ([wiring](#app-wiring)).

**Live TV** (`livetv_step.go`, `internal/wiring/livetv.go`, `internal/plex/livetv.go`). Tunarr and Dispatcharr each emulate an HDHomeRun tuner with an XMLTV guide. dockarr adds each to Plex the way Plex's own *Set up* does: `POST /media/grabbers/devices?uri=http://<lan_ip>:<port><path>` for the device, then `POST /livetv/dvrs` with the device and an XMLTV lineup (`lineup://tv.plex.providers.epg.xmltv/<guide URL>`), then `reloadGuide`, then `PUT /media/grabbers/devices/{key}/channelmap` turning on every channel whose number matches the guide. Plex must reach the tuners, so they're addressed at the LAN IP and host ports, never at container names: it may run on another machine. A tuner that Plex already has (same address) is reused, so registering again only reloads and maps. dockarr never deletes a DVR: Plex's Live TV can hang until it restarts when one is removed while in use. Plex needs Plex Pass for this; its refusal is reported as such.

**Domain** (`internal/cloudflare`, `domain_step.go`). One Cloudflare API token ([permissions](reference.md#domain)) does everything:

- **Records.** Each LAN route gets an `A` record for the LAN IP, not proxied; the public route gets a proxied `CNAME` to `<tunnel id>.cfargotunnel.com`. dockarr marks its records with the comment `managed by dockarr`. A missing record is created and one of dockarr's own that's wrong is updated; a record dockarr didn't create is left alone and reported. Only `A`, `AAAA` and `CNAME` records count as in the way (any record, for a `CNAME`). `GET /api/setup/domain` lists each name's state (`ok`, `missing`, `stale`, `taken`, `waiting` for the tunnel, `unused`) and whether the tunnel's ingress differs from the public routes (`tunnelOutdated`); the web UI turns this into the pending DNS changes. `unused` records are dockarr's (by comment, `comment.exact` in one list call) for names no route uses, pointing at the LAN IP or the tunnel; records with dockarr's comment that point anywhere else are never listed or removed. The user can replace `taken` records explicitly: the connect action's `replace` input names them (each must be one of the routes' names), dockarr patches the first record in the way, deletes the others, and prints the old values. The LAN names and the tunnel are separate actions, so a token without the tunnel permission (every user token) still gets the LAN names, and public access stays optional.
- **Sync.** The domain step's `sync` action (`setup.SyncDNS`, also run by `POST /api/stack/apply` with `dns: true`) does both kinds of names without deploying anything: LAN records, then, once the tunnel exists, its ingress (only when it differs) and the public records, then removes `unused` records. `connect` and `tunnel` remove them too. It takes `replace` for any route's name. The Stack page, Review & apply and the app pages call it, so names follow subdomain changes without returning to Settings. A setup step's deploy runs it too, when it applied an app with a name and a domain is set up; a failure there is reported in the step's output without failing the deploy.
- **Tunnel.** A remotely managed tunnel named by cloudflared's `tunnel_name` setting (`dockarr` by default), found or created, with an ingress rule per public name (e.g. `seerr.<domain>` and `request.<domain>` → `http://seerr:5055`) and a 404 for everything else. Its token is saved as cloudflared's `tunnel_token`. After starting cloudflared the action waits up to 30 seconds for Cloudflare to report the tunnel healthy. `GET /api/tunnel` reads its status (a zone and a tunnel lookup, cheap enough to poll every 5 seconds); the step and the Overview poll it, and the step re-runs its checks when it changes.
- **HTTPS.** Traefik (`traefik.yaml`, configured entirely by env) gets one wildcard certificate for `*.<domain>` from Let's Encrypt with a DNS-01 challenge through the same token, so nothing has to be reachable from the internet. Routes come from the templated `dynamic/dockarr.yml`; HTTP redirects to HTTPS.
- Routers that block private answers to public names (DNS rebinding protection) stop the names resolving on the LAN; the check spots this and says to allow the domain.

**Existing data is never changed.** Shares usually already hold a library, so:

- **Folders are settings.** The shared settings `torrents_dir`, `tv_dir`, `movies_dir`, `usenet_dir` and `recycle_dir` (type `relpath`: a clean path inside the share) default to `torrents`, `tv`, `movies` and `usenet`. The download categories `tv_category` and `movies_category` (default `tv` and `movies`) add `<torrents>/<category>` folders. dockarr looks only at these; other folders on the share are ignored.
- **Checks only read.** They report which of those folders exist (`usenet` only when SABnzbd is on) and whether the stack user can write to them.
- **Names are matched case-insensitively,** one path part at a time. An existing `Movies/` is used as it is, never duplicated as `movies/`. qBittorrent's save path follows the existing torrents folder's name. Paths are shell-quoted and may contain spaces.
- **Create folders** runs as PUID:PGID and makes only the missing folders, with a plain `mkdir`.
- **dockarr never runs `chown`, `chmod`, `mv` or `rm` on existing files or folders.** If an existing folder isn't writable, the check fails and explains how to fix it (match PUID/PGID to the owner, or change permissions on the NAS). It offers no button for that.
- **Write tests** create a new folder with a random name (`.dockarr-check-<12 hex>`) with a plain `mkdir`, so they can't collide with anything. They remove only the files they wrote (and macOS's `._` files beside them), then the empty folder.
- **Leftovers are tidied.** A file deleted while something still has it open stays on NFS as `.nfs.*` (Docker Desktop's file sharing holds files this way), so its test folder can't be removed. Each test first removes what earlier ones left in the share's root and the downloads folder: folders named exactly `.dockarr-check-<12 hex>`, only the files a test writes in them (`a`, `b`, their `._` files and `.nfs.*`), the `._` file beside a folder that's gone, and empty probe files named `.dockarr-probe-<12 hex>`. A folder holding anything else is left alone.

`setup_test.go` checks every script that touches the share against a list of forbidden commands.

**Finding exports.** dockarr asks the NAS's portmapper and mountd directly over ONC RPC (`nfs_exports.go`), as `showmount -e` does, so it works on any platform without an NFS client. Each export comes with the clients the NAS allows.

**Mounting the NAS.** The mount action mounts over NFS, or over SMB (CIFS) when `media_protocol` is `smb` (`setup/smb_mount.go`). It:

1. Installs the NFS client, or `cifs-utils` for SMB, if it's missing (`apt-get` or `dnf`).
2. Refuses if the folder already has an fstab entry or a mount, or isn't empty.
3. For SMB, writes the saved login (`smb_username`, and `smb_password`, a sealed secret) to `/etc/dockarr/smb-<mount point>.cred`: the folder 0700 and the file 0600, both root's, written from standard input. It refuses a file another fstab entry already names, and removes it again if the test mount fails.
4. Test-mounts the share and unmounts it.
5. Backs up `/etc/fstab` to `/etc/fstab.dockarr-<timestamp>`, then appends the entry. NFS options default to `_netdev,nofail,noatime`, and `_netdev` and `nofail` are always added to custom ones, so a NAS that's down never holds up boot. SMB's are fixed: `credentials=<file>,uid=PUID,gid=PGID,file_mode=0664,dir_mode=0775,vers=3,_netdev,nofail,noatime`. CIFS can't store Linux owners, so the share shows every file as PUID:PGID; the ownership check explains that when PUID/PGID change later, and the hardlink check suggests NFS when the NAS's SMB server doesn't support hardlinks. The mount point can't contain spaces.
6. Adds a systemd drop-in (`docker.service.d/dockarr-media-share.conf`) with `After=` and `Wants=` on the share's mount unit (`systemd-escape --path --suffix=mount`). A `nofail` mount isn't ordered before `remote-fs.target`, so waiting for that target alone would let containers start against an empty folder. `Wants=` rather than `Requires=` keeps Docker, and dockarr, starting when the NAS is down. The **Mounted again after a reboot** check looks for the drop-in, and the **startup** action adds it for a share mounted earlier.
7. Mounts the share.

On macOS it instead mounts the share at `/Volumes/<share name>` with `mount -t nfs -o resvport,nfc`, and installs a launch daemon (`/Library/LaunchDaemons/io.dockarr.media-share.plist`) that runs the same command at startup, retrying every 5 seconds for up to 5 minutes. Both happen in one `osascript … with administrator privileges` call, so macOS asks for an administrator password once. The mount refuses a non-empty folder. Root is needed because NAS NFS servers usually accept only privileged source ports (Linux's default `secure` export option). Finder's *Connect to Server* can't use those ports, so it fails with error -5014. If the share is already mounted, dockarr just uses its folder. Either way it saves the folder as `data_dir`.

Over SMB on macOS, root isn't needed to mount, but macOS lets only the user who mounted an SMB share use it, so the mount runs as the Mac user who runs dockarr. The same administrator call stores the password, percent-encoded, as a generic password (service `io.dockarr.media-share`, account `<user>@<nas>/<share>`) in the System keychain, which only root can read; dockarr hands it over in a temporary file only its user can read, not a command line. The command, run then and by the launch daemon at startup, creates the folder in `/Volumes` for that user if it's missing, reads the password with `security find-generic-password`, and runs `su -m <user> -c 'mount_smbfs -N //<user>:$PW@<nas>/<share> <folder>'` with the password in the environment. It uses `su`, not `sudo`, which logs the command line. The launch daemon holds no password.

**Media on this machine.** With `media_storage` set to `local` (`setup/local_share.go`), nothing is mounted and the mount action refuses. The first check finds the disk holding `data_dir` (`findmnt --target` on Linux, `df` on a Mac), warns when it's the system disk, and fails with **Create folders** offered when the folder is missing; that action makes only the folder itself (its parent must exist) and gives it to PUID:PGID. The reboot check looks at that disk's mount point: in `/etc/fstab` without `nofail`, boot waits for it; with `nofail`, the same Docker drop-in as a NAS share is needed (the **startup** fix finds the mount point itself). NAS monitoring stays off until an address is entered, and messages talk about the disk rather than the NAS. The Plex step warns when your own Plex runs on another machine, which needs the folder shared to it.

**VPN checks.** gluetun's control server gets an access file (`auth/config.toml`, written by the manifest's `files`). The file allows only the four routes dockarr uses: public IP, forwarded port, and VPN status (read and set). The kill switch test does three things:

1. Stops the tunnel through the control server. It refuses to run while gluetun has unapplied changes. If stopping fails, it still starts the tunnel again before reporting.
2. Tries to reach `1.1.1.1` from gluetun's namespace right away; the attempt must fail.
3. Starts the tunnel again and waits for an exit IP.

**Configuring qBittorrent.** dockarr deploys qBittorrent once so it writes its own config (and runs its own migrations). Then it stops qBittorrent, sets keys in `qBittorrent.conf` in place, and starts it again:

- **`[BitTorrent]`:** save path `/data/<torrents folder>`, incomplete path `/scratch/incomplete`, automatic torrent management on (so a category picks the folder), queueing, max active downloads.
- **`[WebUI]`:** localhost auth bypass (for gluetun's port-forward command and dockarr), the username and a PBKDF2-SHA512 password hash, and host header validation off (so a changed host port still works). CSRF protection stays on.

Once it's running again, dockarr creates the TV and movie categories through the API (or edits them if they exist), each saving to its existing folder on the share in whatever case it has. Other categories are left alone. Sonarr and Radarr add torrents with these categories.

The Web UI login is the shared **app login** (`app_username`, `app_password`), the same one dockarr sets in the other apps.

After that, gluetun's `VPN_PORT_FORWARDING_UP_COMMAND` keeps the listen port in sync whenever the forwarded port changes. The up and down commands try three times over about two seconds and always exit 0. They run wget quietly, because gluetun logs anything a command prints at error level, even a success line. gluetun waits for them (stopping the tunnel blocks on the down command), and it restarts port forwarding when they fail. So while qBittorrent isn't running they give up quickly. The down command binds qBittorrent to `lo` with port 0, which qBittorrent saves, so after gluetun restarts or is replaced qBittorrent stays cut off unless the up command reaches it. dockarr therefore syncs the port and the interface (`tun0`) itself (`setup.Service.SyncQbit`, which waits up to 2 minutes for the forwarded port and qBittorrent's API) after deploying qBittorrent, after **Connect**, after any stack apply that includes gluetun or qBittorrent, and after starting or restarting either from the dashboard (as a task). The qBittorrent check fails if it is bound to any interface but `tun0`, with **Sync port** as the fix. With a provider that forwards no port, it's only bound to `tun0`; with manual forwarding, it listens on the reserved port. Off the VPN, syncing binds it to any interface again (it would otherwise keep `tun0`, which it no longer has), and the up and down commands are left out of gluetun's environment. dockarr's own calls into gluetun use `wget -t 1`, because gluetun's GNU wget otherwise retries 20 times.

```mermaid
sequenceDiagram
  participant UI as Settings page
  participant S as setup.Service
  participant H as helper container (host ns)
  participant G as gluetun (exec)
  UI->>S: POST /api/setup/steps/nas/mount {protocol, server, export or share}
  S->>H: install NFS or SMB client · (SMB) login file from stdin · test mount · back up + edit /etc/fstab · mount
  S->>H: (as PUID:PGID) write · read · hardlink · df
  S-->>UI: task output, then checks
  UI->>S: POST /api/setup/steps/vpn/deploy
  S->>S: stack apply gluetun
  S->>G: wget :8000/v1/publicip/ip, /v1/portforward
  UI->>S: POST /api/setup/steps/vpn/killswitch
  S->>G: PUT /v1/vpn/status stopped → wget 1.1.1.1 must fail → running
```

## App wiring

`internal/wiring` connects the apps to each other through their own APIs, so nothing needs configuring by hand except indexers. It runs from the **Usenet**, **Apps**, **Plex** and **Live TV** steps and after every stack apply that touches a wired service. A pass wires, in order, SABnzbd, the Servarr apps and Bazarr, then qbit_manage, Cleanuparr and Recyclarr, then Seerr. Seerr's first setup (the Plex sign-in that makes the account its admin, turning on its libraries, finishing its wizard) is the **requests** step's; a pass leaves Seerr alone until then, and afterwards only updates its Plex server, Sonarr, Radarr and public URL.

**Reaching the apps.** In a container, dockarr connects itself to the stack's network (`docker network connect dockarr-stack_default <its container>`, ignoring "already exists") and calls the apps by name, e.g. `http://sonarr:8989`. That changes nothing in the stack: dockarr joins the stack's network, the stack doesn't depend on dockarr. If it can't join (the network doesn't exist yet), or dockarr runs natively on a Mac, it falls back to each app's published host port (the `port_<web port>` setting), on `host.docker.internal` (mapped to the host gateway in `deploy/compose.yaml`) or `localhost`. The apps always reach each other by name on the stack network, e.g. Sonarr reaches qBittorrent at `gluetun:8080` while it shares gluetun's network namespace, and at `qbittorrent:8080` when it's off the VPN (SABnzbd at `sabnzbd:8080`, or `gluetun:8085` inside the VPN). Wiring follows these: the download clients in Sonarr and Radarr, qbit_manage's config and Cleanuparr's qBittorrent client are updated when an app moves into or out of the VPN.

**Keys and logins.**

- Sonarr, Radarr and Prowlarr each have a generated `api_key` secret, passed in their env file as `<APP>__AUTH__APIKEY`. Their env also fixes forms login and `Enabled` authentication. The env always wins over the app's own config, so dockarr and the apps can't drift apart. Unpackerr gets Sonarr's and Radarr's keys through `secretOf`.
- Bazarr's key can't be set from outside, so dockarr reads it from Bazarr's `config/config.yaml` in its app data.
- The shared app login (`app_username`, `app_password`) is set through each app's own API: `PUT /config/host` on the Servarr apps (they hash it), Bazarr's settings form (it hashes it as MD5), and qBittorrent's config file.

**Settings that need no apply.** Many wired settings (folders, categories, the recycle bin, SABnzbd's server, Bazarr's subtitle languages and OpenSubtitles login, `rename`) change nothing in `compose.yaml`, so the plan can't show them. After each successful pass, setup saves `wiring.Fingerprint` (a SHA-256 of the shared settings the pass uses and of each wired app's on/off state and settings) as `wiring.fingerprint` in the settings table, and the qBittorrent sync saves `qbit.fingerprint` (its download limit, now set through `app/setPreferences` with the listen port). `GET /api/stack/plan` reports `unsent: true` when either differs from the current settings (never before the first pass), and `POST /api/stack/connect` starts a task that runs a pass and the qBittorrent sync, restarting nothing.

**What each pass does.** Every step is idempotent: it reads the current resource, changes only dockarr's fields, and writes it back, keeping everything else. Providers (download clients, Prowlarr applications, indexer proxies) are matched by implementation, created from the app's `/schema` when missing, and saved with `forceSave=true`. The app still tests the connection when it saves, so dockarr connects only targets that are running. Nothing is ever deleted.

| App | API | Sets |
|---|---|---|
| Sonarr, Radarr | `/api/v3` | `config/host` (login), `rootfolder` (`/data/<tv or movies folder>`, the existing folder in any case), `downloadclient` (qBittorrent at its internal URL, e.g. `gluetun:8080`, app login, `tvCategory`/`movieCategory`), `config/mediamanagement` (recycle bin `/data/<recycle_dir>` with `recycle_days`, hardlinks on, `setPermissionsLinux` and `deleteEmptyFolders` off), `config/naming` (`renameEpisodes` / `renameMovies` from the app's `rename` setting, on by default), then a `CheckHealth` command |
| Prowlarr | `/api/v1` | `config/host`, `applications` Sonarr and Radarr (full sync, `http://prowlarr:9696` → `http://sonarr:8989`), tag `flaresolverr`, `indexerProxy` FlareSolverr at `http://flaresolverr:8191/` with that tag |
| Bazarr | `/api/system/settings` (form), `/api/system/languages`, `/api/system/languages/profiles` | form login, `use_sonarr`/`use_radarr`, their host, port and key, and `general.hostname` = `bazarr` (its default is the container's random hex ID, and one like `367e56892588` reads back from its YAML config as infinity, which breaks every later save). Then subtitles in the `subtitle_languages` setting (a `list` of Bazarr's `code2` codes, default `en`): Bazarr replaces its whole enabled-language list and deletes any profile missing from a save, so dockarr reads both and sends them back with its changes. Missing languages are turned on, never off. dockarr's profile is one named after its items' languages in Bazarr's names, joined with ` + ` (*English*, *English + Spanish*): a profile with the target name is used unchanged; otherwise, if the series default is one of dockarr's, it's renamed and given the new items in place (keeping the flags of items it had, and a cutoff that still applies), so series on it follow; otherwise a new profile is added. A default that's off, missing or on another of dockarr's profiles moves to it; any other stays. It adds the providers `embeddedsubtitles`, `gestdown`, `tvsubtitles`, `yifysubtitles` (and `opensubtitlescom` with a login) to the enabled ones |
| SABnzbd | `/api?mode=set_config` with the key from `sabnzbd.ini` | `misc` (incomplete folder `/scratch/usenet`, complete folder `/data/<usenet_dir>`), categories `tv` and `movies`, the news server (SSL), and its names on the domain (its subdomain and other names) added to `host_whitelist`, keeping what's there. SABnzbd refuses any `Host` not on that list unless it has a web login, so without them Traefik's requests fail with "Hostname verification failed". `sabnzbd` (and `gluetun` inside the VPN) come from the `sabnzbd.ini` patch. Sonarr and Radarr get it as a second download client |
| Sonarr, Radarr → Plex | `/api/v3/notification` | A *Plex Media Server* connection (refresh the library on import, rename and delete), with a path mapping when Plex sees the share under another path (worked out from its library folders) |
| qbit_manage | its `config.yml` | Written by dockarr with the share's real folders: tagging (tracker errors, no hardlinks) and, with a seeding preset (`wiring/seeding.go`), the `private` tag and two `share_limits` groups for Sonarr's and Radarr's categories (private first, then the rest) with `share_limit_action: Stop` and `cleanup: false`; private torrents get `min_seeding_time: 14d`. Each tracker override (the `tracker_limits` setting, a JSON list validated by `catalog.ParseTrackerLimits`) adds a `tracker` entry that tags its torrents with its first keyword and a group, ahead of the preset's, that includes that tag; overrides are sorted by tracker, so the file is stable. Every command that deletes or moves files is off, and so is its recycle bin. Rewritten (and the container restarted) only when the settings behind it change, keeping a copy as `.dockarr-config.yml`. `Wirer.ConfigChanges` renders it without writing and diffs it against that copy; `GET /api/stack/plan` returns those diffs as `files` while settings are unsent, and the Stack page shows them under *Connect apps* |
| Cleanuparr | `/api` | Its login (the app login) on first start, then Sonarr, Radarr and qBittorrent. Its cleaners keep their defaults (off), except with `replace_stalled` on: the queue cleaner is turned on (`PUT configuration/queue_cleaner`, the rest as read) and a stall rule named *Stalled (dockarr)* is added (`POST queue-rules/stall`: 12 strikes, reset on progress, both privacy types, private torrents kept in the client). Turning it off turns only that rule off |
| Recyclarr | `docker exec recyclarr recyclarr sync` | Its rendered `recyclarr.yml` holds the profile its `quality` setting picks: dockarr's own *Compact 1080p* (TRaSH's unwanted custom formats by trash ID, x265 (HD) +100, sizes from the `movie_size_gb` and `episode_size_gb` settings through the `perMinute` template function) or the TRaSH Guides profiles by trash ID. The `uhd` and `anime` bool settings add TRaSH's guide profiles by trash ID next to it (*WEB-2160p* and *UHD Bluray + WEB*; *[Anime] Remux-1080p* in both), with the guide's custom formats and default format groups. Sizes stay one `quality_definition` per app (`series`, `movie`): the 2160p ones always come from the guide, and Compact overrides only 1080p and 720p. Every wiring pass syncs it (a sync with no changes takes a second or two), and Recyclarr's nightly schedule keeps it current. The apps step's checks count the shows and movies on other profiles, and its `moveshows` and `movemovies` actions move them with Sonarr's and Radarr's editor endpoints. Titles on the 4K or anime profile count as on the profile, and stay put, while that setting is on |
| Seerr | `/api/v1` with its `api_key` | Sign-in with the Plex token (the Plex account becomes its admin), the Plex server and its libraries, Sonarr and Radarr with the quality profile (or, until it exists, the profile Seerr already has) and library folder, its public URL, then finishes its setup (requests step). Wiring passes, once it's initialised: the Plex server when it changed, Sonarr and Radarr, its public URL. Sonarr's anime fields (`activeAnimeProfileId`, `activeAnimeProfileName`, `activeAnimeDirectory`) get the anime profile while Recyclarr's `anime` setting is on and Sonarr has it, else the quality profile, and always the TV folder. There's no 4K server (`is4k`): Seerr marks a title available in 4K whenever that server has any file for it, so the same Sonarr or Radarr can't be one |
| Tunarr | `/api` | Plex as a media source (`media-sources`, with path replacements when Plex sees the share elsewhere); while none of its libraries is on, the ones whose Plex folder is the share's TV or Movies folder (`PUT media-sources/{id}/libraries/{library}`, which starts their scan); `plex-settings.streamPath` = `direct` (files read from the share, mounted read-only), and the transcode profile *720p for CPUs (dockarr)*, made from its default and set as the default for new channels |
| Dispatcharr | `/api`, a JWT from `accounts/token` | Its admin from the app login on first start (`accounts/initialize-superuser`, allowed from the local network only), the network access lists (UI, streams, Xtream Codes API, M3U and guide output) narrowed to private ranges while they let in any address, and per MediaMTX stream a custom stream (`http://mediamtx:8888/<path>/index.m3u8`, its FFmpeg profile) and a channel from 900. Dispatcharr throttles sign-ins, so the token is kept in memory and reused while `accounts/users/me` accepts it |
| MediaMTX | none: its rendered `mediamtx.yml` | Publishing (RTMP, RTSP over TCP) only as `stream` with the streaming password, passed as `MTX_AUTHINTERNALUSERS_0_PASS` in its env file; reading and HLS open to anyone; its API, metrics, WebRTC, SRT and MoQ off. A stream is live when its HLS playlist answers |

**Checks** read the same resources back and also try the app login on each Servarr app's `/login` form, run the app's own `testall` on its providers, pass on its `/health` warnings (except *Allowed Hosts*: the apps stay reachable by IP on the LAN), and read Bazarr's provider status (`/api/providers`). A check's detail puts what works on its first line and each problem on a line of its own.

**Indexers** (`internal/wiring/indexers.go`, `/api/indexers`). dockarr reads Prowlarr's indexer definitions (`/api/v1/indexer/schema`, about 6 MB, cached for an hour) and offers its private and public torrent trackers (`privacy` `private` or `public`; semi-private ones are left out) and its Usenet indexers, each marked with its protocol (`torrent` or `usenet`) and public trackers with `public`, which the dialog lists apart and warns about while qBittorrent's `vpn` setting is off. Prowlarr lists each API site it knows (NZBgeek, DrunkenSlug… for Newznab; Anthelion… for Torznab) as its own entry, all with the definition name `Newznab` or `Torznab`, so dockarr gives each the ID `<implementation>:<name>`, and describes it by its address when Prowlarr's description is only the protocol's. The generic entry of each (the one without an address) becomes the custom indexer (`custom:usenet`, `custom:torrent`), for any other site by its name, address and API key. RSS feeds are left out. Every form starts with the indexer's name in Prowlarr (the site's own by default, required for a custom one), which is also what Sonarr and Radarr show, and ends with its priority (a whole number from 1 to 25; new Usenet indexers default to 1, private trackers to 10 and public trackers to 25; Prowlarr allows up to 50 and syncs it to the apps); labels say URL and API, not Url and Api. Editing (`GET`/`PUT /api/indexers/{id}`) builds the same form from the saved indexer with its current values; secrets come back empty and marked as saved, an empty secret keeps Prowlarr's value, and Prowlarr tests the indexer before saving. Removing (`DELETE /api/indexers/{id}`) deletes it from Prowlarr. Both then sync to the apps. A tracker's form is built from its definition: the fields that aren't advanced or hidden, typed as text, secret (Prowlarr's password, API key and cookie fields), checkbox, number, select or multi-select, plus its notes as plain text (HTML stripped). Trackers that sign in with a captcha are marked as unsupported. Submitted values are checked against the definition (only its fields; a select's value must be one of its options) and set on a copy of it, which is posted to Prowlarr with its first sync profile. Prowlarr tests the tracker before saving (up to two minutes); a 400 comes back to the user as Prowlarr's message, trimmed to the site's own words. Prowlarr's message often has only the HTTP status ("Forbidden"), while its log has the site's reply, so dockarr reads the newest `HTTP Error` warning from Prowlarr's log (`/api/v1/log`) written since the attempt, waiting up to 3 seconds because Prowlarr writes it just after answering, and adds the reply's text (a JSON error's message, or an HTML page's text, cut to 200 characters). If the message mentions Cloudflare and FlareSolverr is on, dockarr tags the tracker `flaresolverr` and tries once more, public trackers included. The list of indexers gives each one's site host (`host`, from its `baseUrl`), which the seeding step suggests for tracker overrides. After a tracker is added, dockarr runs `ApplicationIndexerSync` and waits for the command to finish (polling `/command/{id}`, up to a minute), then runs `CheckHealth` in Sonarr and Radarr so their indexer warnings clear at once. Indexer health warnings from Sonarr and Radarr are left out of the apps step's checks; the indexers step covers them. Credentials pass through to Prowlarr; dockarr doesn't store, log or return them.

**IPTV sources** (`internal/wiring/iptv.go`, `/api/livetv/sources`). M3U playlists, Xtream Codes logins and XMLTV guides are added to Dispatcharr (`m3u/accounts`, `epg/sources`) as indexers are to Prowlarr: the login passes through and is never stored. Listing returns only a source's host, never its address (playlists often carry the login in it). Dispatcharr's own error messages quote the URLs they fetched, logins included, so every message and error is redacted: the source's password, its URL-escaped form, `password=`-style query values and `user:pass@` in URLs. `/api/livetv/streams` gives OBS's and cameras' addresses (the LAN IP and host ports, or the HTTPS name for the player when MediaMTX has a route) and which streams are live; it never returns the streaming password.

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

## Downloads

The Downloads page joins two kinds of source (`internal/downloads`). The download clients give the live numbers: qBittorrent's `torrents/info` and SABnzbd's `queue` and `history` (the last 20 jobs, for ones being verified or unpacked). Sonarr's and Radarr's `queue` (with the series and episode, or the film) says what each download is: title, quality, indexer, tracked state and status messages. They're matched on the download ID the apps record: the torrent's hash (upper case in the apps) or SABnzbd's `nzo_id`. A season pack is one queue entry per episode with the same ID, so entries are grouped. An imported torrent has left the queue but may still seed; it's named from the apps' grabs instead (`history?eventType=1`, the latest 1,000 of each, read every 5 minutes). SABnzbd's finished jobs are kept only while an app still has to import them. If a client can't be read, the apps' entries for it are shown instead, with their own numbers (`live: false`).

- **Reaching the apps.** `wiring.Wirer.Access` gives an app's base URL (as for the wiring), its API key (SABnzbd's read from `sabnzbd.ini`), the app login for qBittorrent, and whether it goes through the VPN. qBittorrent is read over its Web API with a session cookie from `auth/login` (version 5 answers 204), not by exec into its container as the Settings checks do, which would be too heavy every two seconds. qBittorrent bans an address after repeated failed sign-ins, so after one failure the hub doesn't sign in again for ten minutes unless the URL or login changes. Pause and resume use `torrents/stop` and `torrents/start`, falling back to `pause` and `resume` for qBittorrent 4.
- **Live hub.** `downloads.Hub` reads the clients every 2 seconds and the apps' queues every 10, only while something subscribes: the page and the Overview's line, through `GET /api/stream/downloads` (SSE, a `downloads` event per snapshot). The last subscriber leaving stops it. An action reads everything again at once.
- **Remove** reads the download from its client first and refuses it (409) if it has finished, is seeding or is being unpacked, unless it failed: dockarr deletes only partial or failed downloads (a failed SABnzbd job is deleted from its history). **Retry** in the page is Remove with blocklist for a failed download an app sent. If Sonarr or Radarr tracks it, it goes through `DELETE /api/v3/queue/bulk?removeFromClient=true&blocklist=…&skipRedownload=false`, so the app knows and, with blocklist, searches for another; otherwise the client deletes it with its files.
- **Needs import:** a download in an app's queue with `trackedDownloadState` `importBlocked` (for example a release matched only by ID) can be imported or rejected. **Import** reads `GET /api/v3/manualimport?downloadId=…`, keeps the files with no rejections that the app placed in the series (with episodes) or film the queue entry is for, and sends a `ManualImport` command (`importMode: auto`) with them; the others are returned as skipped, with why. **Reject** is `DELETE /api/v3/queue/bulk?removeFromClient=false&blocklist=true&skipRedownload=false`: the app searches again and the finished files stay in the client. Both refuse (409) a download the app isn't holding. Self-heal (`heal/imports.go`) reads the queues every round and sends one notification per held download.
- **Wanted** pages through `wanted/missing` and `wanted/cutoff` (monitored only; Sonarr's by air date, newest first, Radarr's by title). **Search** sends `EpisodeSearch` or `MoviesSearch` with IDs, or `MissingEpisodeSearch`, `CutoffUnmetEpisodeSearch`, `MissingMoviesSearch` or `CutoffUnmetMoviesSearch` for all. **Recent** reads both apps' `history` for `downloadFolderImported` and `downloadFailed` events.

| Endpoint | Does |
|---|---|
| `GET /api/stream/downloads` | Live snapshots (SSE) |
| `GET /api/downloads` | One snapshot: the clients, every download, and Sonarr's or Radarr's read errors |
| `GET /api/downloads/wanted?app=&kind=missing\|cutoff&page=&size=` | A page of what an app still wants |
| `GET /api/downloads/recent` | The latest 50 imports and failures |
| `POST /api/downloads/search` `{app, kind, ids}` | Searches for those IDs, or with none, for everything of that kind |
| `POST /api/downloads/pause`, `…/resume` `{client, id}` | Pauses or resumes in the client |
| `POST /api/downloads/remove` `{client, id, blocklist}` | Removes a download still in progress |
| `POST /api/downloads/import` `{client, id}` | Imports a held download into what the app matched; returns `{imported, skipped}` |
| `POST /api/downloads/reject` `{client, id}` | Blocklists a held release and searches again; files stay in the client |

IDs are validated (a 40 or 64 hex digit hash, or `SABnzbd_nzo_…`). They answer 404 for an app that's off or a download that's gone, and 502 when an app can't be reached or refuses. Keys and the login never reach the browser.

## Requests

`internal/requests` reads Seerr's `GET /api/v1/request?take=20&skip=&filter=&sort=added` and `request/count`. The list carries only TMDB IDs, so each title's name, year and poster path come from Seerr's `movie/{id}` or `tv/{id}` (six at a time), kept in memory for a day; one that can't be read shows as `TMDB <id>`. The browser loads posters from `image.tmdb.org`. Approve and decline are `POST request/{id}/approve|decline`; a 404 or 400 from Seerr becomes 409 (not waiting any more).

| Endpoint | Does |
|---|---|
| `GET /api/requests?filter=pending\|all\|processing\|available\|failed&page=` | A page of 20 requests, with the number waiting |
| `POST /api/requests/{id}/approve`, `…/decline` | Decides a pending request |

They answer 404 while Seerr is off and 502 when it can't be reached. Seerr's API key never reaches the browser.

**Seerr's notifications** (`wiring/seerr_notify.go`). Seerr's own Discord and Pushover agents send new requests, with Seerr's links. Each wiring pass of Seerr sets `settings/notifications/discord` (`webhookUrl`, bot name *Seerr*, no mentions) and `…/pushover` (`accessToken`, `userToken`) from the global `discord_webhook`, `pushover_user` and `pushover_token`, enabled, with the types *pending*, *auto-approved*, *available* and *failed* (bits 2, 16, 128 and 256); an agent that's already on keeps its own types. An agent already enabled with the same target is left alone, and one with no target in dockarr is never touched. The Notifications step checks it, and its fix runs the same code.

## Plex statistics

The Statistics page reads Tautulli's API v2 (`internal/tautulli`). Tautulli reads any `TAUTULLI_<SETTING>` from its environment before its `config.ini`, so its manifest sets `TAUTULLI_API_ENABLED=1` and `TAUTULLI_API_KEY` from a generated `api_key` secret, as for the Servarr apps. dockarr finds Tautulli like the wiring does (`wiring.Wirer.Endpoint`: by name on the stack network, else its published port) and sends the key in the `X-Api-Key` header. It never reaches the browser.

- **Charts from history.** Tautulli's own graph commands take only "the last N days" in its time zone, so dockarr reads the range's history (`get_history`, up to 100,000 rows, a day wider either side) and builds every chart itself in the viewer's time zone (`tz`, an IANA name; Go's embedded tzdata): plays and watch time per period by media type and by stream decision, a weekday × hour grid, platforms and users. Periods are days up to 92 days, weeks (from Monday) up to two years, else months, with empty periods filled in.
- **Top lists** come from `get_home_stats` with `after`/`before` dates, the libraries from `get_libraries_table`, users from `get_users_table`, live streams from `get_activity`, and the history table from `get_history`, paged by Tautulli. A range that ends today asks Tautulli for a day more, so a time zone ahead of the viewer's doesn't drop today's plays.
- **Caching.** Answers are reused for 2 minutes (history and top lists), 5 minutes (users, libraries) or 5 seconds (activity), so charts and viewers share requests. Whether Tautulli is turned on is checked before the cache, so turning it off takes effect at once.
- **Posters.** `GET /api/stats/image?img=/library/…&w=&h=` passes a Plex image path to Tautulli's `pms_image_proxy`, which holds the Plex token. Only `/library/` paths and sizes up to 1600 px are accepted; the browser caches the result for a day.

| Endpoint | Returns |
|---|---|
| `GET /api/stats/summary?days=&start=&end=&tz=&user=` | Totals, charts, platforms, users and top lists for a range, of everyone or one user |
| `GET /api/stats/media?…&section=` | Libraries and the range's top 25 titles, in one library or all |
| `GET /api/stats/history?…&user=&type=&search=&offset=&length=` | A page of plays, newest first |
| `GET /api/stats/users` | Every Plex user with all-time totals |
| `GET /api/stats/activity` | What's streaming now |

They answer 404 while Tautulli is off, 409 before it has its key, and 502 when Tautulli can't be reached or refuses. The web UI draws its own SVG charts (no chart library) with series colours from `--series-1`…`--series-5`, chosen for colour-blind separation on every theme's surfaces in light and dark mode; each colour stays with what it shows (movies are always `--series-1`).

## Media details

`internal/media` gathers what each app knows about one item for the details panel. `GET /api/media` names the item by its Plex rating key (`plex=`, from Tautulli's sessions, history and top lists), by its series' or film's ID in Sonarr or Radarr (`app=&id=`, with `episode=` for an episode in Sonarr, from the Downloads page, whose items carry `itemId` and `episodeId`), or by its TMDB ID (`tmdb=&type=movie|tv`, from the Requests page). The app that names it is read first; it fails the request (404 when the item or app is gone, 502 when the app can't be read). The others are then found through the item's TVDB, TMDB or IMDb ID, and their problems are listed in `errors` instead.

- **Plex** (the server from Settings → Plex, via `wiring.Wirer.Plex`, with its token): `GET /library/metadata/{key}?includeGuids=1` for the item and, for an episode or season, its show. From Sonarr or Radarr, Plex is searched by title (`/hubs/search`), up to five candidates of the right type and year are read, and one sharing an ID is taken; for an episode, its show's `children` and the season's `children` find it. The link is Plex's web app on the LAN, `http://<plex_host>:<port>/web/index.html#!/server/<machineIdentifier>/details?key=/library/metadata/<key>`, with the machine ID from `/identity`.
- **Sonarr** (`/api/v3`): `series?tvdbId=` (or every series, matched on TMDB or IMDb), `episode?seriesId=`, `episode/{id}`, `episodefile/{id}`, `qualityprofile/{id}`, and `history/series?eventType=1` for the latest grab of the episode. Links are `/series/<titleSlug>`.
- **Radarr** (`/api/v3`): `movie?tmdbId=` (or every film, matched on IMDb), `qualityprofile/{id}` and `history/movie?eventType=1`. Links are `/movie/<titleSlug>`.
- **Tautulli:** `get_history` by `rating_key` (or `parent_`/`grandparent_rating_key` for a season, album, show or artist), up to 1,000 plays, tallied by user.
- **Seerr:** `GET /api/v1/movie/{tmdb}` or `tv/{tmdb}`; its `mediaInfo.requests` give the latest request, and the link `/movie/<tmdb>` or `/tv/<tmdb>`. For an item named by its TMDB ID, Seerr is read first and also gives the title, summary, year, running time, genres, network or studio, cast, TMDB score, TMDB poster (`image.tmdb.org`, as the Requests page shows) and the IMDb and TVDB IDs; the item is always linked in Seerr.
- **Plex's JSON** has both `guid` (a string) and `Guid` (a list), and `rating` and `Rating`. Go matches names regardless of case, so `plex.Metadata` declares each of them.

Sonarr, Radarr and Seerr links are paths: the browser adds the app's address (its LAN route with Traefik, else its published port), as the app tiles do. Answers are kept in memory for two minutes; the Plex server's ID until restart. `GET /api/media/poster` serves the poster without exposing a token or key: `plex=/library/…` through Plex's `/photo/:/transcode` (300 × 450), or `app=&id=` from Sonarr's or Radarr's `mediacover/{id}/poster-500.jpg`. The browser caches it for a day.

| Endpoint | Returns |
|---|---|
| `GET /api/media?plex=`, `?app=sonarr\|radarr&id=&episode=` or `?tmdb=&type=movie\|tv` | Everything known about the item, with links to open it in each app |
| `GET /api/media/poster?plex=` or `?app=&id=` | Its poster |

## Backups

`setup/backup.go` and `setup/backup_share.go`. Backups live in `<config>/backups/<app>/` (`stack.Paths.Backups`, and `HostBackups` for bind mounts), named `<app>-<YYYYMMDD-HHMMSS>.tar.gz`, or `dockarr-<time>.db` for dockarr's database. Only files matching that pattern are listed or pruned.

- **An app** that's on and has an app data folder: stopped (`docker stop`) unless other services share its network (`stack.Manager.HasSharers`), packed by a helper container (`tar -czf` with the manifest's `backup_exclude` paths, to a `.part` file then renamed), and started again only if it was running.
- **dockarr's database:** `store.Store.Backup`, SQLite's online backup API (`modernc.org/sqlite`'s `NewBackup`), so dockarr keeps running.
- **Pruning** keeps the newest `backup_keep` per app.
- **The share copy** runs as the stack user (`host.As` with the share and the backups folder mounted; directly on a Mac). On Linux it first gives the backups folder, each app's folder and the new files the stack's group (PGID; folders 0750, files 0640), so that user can read them: no wider than the app data they come from. With `backup_encrypt`, dockarr first writes an age-encrypted copy of each new backup (`filippo.io/age`, scrypt passphrase recipient, `<file>.age`, 0600) next to it, copies those instead, and removes them afterwards; pruning on the share counts both kinds. It creates the missing parts of `backup_share_dir` one by one (matching existing names case-insensitively), copies each new file through a `.part` file, and prunes the same way.
- **Restore** checks the file name against the app and the folder, backs the app up first, stops it, and in a helper container unpacks the backup to `.<app>.restoring`, moves the excluded paths over from the current folder, swaps the folders and removes the old one.
- **Scheduling:** `Service.RunBackups` checks every minute; at `backup_hour` with `backup_daily` on, it runs once a day (`backup.last` holds the date). Backups and restores take the setup task lock, so they don't overlap setup tasks, and self-heal waits. A scheduled failure is sent as a notification.

| API | |
|---|---|
| `GET /api/backups` | The backups on this server, newest first |
| `POST /api/backups/run` `{apps?}` | Back up now (a task) |
| `POST /api/backups/restore` `{app, file}` | Restore (a task) |

## Updates

`internal/version` compares tags of the same shape: the text with each number (and a letter prefix like `ls` or `v`) in place, a commit hash ignored. `internal/registry` lists an image's tags with the registry API (`/v2/<repo>/tags/list?n=1000`, following `Link` pages), getting an anonymous pull token from the `WWW-Authenticate` challenge; `lscr.io` is read from GHCR, and Docker Hub names get `library/` when they have no owner.

`setup/updates.go`: `CheckUpdates` reads each enabled app's tags (four at a time, a minute each), keeps the newest newer than the tag it runs, and notifies versions not yet sent (`updates.notified`). It runs 5 minutes after start and every 12 hours (`RunUpdateChecks`), and on `POST /api/updates/check`.

- **The tag an app runs:** `stack.TagOf` is the catalog's (`TagFor` the architecture), or the setting `image.<id>` while that's newer, so a dockarr upgrade that pins a later version wins. `stack.Manager.SetTag` sets it.
- **Update** (`POST /api/updates/{id}/update` `{tag}`, only the tag the last check found): back up the app (when it has data), set the tag, apply the app (`PrepareApply`, which applies any other pending change of it too). The tag before, the setting before and the backup are saved as `rollback.<id>`.
- **Rollback** (`POST /api/updates/{id}/rollback`): back up the current data, restore the saved backup with the app stopped (so the newer version never starts on the old data), set the tag setting back and apply.
- **dockarr itself** (`setup/self_update.go`): a release build (`vX.Y.Z`) checks `ghcr.io/empus/dockarr`'s tags for a newer release with the apps. `POST /api/updates/self` `{tag}` works only when `DOCKARR_IMAGE` is a release image and `DOCKARR_DEPLOY_DIR` (the host's `deploy/` folder) is set, on Linux: it starts a detached helper (`docker run -d`, nsenter into the host) that pulls the image, rewrites `DOCKARR_IMAGE` in `deploy/.env` in place, and runs `docker compose up -d --no-build dockarr`, logging to `update.log` in the data folder. A failed pull changes nothing. The helper is detached, so it outlives dockarr's container being recreated. The stack is a separate project and isn't touched; rendering stays stable across versions, so it isn't recreated either. `GET /api/updates` returns the end of `update.log` from the past week as `selfLog`.

## Self-heal

What each repair does and when, as users see it, is in [management](reference.md#self-heal). `internal/heal` runs a round every minute (the first 30 seconds after start), skipping it while a setup task runs. A round calls `setup.Service.WatchApps` (the apps' health), `setup.Service.WatchStorage` (how full the share is), `setup.Service.WatchNAS` (the NAS's health), `setup.Service.Guard` (the scratch disk), `setup.Service.Heal` (VPN and qBittorrent) and then `wiring.Wirer.Heal` (the apps' backoff), and keeps the last 50 events in memory (`GET /api/heal`), merging repeats within 6 hours. Each repair acts only after confirming its cause is gone, because a failed test lengthens the apps' backoff, and trackers lock accounts after failed logins.

**Pinned VPN server** (`setup/vpn_pin.go`). gluetun picks a random server whenever it (re)connects, so the exit IP changes, and private trackers refuse a torrent whose IP changes mid-download. gluetun's `SERVER_HOSTNAMES` is rendered from the gluetun setting `server_hostname`; while it is set, `SERVER_COUNTRIES` is left out and the countries only guide dockarr's choice. dockarr reads gluetun's server list from its app data (`servers.json`, the chosen provider's servers for the connection type, only those with port forwarding when the provider forwards ports natively) and finds the connected server from gluetun's last `[wireguard] Connecting to <ip>` (or OpenVPN `link remote: [AF_INET]<ip>`) log line. Providers that group servers by region (PIA, Windscribe) are matched on region instead of country. A custom server has no list, so nothing is pinned and **Switch server** refuses. "Failing" means no tunnel, or no forwarded port only when the provider forwards ports natively.

When it pins or moves the server is in [management](reference.md#self-heal). Moves prefer the same city, then the same country (or the countries setting, which is never left), and a round also puts the pin back when gluetun's live setting differs from it (gluetun restarted with an older environment).

Moving uses the control server's `PUT /v1/vpn/settings` (`{"provider":{"server_selection":{"hostnames":[…],"countries":[],"regions":[]}}}`), allowed in gluetun's `auth/config.toml` along with `GET /v1/vpn/settings`. gluetun reconnects without being recreated, so qBittorrent keeps its network, and its port command passes on the new forwarded port. dockarr then saves the setting and calls `stack.Manager.Record`, which writes those env vars into the applied `compose.yaml` without running compose, so the next recreate keeps the server and the plan doesn't show it as pending. Other pending changes of the service stay pending. **Switch server** on the VPN step does the same on request.

**qBittorrent and SABnzbd** (`setup/heal.go`). While routed through the VPN, each is recreated when its network container isn't gluetun's current one (and it's running, or failed to start), or when it has no `eth0` (gluetun restarted under it). qBittorrent is then synced (port and `tun0`) when either differs. Off the VPN, they're left alone. Torrents in an active state with no working tracker are re-announced: all of them when the VPN's port or exit IP changed since the last round (or the port had to be synced), otherwise each at most every 30 minutes.

**Apps' backoff** (`wiring/heal.go`). Sonarr and Radarr have no status endpoints, so their `/health` is read: `DownloadClientStatusCheck`, `IndexerStatusCheck` and `IndexerLongTermStatusCheck` name the providers on backoff. A named qBittorrent client is tested (`POST /downloadclient/test`) when qBittorrent's API answers, at most every 10 minutes. A named indexer that points at Prowlarr (`baseUrl` `http://prowlarr:9696/<id>/`) is tested when Prowlarr doesn't list that indexer as failing, at most hourly. Prowlarr's own `/indexerstatus` entries with `disabledTill` are tested at most every 6 hours; a failure whose message looks like a login problem (pass key, password, forbidden, locked, captcha, cookie…) stops further tests of that tracker until Prowlarr reports it working again. A successful test calls `RecordSuccess` in the app, which clears the backoff. After testing, dockarr asks the app to re-run its health checks.

**Live TV channels** (`wiring/livetv_heal.go`). Plex adds a tuner's new channels turned off. For each of dockarr's tuners Plex has (it never adds one), a round reads the DVR's channel map and the tuner's channels; a channel with no mapping at all is new (one the user turned off has a mapping, `enabled=0`, and stays off). Only then does it read the guide, match the new channels by number and send the whole map back (Plex's own app does the same) with them turned on, then reload the guide. New channels the guide lacks are remembered per tuner, so the guide, which can be large for an IPTV provider, is read again for them only after an hour or when the tuner's new channels change. A Tunarr with no channels is skipped (its placeholder channel has no guide).

**Scratch guard** (`setup/guard.go`). How full the scratch disk is comes from `df -Pk /scratch` inside qBittorrent's container (or SABnzbd's), so it's what the clients see and needs no host helper. At or above `scratch_pause_pct`, the downloads hub's `Unfinished` (downloading, stalled or queued, from both clients) are paused with `SetPaused` (qBittorrent's `torrents/stop`, or `pause` on version 4, for all hashes at once; SABnzbd's `queue` `pause` per job), and their IDs are added to the setting `guard.paused` (`{client: [ids]}`). Queued ones are paused too, or qBittorrent would start them in place of the paused ones. Below `scratch_resume_pct`, exactly those are resumed and the setting removed. A disabled client is skipped. The downloads hub is built in `main.go` and shared by the API and the self-heal job.

**Share writes** (`setup/share_watch.go`). A NAS can keep answering reads while its writes hang. The share is usually mounted `hard`, so every app writing to it then hangs too, unkillably, until the NAS answers; Docker can neither stop nor start those containers. Every 5 minutes the self-heal job creates and removes an empty file, `.dockarr-probe-<12 hex>`, in the downloads folder (or the share's root). If that takes over 30 seconds, the share is marked stuck (`Storage.stuck`, shown on the Overview, the top bar and the Storage page), you're told, and the unfinished downloads are paused, recorded in the setting `guard.share_paused`, so fewer moves and imports get stuck. When a probe succeeds again, you're told and exactly those are resumed, except any the scratch guard still holds (and the other way round). The Media share step runs the same probe before its write tests, and skips them when it fails. A hung probe stays blocked until the NAS answers; it holds nothing else up.

**Host commands can't outlive dockarr** (`host/host.go`). Scripts and docker CLI calls run in their own process group. When their context ends, the whole group is killed; when dockarr shuts down, `host.Stop` kills every group still running. Output is waited for at most 5 seconds after that (`WaitDelay`), because a child stuck in a hung NFS mount ignores even `SIGKILL` and would otherwise hold its pipes, and dockarr, until the NAS answers. Scripts on the share are limited to 2 minutes, and reading a disk's usage to 20 seconds, so a hung NAS can't stall a self-heal round.

**Apps' health** (`setup/heal_apps.go`). `docker ps --all` gives each container's state and status. An app that's on and `restarting`, or `running` with `(unhealthy)` in its status, for two rounds in a row is reported once; it's reported again when it's running and no longer unhealthy (`health: starting` waits). The stack's restart policy is `unless-stopped`, so a crashed app restarts and one that stays `exited` was stopped on purpose and isn't reported. It only reads.

**Storage** (`setup/storage.go`). Each round reads `df -Pk /data` inside the first running app that mounts the share (`shareApps`; on a Mac, `df` of the folder itself) and `df -Pk /scratch` inside qBittorrent or SABnzbd, and keeps the readings in memory for `GET /api/storage`. Once an hour the share's usage is saved with `store.Store.SaveShareUsage`, one row per UTC day (the day's latest reading), in the `share_usage` table. The forecast fits a least-squares line through the last 30 days and divides the free space by its slope; it's left out under a week of history, while usage doesn't grow, or beyond ten years. Alerts go through the self-heal events as the app "Media share": once when usage reaches `share_warn_pct`, again at `share_full_pct`, and as over once it's a point below the warning level, so it doesn't flap.

**NAS** (`internal/nas`, `setup/nas_monitor.go`). With `nas_type` set and its address and credentials saved (`nas.Config.Ready`), each round (at most once a minute, a Synology every 15: `nas.Every`) reads the NAS through its provider and keeps the last good `nas.Reading` (system, pools, disks, the NAS's own alerts) for `GET /api/storage`. Every field a NAS may not report is optional. Providers only read (UniFi with `GET`s; the others' APIs read through `POST`s or a WebSocket), never follow redirects, and time out after 10 seconds; `nas_skip_tls_verify` turns off certificate checks, since NAS boxes use their own certificates. A 401 or 403 (or a wrong Synology password) is `ErrAuth`, and the credentials aren't tried again until the settings change. A redirect, an HTML page or a 502–504 is `ErrUnavailable` (starting or updating), and like any other failure is only told after 5 minutes. `nas.Problems` turns a reading into one message per pool and disk, which stays the same while the problem does, so the self-heal events send it once (as the app "NAS pool 1", "NAS disk 2"…) and "OK again" when it's gone. Pools use the share's warning levels.

- **UniFi UNAS** (`unifi.go`): UniFi Drive's local API, the one its web UI uses, with an API key in `X-API-Key`. `GET /proxy/drive/api/v2/storage` (pools: status, RAID groups and their progress, scrubbing; disks: state, temperature, hours, bad and uncorrectable sectors, health score, risk reasons), `/systems/device-info` (model, versions, CPU, memory, start time) and `/systems/network-io`. An API key can't read the shares, notifications or logs; those need a signed-in user. `fullyOperational` is healthy; `syncing`, `expanding` and scrubbing are routine; `replacing`, `repairing` and `degraded` mean reduced redundancy; any other status is treated as failed. The Seagate read error rate is a packed raw value and is ignored.
- **TrueNAS 25.04+** (`truenas.go`): JSON-RPC 2.0 over a WebSocket at `wss://<nas>/api/current` ([`github.com/coder/websocket`](https://github.com/coder/websocket)). Each reading opens one connection, signs in with `auth.login_ex` (`API_KEY_PLAIN` with the key's user; `auth.login_with_api_key` without one), calls `system.info`, `pool.query`, `disk.query`, `alert.list` and `disk.temperatures`, and closes it: one sign-in a minute, inside TrueNAS's limit of 20. Events between answers are skipped. Only `https` addresses are allowed, since TrueNAS revokes a key sent in the clear. A pool `ONLINE` and healthy is healthy; `ONLINE` but unhealthy, or `DEGRADED`, is degraded; anything else failed; a running scrub or resilver is its status with progress. A disk's state and read, write and checksum error counts come from its vdev in the pool's topology. TrueNAS 25.10 dropped its SMART API, so SMART problems arrive as its alerts, passed on as `nas_forward_alerts` says (`critical` by default; dismissed ones are left out). This provider is tested against documented answers, not a real TrueNAS.
- **Unraid 7.2+** (`unraid.go`): GraphQL at `POST /graphql` with `x-api-key` (a Viewer key). The array query (state, capacity, parities, data disks and caches with status, temperature and error counts) must work; the system (`info`), the parity check (`array.parityCheckStatus`) and unread notifications are separate queries, so a field an older release lacks only leaves that part out. Unraid's `Long` values may arrive as strings, and sizes are in KiB. The array is one pool: not `STARTED` is failed, a disabled or missing disk (emulated from parity) degraded, a running parity check busy with its progress. Empty slots (`DISK_NP`) are left out, and a spun-down disk reports no temperature. Notifications map `ALERT` to critical and `WARNING` to warning. Tested against answers in the schema's shapes, not a real Unraid; field names follow `unraid/api`'s published schema.
- **Synology DSM 7** (`synology.go`): the Web API at `POST /webapi/entry.cgi`, which has no API keys. Each reading signs in (`SYNO.API.Auth` login, `format=sid`), calls `SYNO.Storage.CGI.Storage` `load_info` (volumes, storage pools, disks), `SYNO.DSM.Info` `getinfo` and `SYNO.Core.System.Utilization` `get` (both optional), and signs out. The user must be an administrator: anyone else gets error 105 for storage. Only error 400 (wrong password) is `ErrAuth`; a blocked IP (407), a disabled user, a denied DSM app or a two-step code request are plain errors, retried, since they don't count toward Auto Block. Each volume is a pool, with its storage pool's RAID type: `normal` is healthy, scrubbing, expanding, migrating and optimizing busy (with the storage pool's progress), `degraded`, `repairing` and `attention` degraded, anything else failed. A disk is healthy when its status is `normal` (or it isn't in use yet) and its SMART status `normal`; DSM's bad-sector and remaining-life flags are its risks. DSM's notifications aren't read. Synology documents only the sign-in; the rest is what DSM's UI and Home Assistant use, and it's tested against answers in those shapes, not a real Synology.

**Notifications** (`heal/notify.go`, `internal/notify`, `setup/notify_step.go`). Each event goes to `alert`: a problem is sent once per app and message until an event of the same app works (`ok`), which is then sent as over; any other new repair is sent only when the global `notify_repairs` is on. Sending runs in the background with a 30-second limit, and a failure is only logged. Targets are the secret global settings `discord_webhook`, `pushover_user` and `pushover_token`. Only Discord's own webhook URLs are accepted: dockarr takes the ID and token from the URL and posts to `discord.com/api/webhooks/` (an embed, coloured by kind), so the setting can't point it anywhere else. Pushover gets `messages.json`, priority 0 for problems and −1 (quiet) otherwise. The step's checks use `GET` on the webhook and Pushover's `users/validate.json`, so they send nothing. Errors never include the URL or keys.

## Backend

- **HTTP:** the standard library `net/http` mux. [huma v2](https://huma.rocks) registers typed operations on it and generates the OpenAPI 3.1 spec at `/api/openapi` (interactive docs at `/api/docs`). With `DOCKARR_TLS_CERT` and `DOCKARR_TLS_KEY` set, it serves HTTPS itself.
- **One place for shared settings:** every global setting is in a form of some step in `web/src/features/setup/steps.ts`. The Settings page (`features/setup/SettingsPage.tsx`) is the setup wizard: guided, step by step, until every step is done (or with `?guided`), then the same steps as sections under headings (`sections.ts`), opening on the first one with a failed check or not done. Other pages link to their section instead of repeating its settings. `TestSettingsHaveAHome` (in `internal/catalog`) reads `steps.ts` and fails if a global setting is in no step's form.
- **Busy colours:** `web/src/lib/busy.ts` compares CPU and memory with `usage_warn_pct` and `usage_crit_pct`. A value counts as busy only once it has stayed at a level for 30 seconds: the app tiles check the last 30 seconds of their stats history, and the Overview's cards keep when each level was first reached.
- **API types for the web:** `dockarr openapi` prints the spec. `npm run gen:api` turns it into `web/src/api/schema.d.ts`, and `openapi-fetch` uses those types, so frontend and backend types can't drift apart.
- **Streams:** `GET /api/stream/stats`, `GET /api/stream/logs/{id}?tail=N` and `GET /api/stream/tasks/{id}` use SSE. The data only flows server → browser, so SSE is simpler than WebSockets and reconnects automatically. WebSockets will be added only for interactive container shells.
- **Stats collector:** every 3 seconds it takes a one-shot sample of each running container in parallel and computes CPU % from the previous sample, as a share of all of the Docker host's cores (0-100, unlike `docker stats`, which counts each core as 100%). Memory is usage minus inactive page cache, matching `docker stats`. Each sample set is fanned out to subscribers.
- **Machine:** `GET /api/system` reports the whole machine's CPU and memory (`internal/sysstat`: on Linux from `/proc/stat` and `/proc/meminfo`; on a Mac from `ps`, `sysctl hw.memsize` and `vm_stat`, counting active, wired and compressed pages) and the Docker host's cores and memory from Docker's info, which on a Mac is Docker Desktop's VM.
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

- **Accounts and roles:** the first admin is created via `POST /api/auth/setup`. This works only while no users exist, enforced atomically in SQL. It also needs a one-time **setup code**, generated at startup while there's no account, logged, and written to `setup-code` (0600) in the data folder for the installer to print. So whoever reaches a fresh install first on the LAN can't claim it. The file is removed once the account exists.
- **Roles:** each account is an `admin`, `operator` or `viewer` (`users.role`). Admins manage the others through `/api/users`: adding one (with a random one-time password from `rand.Text()`, returned once), changing a role, resetting a password and removing an account. Changing a role or resetting a password deletes that account's sessions; removing it deletes its sessions and passkeys (`ON DELETE CASCADE`). The store refuses, in the same SQL statement, to demote or remove the last admin (`store.ErrLastAdmin`), and the API refuses an admin's own role change, reset or removal.
- **Passwords:** hashed with argon2id (OWASP baseline parameters), at most four at a time, since each hash takes 19 MiB. An unknown username is checked against a dummy hash, so it takes as long as a known one. `PUT /api/auth/password` needs the current password (throttled like sign-in) and signs out the user's other sessions; `POST /api/auth/signout-others` does only the latter. `dockarr passwd USERNAME`, run on the host, sets a random password, prints it and signs the account out everywhere.
- **Sessions:** 32-byte random tokens in an `HttpOnly`, `SameSite=Strict` cookie. Only the SHA-256 of each token is stored, so a leaked database can't be used to hijack sessions. Sessions expire after 30 days and are purged hourly. The database file is readable by its owner only.
- **Access:** every operation is registered through `register(s, need, op, handler)` in `internal/api/roles.go`, which records the least role it needs (`public`, `viewer`, `operator` or `admin`) in the operation's metadata and adds the `session` security scheme. One huma middleware answers 401 without a session and 403 when the account's role is below the operation's; an operation registered without a level needs admin, and an unknown role gets nothing. Plain handlers (SSE streams, posters and artwork) use `requireRole` with the same rule; they need `viewer`, except app logs (`/api/stream/logs/{id}`), which need `operator` since logs can contain keys and addresses. GETs need at least `viewer`. Running a step's checks (`POST /api/setup/steps/{id}/check`) is its own operation for operators; every other step action is admin-only. `TestEveryOperationDeclaresAccess` walks every registered operation and fails if one has no level, if the public set changes, or if a viewer could change something other than their own account; `TestRoleMatrix` checks each role against a sample of operations. The web UI reads the role from `GET /api/auth/status` (`useRole`) to hide or disable what the role can't use, but the server is the authority.
- **Login throttling:** 5 attempts (password, passkey, setup code or current password) per client per 15 minutes, counted before each attempt so parallel guesses can't slip through. Starting a passkey sign-in is limited to 20 a minute per client, so one client can't fill the 1,000 pending ceremonies. The client is the remote IP, except through the stack's Traefik: its `dockarr-proxy` middleware adds `X-Dockarr-Proxy` with Traefik's generated `proxy_key` (read from its secrets file by Traefik's file templating, never written into the file), and with that key dockarr uses Traefik's `X-Real-Ip`, which Traefik sets itself and a client can't forge. `X-Forwarded-For` alone is ignored, since anyone can send it.
- **Outgoing requests:** clients that send app keys (`X-Api-Key`, `X-Plex-Token`) come from `internal/safehttp`, which drops those headers when a redirect leaves the host (Go only drops `Authorization` and cookies).
- **CSRF:** `SameSite=Strict` cookies, JSON-only request bodies, and Go's `http.CrossOriginProtection`, which refuses state-changing requests from another origin (`Sec-Fetch-Site`/`Origin`), including sibling apps on the same domain.
- **Headers:** `Content-Security-Policy: frame-ancestors 'none'`, `X-Content-Type-Options: nosniff` and `Referrer-Policy: same-origin` on every response.

### Passkeys

Passkeys use WebAuthn through [go-webauthn](https://github.com/go-webauthn/webauthn). Each account can register any number of them, typically one per device, and list or remove each one. Passwords keep working alongside them.

- **Origin binding:**
  - The origin is `DOCKARR_URL` if set, otherwise `https://<dockarr_subdomain>.<domain>` while Traefik is on and both are set (`internal/api/passkey_origin.go`). Without either, passkeys are off.
  - The relying party ID is the origin's host name, and only that exact origin is accepted. A change to the domain or subdomain takes effect on the next request.
  - `/api/auth/status` returns the origin as `passkeyOrigin`. The UI offers passkeys only on that origin, and elsewhere (such as `http://192.168.1.10:8484`) links to it.
  - Browsers allow WebAuthn only in a secure context (HTTPS, or `localhost`) and only on a domain name, never an IP address. That's why passkeys need `https://dockarr.example.com`, not `http://192.168.1.10:8484`.
- **One step, no username:**
  - Registration requires discoverable credentials (resident keys) and user verification (biometric or PIN).
  - Sign-in therefore asks only for the passkey, and is a full replacement for the password, not a second factor.
  - The WebAuthn user handle is the 8-byte account ID.
- **Challenges:** held in memory for 5 minutes, used once, and capped at 1000 pending. Restarting dockarr cancels any ceremony in progress.
- **Storage:** the `passkeys` table holds the credential ID, owner, name, created and last-used times, and the credential record as opaque JSON. Store engines never interpret it. Sign-in saves the updated record (sign count, flags).
- **Attestation:** not verified (`none`). Any authenticator the user trusts is accepted, including iCloud Keychain, Google Password Manager, 1Password, Windows Hello and security keys.
- **Browser side:** the browser's own `PublicKeyCredential.parse*OptionsFromJSON` and `toJSON()` do the encoding, so no client library is needed.
- **Tests:** `internal/api/passkeys_test.go` drives the real HTTP API with a software authenticator (ES256), covering registration, sign-in, replay rejection and removal. `passkey_origin_test.go` covers the origin taken from the domain.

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

The SPA is installable: `web/public/manifest.webmanifest` (standalone, the theme's dark background, 192 and 512 px icons plus a maskable one) and an Apple touch icon, linked from `index.html` with `viewport-fit=cover` so the bottom bar can clear the home indicator. There's no service worker: dockarr is only useful while it can reach the server, and a cache would risk a stale UI after upgrades. The Go server sends the manifest as `application/manifest+json`.

- **Routing:** TanStack Router with code-based routes. The root route is an auth gate that shows first-run setup, sign-in, or the app shell.
- **Data:** TanStack Query for REST. `useStats` keeps **one shared** EventSource for live stats, with CPU history for sparklines and network rates derived from counters.
- **Keyboard system** (`lib/hotkeys.ts`):
  - a single global listener supporting chords (`mod+k`), sequences (`g o`) and plain keys
  - shortcuts are ignored while typing unless marked `global`
  - components register shortcuts with `useHotkeys` while mounted
  - page shortcuts override shell-level ones (`{ fallback: true }`)
  - the `?` overlay lists whatever is currently registered, so it's always accurate
- **List navigation:** `useListNav` moves focus between `[data-nav-item]` elements with `j`/`k`/arrows. Items are real links, so `↵` and clicks behave natively.
- **Preferences:** density, sidebar state, mode and theme are saved in `localStorage` per browser. Density is applied as `<html data-density>`, which switches the spacing and type tokens. The theme's colours are set on `<html>` (see [Themes](#themes)).

### Design system

Fonts, radii and spacing live in `web/src/styles/tokens.css`; colours come from the theme. Components never hard-code colours or fonts; translucent tints use `color-mix()` on a token. The values below are dockarr's dark theme.

| Token | Value | Use |
|---|---|---|
| `--bg` / `--panel` / `--inset` / `--line` | `#0b0d10` / `#12161b` / `#0e1115` / `#242b34` | Ground, surfaces, input and log wells, borders |
| `--text` / `--muted` / `--light` | `#e7eaee` / `#8d97a5` / `#c9cfd8` | Text, secondary text, tooltips and key caps |
| `--accent` / `--on-accent` | `#f26a1b` / `#fff` | Primary actions only, and text on accent fills (bright text elsewhere uses `--text`) |
| `--focus` | `#5fd7ff` | Focus rings and keyboard selection |
| `--ok` / `--warn` / `--err` / `--idle` | green / amber / red / grey | Status |
| `--series-1`…`--series-5` / `--grid` | blue, orange, aqua, yellow, magenta / `#222932` | Chart series in fixed order (never status colours), chart gridlines |
| Fonts | IBM Plex Sans, IBM Plex Sans Condensed, JetBrains Mono | UI text, uppercase labels, data and keys |

Fonts are bundled through Fontsource, so the UI makes no external requests.

### Themes

Each file in `web/src/themes/` is a theme, named after the file (`nord.json` → `nord`):

```json
{
  "name": "Nord",
  "description": "Cool arctic blues and frost.",
  "dark": { "bg": "#2a303b", "panel": "#2e3440", "text": "#eceff4", "accent": "#88c0d0" },
  "light": { "bg": "#eceff4", "panel": "#f8f9fb", "text": "#2e3440", "accent": "#5e81ac" }
}
```

`dark` and `light` map colour token names (without `--`) to CSS values. `dockarr.json` defines every token and is the default; a colour another theme leaves out comes from `dockarr.json` in the same mode (the other themes share its chart series, which pass the colour-blind checks on all their surfaces). `lib/theme.ts` loads the files at build time (`import.meta.glob`), sets the chosen theme's colours for the current mode as custom properties on `<html>`, with `color-scheme` and `data-mode`, and follows the system's setting in *System* mode. To add a theme, add a JSON file and rebuild; it appears on the Account page and in the command palette. Check that text keeps 4.5:1 contrast with `--panel`, and that `--bg` on `--accent` (primary buttons) keeps 3:1.

## Packaging

The multi-stage `Dockerfile` builds the web app (Node), then the Go binary with `web/dist` embedded (`CGO_ENABLED=0`), and copies it into `distroless/static` together with the static `docker` CLI and compose plugin from the official `docker:cli` image. The Node and Go stages run on the build machine's platform and Go cross-compiles for the target, so one build produces linux/amd64 and linux/arm64 without emulation. Base images are pinned by multi-arch index digest.

**Releases.** Pushing a `vX.Y.Z` tag runs `.github/workflows/release.yml`: it builds both platforms with buildx, pushes `ghcr.io/empus/dockarr:vX.Y.Z` (no `latest` tag) and a build provenance attestation. Steps in [development](development.md#releases).

**How it's installed.** `deploy/compose.yaml` runs `image: ${DOCKARR_IMAGE:-dockarr:local}` and keeps a `build:` section. On Linux, `install.sh` writes `DOCKARR_IMAGE=ghcr.io/empus/dockarr:vX.Y.Z` to `deploy/.env`, pulls it and runs `up -d --no-build`. With `--build`, for a branch, or when the pull fails, it leaves `DOCKARR_IMAGE` out and builds `dockarr:local` from the checked-out source; `--build` and a failed pull set `DOCKARR_BUILD=1` there, so upgrades keep building until `--ref vX.Y.Z` picks the image again. The installer still clones the repository, for the compose file. On a Mac, dockarr runs natively from `make build`.

The container runs as root because it needs the Docker socket, which is root-equivalent anyway. This is one reason the admin UI must stay on the LAN.
