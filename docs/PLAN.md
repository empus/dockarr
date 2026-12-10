# dockarr — build plan

Status: approved · Phases 0–4 complete, Phase 5 built, Phases 6–7 started · updated 2026-12-10

dockarr is a self-hosted web app that installs, wires together, monitors and manages an *arr media stack on Docker. Plex runs on another machine. Everything is configured from the browser: a setup wizard first, then settings pages.

## 1. Target environment

| Item | Choice |
|---|---|
| Host | Proxmox **VM** (not LXC: Docker plus NFS mounts inside unprivileged LXC is fragile) |
| Guest OS | Debian 13 or Ubuntu 24.04 LTS server, Docker Engine + Compose v2 |
| VM size | 4 vCPU · 8 GB RAM (6 GB min) |
| Disk 1 — system | 48–64 GB: OS, images, app databases, artwork, local backups |
| Disk 2 — scratch | **100–150 GB**: in-progress downloads only. `discard=on`, SSD emulation, `iothread`, excluded from vzdump backups (`backup=0`) |
| NAS | UniFi UNAS 4, NFS share `data` (SMB supported as fallback) |
| Plex | Separate machine, mounts `data/media` from the UNAS |

### Storage layout

```
/scratch            ← VM disk 2 (NVMe)
└── incomplete/        qBittorrent + SABnzbd in-progress only

/data               ← nfs://unas/data  (one share, so hardlinks work)
├── torrents/{tv,movies}   completed torrents, seeding
├── usenet/{tv,movies}     completed usenet
└── media/{tv,movies}      library (hardlinked from torrents/)
```

Every container sees the same paths, so no remote path mappings are needed.

Scratch stays small because of these guards:
- qBittorrent: at most 3 active downloads.
- dockarr pauses new downloads when scratch is over 85% full and resumes them below 70% (✅ in self-heal).
- Seeding never happens on scratch.

## 2. Services

