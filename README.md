<img src="assets/icon.svg" width="64" height="64" alt="">

# dockarr

A self-hosted web console that sets up, wires together, monitors, and manages an *arr media stack on Docker: Sonarr, Radarr, Prowlarr, qBittorrent behind a ProtonVPN gluetun tunnel, Seerr behind a Cloudflare Tunnel, and their supporting apps. Plex runs on a separate machine.

> **Status: early development (Phase 1 of 8).** Today dockarr is a secure, keyboard-friendly dashboard for the containers on a Docker host: live status, resource stats, and streaming logs. The setup wizard, stack deployment, and app wiring land in later phases. See the [roadmap](docs/PLAN.md).

## Features (so far)

- **Overview dashboard:** running count, CPU, memory, network throughput, and a live tile for every container.
- **Apps:** a filterable list, plus a detail page with live logs (filter, level chips, follow, wrap, download) and container info.
- **Keyboard first, mouse friendly:** `⌘K`/`Ctrl K` command palette, `g`-key navigation, `j`/`k` lists, and `?` for every shortcut. Every action also works by click, and tooltips show its key.
- **Comfortable or compact density,** and a collapsible sidebar.
- **Responsive:** a bottom tab bar and touch-sized controls on phones.
- **Secure by default:** a first-run admin account, argon2id password hashing, **passkeys** (one per device, each viewable and removable), HttpOnly SameSite sessions, and login throttling.
- **Updates without downtime for your media:** dockarr is a separate compose project from the stack it manages, so updating dockarr never restarts the *arr apps.
- **Single binary:** a Go server with the web UI embedded. One container, one volume.

## Quick start

On a Linux host with Docker:

```sh
git clone https://github.com/empus/dockarr.git && cd dockarr
docker compose -f deploy/compose.yaml up -d --build
```

Open `http://<host>:8484` and create the admin account. Full instructions: [docs/installation.md](docs/installation.md).

## Documentation

| Doc | What's in it |
|---|---|
| [Installation](docs/installation.md) | Host requirements (Proxmox VM sizing), install, configuration, HTTPS and passkeys, upgrade, uninstall |
| [Management](docs/management.md) | Using the UI, keyboard shortcuts, resetting access |
| [Architecture](docs/architecture.md) | How dockarr is built, with diagrams: system context, update isolation, storage, passkeys, frontend |
| [Development](docs/development.md) | Running locally, regenerating API types, checks, conventions |
| [Roadmap](docs/PLAN.md) | The full plan and phase status |

## Tech stack

Go (standard `net/http`, [huma](https://huma.rocks) for a typed REST API and OpenAPI, the Moby Docker client, go-webauthn for passkeys, pure-Go SQLite with sqlc-generated queries and golang-migrate migrations behind a storage interface ready for PostgreSQL) and React with TypeScript (Vite, TanStack Router and Query, cmdk, Radix Tooltip, openapi-fetch).

## Contributing

Read [AGENTS.md](AGENTS.md) for the code rules that apply to every contributor, human or AI.