| Service | Image (pinned) | Network | Notes |
|---|---|---|---|
| gluetun | qmcgaw/gluetun | — | VPN provider of your choice (ProtonVPN default; PIA, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe, IVPN, custom WireGuard), WireGuard or OpenVPN, port forwarding, kill switch, control server |
| qbittorrent | lscr.io/linuxserver/qbittorrent | `service:gluetun` (unless taken off the VPN) | Listen port kept in sync with the forwarded port |
| sabnzbd | lscr.io/linuxserver/sabnzbd | default (gluetun when routed) | Optional, off by default, not behind the VPN unless you route it |
| sonarr / radarr | lscr.io/linuxserver/* | default | |
| prowlarr | lscr.io/linuxserver/prowlarr | default | Option to route through gluetun |
| flaresolverr | ghcr.io/flaresolverr/flaresolverr | default | |
| bazarr | lscr.io/linuxserver/bazarr | default | |
| recyclarr | ghcr.io/recyclarr/recyclarr | default | 1080p quality profile and sizes (Compact or TRaSH), optional 4K and anime profiles, scheduled |
| unpackerr | golift/unpackerr | default | |
| seerr | Seerr official image | default | Check the merged project's status/image at build time; fall back to Jellyseerr |
| cloudflared | cloudflare/cloudflared | default | Remotely-managed tunnel, exposes Seerr only |
| tautulli | lscr.io/linuxserver/tautulli | default | |
| cleanuparr | Cleanuparr official image | default | Stalled/slow/malware download cleanup |
| qbit_manage | ghcr.io/stuffanthings/qbit_manage | default | Seeding rules, tagging, orphan cleanup |
| tunarr | ghcr.io/chrisbenincasa/tunarr (separate arm64 tag) | default | Optional Live TV: channels from the Plex libraries, read from the share; added to Plex as a tuner |
| dispatcharr | ghcr.io/dispatcharr/dispatcharr | default (gluetun when routed) | Optional Live TV: IPTV (M3U, Xtream Codes, XMLTV) and MediaMTX's streams as channels; added to Plex as a tuner |
| mediamtx | bluenviron/mediamtx | default | Optional Live TV: OBS (RTMP) and cameras (RTSP) publish with a password, channels from 900 |
| dockarr | dockarr (this project) | default | LAN-only admin UI, Docker socket |

## 3. Architecture

```
Browser (SPA) ──HTTP/WS──▶ dockarr (Go, single binary, embeds SPA)
                              ├── store       SQLite: settings, secrets (AES-GCM), audit log, users
                              ├── catalog     service manifests (embedded YAML) → compose.yaml
                              ├── compose     render · diff · apply (docker compose CLI bundled)
                              ├── docker      engine API: list, stats, logs, exec, events
                              ├── wiring      idempotent reconcilers between apps
                              ├── integrations  sonarr radarr prowlarr qbit sab seerr plex
                              │                 tautulli bazarr cloudflare gluetun notify
                              ├── storage     NFS/SMB probe + test suite
                              ├── events      bus → dashboard, notifications (Discord, Pushover)
                              └── jobs        scheduler: health checks, updates, backups, guards
```

On disk (`/opt/dockarr`): `stack/compose.yaml` (generated, readable) and `stack/secrets/<service>.env`, `appdata/<service>/`, `dockarr.db`, `secret.key`, `tls/`, `backups/`.

Key ideas:
- **Desired state → generated compose → apply.** Changes show a diff before applying. The stack keeps running without dockarr.
- **Update isolation.** dockarr (compose project `dockarr`) and the stack (project `dockarr-stack`) are separate. Updating dockarr never recreates stack containers. A new dockarr version never auto-applies stack changes; it shows a diff. Apply recreates only the services whose definition changed. Rendering must stay stable across dockarr versions: no dockarr version in stack labels or env. See `docs/architecture.md`.
- **Service catalog.** Each service is a manifest: image, version, ports, volumes, env, healthcheck, network mode, which settings it exposes, which wiring it takes part in. Adding a service means adding a manifest, which keeps it ready for open source.
- **Wiring engine.** Small reconcilers (`EnsureProwlarrApp(sonarr)`, `EnsureDownloadClient(radarr, qbit)`, `EnsureRootFolder`, `EnsurePlexConnect`, `EnsureSeerrServers`, …), each check → plan → apply. They show as a checklist in the UI and can be re-run as **Repair**.
- **Port forwarding.** gluetun's built-in port forwarding plus an up-command that pushes the port to qBittorrent's API. dockarr also checks it through gluetun's control server and re-syncs if they drift. Shown on the dashboard.
- **VPN verification.** The exit IP comes from gluetun's control server and is compared with the host's public IP (leak test). The kill switch is checked by stopping the tunnel in a controlled self-test from the wizard.
- **Realtime.** Server-Sent Events for one-way streams (`/api/stream/stats`, `/api/stream/logs/{id}`, later events and task progress). WebSockets only where input is needed (container shells).
- **Auth.** Local admin (argon2id) plus passkeys (WebAuthn, several per user), HttpOnly session cookie, CSRF. Passkeys need dockarr on an HTTPS host name (`DOCKARR_URL`). Roles later (admin / operator / viewer).
- **API.** Go `net/http` + [huma v2](https://huma.rocks) produces an OpenAPI spec; TypeScript types are generated from it with `openapi-typescript`, so the frontend and backend never drift.

## 4. Frontend

| Concern | Choice |
|---|---|
| Build | Vite, React 19, TypeScript |
| Routing / data | TanStack Router (type-safe), TanStack Query |
| Primitives | Native `<dialog>`, Radix Tooltip, cmdk (command palette); more Radix primitives only as needed |
| Styling | CSS custom-property tokens + CSS modules. No component kit. |
| Forms | react-hook-form + zod |
| Terminal views | xterm.js (logs, container shell) |
| Charts | uPlot (sparklines, throughput) |
| Mobile | Responsive layouts, bottom tab bar, action sheets, installable PWA |

### Visual language: "C's structure, B's soul"

- From C: sidebar navigation, headline numbers, the data-path diagram, service tiles, generous spacing on config pages.
- From B: monospace data, panel titles set into borders, small live graphs, a command palette, key hints.
- A **density toggle**: comfortable (C-like) or compact (B-like).
- **Light and dark mode** and colour themes, each one JSON file (✅ done: dockarr, Nord, Solarized, Dracula, Gruvbox).
- Hover, focus and press states on everything. Smooth but quick transitions, `prefers-reduced-motion` respected.

### Keyboard and mouse (both first-class)

- `⌘K` / `Ctrl K` opens the command palette (go to, restart, logs, update, approve, search media).
- `g d`, `g a`, `g q`, `g r`, `g l`, `g s` jump to dashboard, apps, queue, requests, logs and settings.
- `j` / `k` move in lists, `↵` opens, `r` restarts (with confirmation), `l` shows logs, `/` filters, `?` shows a shortcut overlay.
- Every shortcut has a clickable equivalent, and its key hint appears in the tooltip on hover.
- Visible focus rings, roving tabindex in lists and tables, full screen-reader labels.

## 5. Setup wizard

Each step is a form plus live checks, and Continue unlocks when all checks pass. Drafts auto-save and you can resume later.

As built: **services** (choose what to deploy), host, scratch, media share, VPN, qBittorrent, Usenet (SABnzbd), apps, indexers, Plex (an existing server or one in the stack, plus Tautulli), domain (DNS records, Traefik HTTPS, Cloudflare tunnel), requests (Seerr), notifications (Discord, Pushover) and backups. Steps whose services are all off are skipped. Step 11 below became the Stack page's diff and **Finish setup** on the Backups step, so there's no separate review step.

1. **Host checks:** Docker/Compose versions, CPU and RAM, disks, time sync, ports free.
2. **Admin account.**
3. **Local scratch:** pick disk/path, size check, set guard thresholds.
4. **Media NAS:** UNAS preset or generic NFS/SMB. Tests: reachable, export found, mount read-write, write/read/delete, **hardlink**, UID/GID ownership (one-click fix), throughput, free space. Creates the folder layout.
5. **VPN:** provider (ProtonVPN default, PIA, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe, IVPN, custom WireGuard) and connection (WireGuard default, OpenVPN), its login, location/server filter, port forwarding where offered, which apps go through it. Tests: tunnel up, exit IP, leak test, port forward received, kill switch.
6. **Download clients:** qBittorrent (behind the VPN by default), optional SABnzbd (provider, server, SSL; through the VPN if you choose).
7. **Indexers:** Prowlarr, with FlareSolverr added as a proxy. The user adds indexers in Prowlarr itself (linked) or later in dockarr.
8. **Plex:** sign in with plex.tv, pick a server, check the library path and that it's reachable.
9. **Seerr + tunnel:** Cloudflare API token, pick a zone (e.g. `labrix.io`), choose a subdomain (`requests`). dockarr creates the tunnel, DNS record and ingress rule. Seerr is connected to Plex, Sonarr and Radarr, and Plex sign-in is turned on.
10. **Notifications:** Discord webhook and/or Pushover keys, with a test message and the events to send.
11. **Review & deploy:** compose diff, pull images, start in dependency order, run all wiring reconcilers, final health report.

## 6. Day-2 features

- **Dashboard:** health, VPN/tunnel/NAS status, throughput, queue, pending requests, alerts, data-path diagram.
- **Apps:** start/stop/restart/update/recreate, logs (live, search, download), stats, shell, env/config view, open the app's own UI.
- **Queue:** ✅ the Downloads page (`g q`): live from qBittorrent and SABnzbd, labelled by Sonarr's and Radarr's queues; pause, resume and remove (in-progress only, through the app with blocklist); seeding; wanted lists with search; recent imports. Failed downloads can be retried (blocklist and search again).
- **Requests:** ✅ approve/decline from Seerr, works well on a phone.
- **Seeding rules:** ✅ presets in qbit_manage (*Seed until you remove them*, *Balanced*, *Light*; private torrents seed at least 14 days; torrents are stopped, never deleted) and Cleanuparr's *Replace stalled downloads*. Still to do: per-tracker rules, and showing qbit_manage's new config as a diff before it's written.
- **Quality profiles:** ✅ Recyclarr's *Quality profile* setting: dockarr's *Compact 1080p* (sizes from two settings, x265 preferred, no CAMs/Remux/4K) or the TRaSH Guides 1080p profiles, plus optional TRaSH 4K and anime profiles. Seerr requests with it (anime series with the anime profile); Settings → Apps and the apps' pages offer to move the existing library to it.
- **Updates:** ✅ pinned versions, update checks every 12 hours (notified), one-click update with an app-data backup first, rollback.
- **Backups:** ✅ daily app-data and database backups on the server and copied to the NAS, restore from the UI (the Backups page).
- **Notifications:** ✅ Discord and Pushover for what self-heal can't fix, an app unhealthy or restarting, and the VPN down, then when it's over; repairs optionally. The disk guard pausing and resuming downloads is sent too. Updates available are sent too. New requests come from Seerr's own Discord and Pushover agents, set up with the same keys.
- **Users:** one admin now; optional extra users with roles later.
- **Storage:** ✅ the Storage page (`g d`) and an Overview line: the share's and scratch disk's usage, the share's daily history and when it's full, and alerts at two levels. NAS monitoring through the NAS's own API (only reads): ✅ UniFi UNAS (pools, disks, health, temperatures, system), with alerts; ✅ TrueNAS and ✅ Unraid, passing on their own alerts, and ✅ Synology (these three tested against documented answers only). Later: a Synology user with two-step verification (a stored device token).
- **Settings layout:** ✅ one Settings page for every setting (the setup wizard: guided until it's done, then sections under headings, opening on the first that needs you), Account (appearance, password, other sessions, passkeys) at the foot of the sidebar and in the avatar menu with the light/dark switch, Stack, Storage and Backups linking to their sections instead of repeating them, the Media share step saying where the share is mounted from, a Backups step, status cards on the Overview, and amber and red for busy CPU and memory on the Overview and the app tiles.
- **Plex statistics:** ✅ from Tautulli, with no setup: plays and watch time by media type, stream type, weekday and hour, platform and user over any range, top titles with posters, per-user and per-library views, history, and live activity (also on the Overview).
- **Media details:** ✅ click an item on the Overview, Downloads, Statistics or Requests page for what Plex, Tautulli, Sonarr or Radarr, and Seerr know about it, with links to open it in each app.

## 7. Phases

| # | Phase | Outcome | Status |
|---|---|---|---|
| 0 | **Design system** | Merged B+C mockups (dashboard, wizard step, settings, logs, mobile) approved; tokens and core components defined | ✅ Done |
| 1 | **Skeleton** | Repo, Go server, auth, SPA shell, design tokens, keyboard layer + palette, read-only Docker views (containers, stats, live logs); storage layer (Store interface, sqlc, golang-migrate, master schema); passkeys and optional built-in TLS | ✅ Done |
| 2 | **Catalog + apply** | Service manifests, compose rendering into the separate `dockarr-stack` project, diff, per-service apply, start/stop/restart/update | ✅ Done |
| 3 | **Wizard I** | Host checks, admin, scratch, NAS test suite, VPN + port forwarding + leak test, deploy gluetun + qBittorrent | ✅ Done |
| 4 | **Wiring** | Prowlarr, FlareSolverr, Sonarr/Radarr, download clients, root folders, Unpackerr, Recyclarr, Bazarr | ✅ Done: shared app login, apps and private-indexer steps, English subtitles in Bazarr, wiring after every apply, open-app links. Added since: SABnzbd (Usenet step and download client), Recyclarr with a choice of 1080p profile and file sizes (*Compact 1080p* or TRaSH), Seerr using it and moving the library to it, qbit_manage (tagging only) and Cleanuparr (connected, cleaners off) |
| 5 | **Edge** | Plex sign-in, Seerr setup, Cloudflare tunnel + DNS automation, Tautulli, automatic HTTPS certificate for dockarr itself (ACME DNS-01 via Cloudflare) | ✅ Built: services step, Plex (existing or in the stack, libraries, Sonarr/Radarr notifications), Tautulli, a DNS record per app, Traefik with a wildcard Let's Encrypt certificate (dockarr included), Seerr through an optional Cloudflare tunnel (its own stage, with live status and `request.` as a second name) and fully set up. Stack page menu, Overview machine CPU/memory and tunnel status, and HTTPS/public links per app also landed. Needs a run on the VM |
| 6 | **Operations** | Full dashboard, queue, requests, seeding rules, notifications, updates/rollback, backups, disk guard, dockarr self-update via a helper container | Started: self-heal job (pinned VPN server, qBittorrent network and port, stalled torrents, apps' backoff) with events on the Overview; a Statistics page from Tautulli (charts and tables over any range, users, media, history, live activity); a Downloads page (live queue, seeding, wanted, recent). Live TV (Tunarr, Dispatcharr and MediaMTX, set up and registered in Plex, IPTV sources and OBS settings in the step, new channels turned on by self-heal) also landed and works with a real Plex Pass server. Notifications to Discord and Pushover (self-heal problems, app health, the VPN), the scratch disk guard, backups (daily, on the server and the share, restore from the Backups page), updates (checks, update with a backup first, rollback), a Requests page (approve and decline Seerr's requests; Seerr notifies the same Discord and Pushover) and seeding presets (qbit_manage, Cleanuparr's stalled downloads) landed |
| 7 | **Polish** | Mobile/PWA pass, roles, hardening, docs, CI, multi-arch images, open-source readiness | Started: `install.sh` (Linux and macOS, prerequisites, start at boot or login, upgrades), MIT licence, CI running `make check`, release tags, a security pass (first-run setup code, cross-origin protection, throttling, security headers, safer mount and backup scripts), Docker waiting for the NAS mount at boot, media on this machine as an alternative to a NAS (no mounting, local-disk checks, a deploy guard for missing folders), base images pinned by digest, docs refreshed. Still to do: roles (later), and the items in [Remaining work](#9-remaining-work) |

Each phase ends with something running on the VM.

## 8. Repo layout

```
dockarr/
├── cmd/dockarr/            entrypoint
├── internal/
│   ├── api/                huma handlers, websocket hub
│   ├── auth/
│   ├── catalog/            manifests/*.yaml (embedded)
│   ├── stack/              render, plan/diff, apply via docker compose
│   ├── secrets/
│   ├── tasks/
│   ├── docker/
│   ├── wiring/
│   ├── integrations/<app>/
│   ├── storage/
│   ├── events/
│   ├── jobs/
│   └── store/              Store interface; sqlite/ (schema.sql, migrations, sqlc queries)
├── web/                    Vite app (built output embedded via go:embed)
├── deploy/                 dockarr's own compose file
├── install.sh              installer and upgrader (Linux, macOS)
└── docs/
```

## 9. Remaining work

In order. Each lands on its own branch with tests and docs.

1. ✅ **Account password:** change it (current password, same throttling), and sign out other sessions.
2. ✅ **Hardening:** throttle unauthenticated passkey sign-in starts; take the client IP from Traefik's `X-Forwarded-For` only when the request comes from Traefik; don't follow redirects to another host with an app's API key.
3. ✅ **Downloads that need a manual import** (Radarr and Sonarr hold a release matched only by ID): show them as *Needs import* with the release name and what the app thinks it is, **Import** through the app's manual import, **Wrong release** (blocklist and search again, files left in the client), and a notification.
4. ✅ **Prebuilt images:** a release workflow publishes `ghcr.io/empus/dockarr:vX.Y.Z` (amd64 and arm64, with build provenance) on every tag; `install.sh` pulls it on Linux (`--build`, a branch, or a failed pull builds from source) and gets step-by-step progress, one plan screen and a summary box.
5. ✅ **Self-update** from dockarr's UI for image installs, through a helper container; source builds are told to re-run the installer.
6. ✅ **4K and anime profiles** through Recyclarr, each off by default; Compact 1080p stays the default. 4K is per title in the same Sonarr and Radarr, chosen in Seerr's advanced request options or in the app (no Seerr 4K server); anime series stay in the TV folder (Seerr's anime profile).
7. ✅ **Retry a failed download** from the Downloads page.
8. ✅ **Encrypted backups on the share**, optional, with their own passphrase.
9. ✅ **Phone install** (web app manifest and icons) and a mobile pass.
10. ✅ **Screenshots** from demo data (`make screenshots`), in the README and docs.

Not doing: a separate review step (see section 5), a container shell (xterm.js), uPlot (charts are SVG), and the data-path diagram.

## 10. Open items

- Confirm hardlinks over NFS on UniFi Drive with the wizard's real test. Fallback is copy mode with a warning about space use.
- ✅ License: MIT.
- Phase 3 left for later: SMB mounts (NFS only today; on a Mac, an SMB share mounted in Finder works). The scratch guard landed in Phase 6.
- Phase 4 left for later: per-tracker seeding rules; Bazarr: subtitle languages other than English; public indexers. dockarr joins the stack's network to reach the apps; on a Mac it uses their published ports.
- Phase 5 left for later: Plex sign-in for Seerr's other users is Seerr's own; the host port check doesn't cover Plex's 32400.
