<img src="assets/icon.svg" width="64" height="64" alt="">

# dockarr

A self-hosted web console that sets up, wires together, monitors, and manages an *arr media stack on Docker: Sonarr, Radarr, Prowlarr, qBittorrent behind a gluetun VPN tunnel (ProtonVPN, PIA, Mullvad and more), Seerr behind a Cloudflare Tunnel, and their supporting apps. Plex runs on a separate machine.

> **Status: early development (Phase 4 of 8).** Today dockarr is a secure, keyboard-friendly dashboard for the containers on a Docker host (live status, stats and logs). It can also deploy and manage the media stack: choose apps, configure them, review the compose diff and apply. A setup wizard checks the host, mounts the NAS, brings up the VPN and qBittorrent, then deploys the other apps and connects them to each other. See the [roadmap](docs/PLAN.md).

## Features (so far)

- **Overview dashboard:** running count, the apps' CPU and memory against what Docker has, the whole machine's CPU and memory, network throughput, public access status, and a live tile for every container with CPU and memory graphs, sized to fill the screen.
- **Downloads:** a live page of what qBittorrent and SABnzbd are downloading, with what Sonarr and Radarr say each one is (show and episode, or film; quality; indexer; why it hasn't imported), progress, speed and time left. Pause, resume or remove downloads still in progress, see what's seeding, page through what Sonarr and Radarr still want and search for it, and see what was imported lately.
- **Plex statistics:** with Tautulli on, a Statistics page shows plays and watch time over 7, 30 or 90 days, a year, all time or any dates you pick: by media type, by how they were streamed, by weekday and hour, by platform and by user, each as a chart or a table. It also has the most watched and most popular titles with their posters, a page per user and per library, the full play history, and what's playing now (also on the Overview). dockarr sets up Tautulli's API key itself.
- **Media details:** click a film, show or episode on the Overview, Downloads, Statistics or Requests page to see what Plex, Tautulli, Sonarr or Radarr, and Seerr know about it (summary, ratings, cast, its file, who watched it, each season's episodes, who requested it), and open it in any of those apps in a new tab.
- **Apps:** a filterable list, plus a detail page with live CPU and memory graphs, live logs (filter, level chips, follow, wrap, download, full-width view), container info, and start, stop, restart and update.
- **Settings, with a guided setup:** every setting in one place, walked through step by step the first time, then by section: choose your services, with a description of each; host checks; scratch disk checks; NAS mount with `/etc/fstab` setup, configurable folder names (existing folders are used as they are), and write, read, hardlink and ownership tests; a VPN through gluetun (ProtonVPN by default, or Private Internet Access, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe, IVPN or your own WireGuard server, over WireGuard or OpenVPN) with exit IP, leak, port-forward and kill-switch tests; qBittorrent deployed inside the VPN and configured (folders, queue, login, forwarded port); SABnzbd with your Usenet provider; a switch per app for which download clients go through the VPN (qBittorrent by default, with a confirmation and a standing warning if you take it off); Plex, either your own server or a new one in the stack, signed in with your Plex account; HTTPS names on your domain for every app; Live TV (Tunarr, Dispatcharr and MediaMTX) registered in Plex; and Seerr set up end to end. Steps for services you turned off are skipped.
- **App wiring:** one login for every app's web UI; Sonarr and Radarr get their library folder, qBittorrent with their category, a recycle bin, safe file handling and renaming of imported files; Prowlarr syncs indexers to both and uses FlareSolverr; Bazarr fetches English subtitles; Unpackerr connects to both; SABnzbd is a second download client; Plex rescans what Sonarr and Radarr import; Recyclarr adds a 1080p quality profile with file-size limits (*Compact 1080p* by default: movies about 2–6 GB, episodes about 1 GB, x265 preferred, no CAMs, Remux or 4K; or the TRaSH Guides profiles), Seerr requests with it, and a check offers to move the existing library to it; qbit_manage tags torrents and stops seeding at a preset's limits (private torrents seed at least 14 days), and Cleanuparr is connected, both with every deleting option off (optionally, Cleanuparr replaces stalled downloads); Tautulli watches Plex and gives dockarr its statistics. It runs again after every apply, and **Connect apps** sends settings that need no apply (folders, categories, logins to other services) without restarting anything. Every app's page has its settings too, and its Settings section's actions and checks (VPN tests, qBittorrent's port, indexers, the Plex sign-in), so you rarely go back to Settings. Seerr is kept connected to Sonarr, Radarr and Plex. Private trackers are added from dockarr too: pick one from Prowlarr's list, enter its login, and Prowlarr tests it. Every app has a link that opens its own web UI.
- **Self-heal:** every minute dockarr keeps the VPN on one pinned server (moving only when it keeps failing), keeps the apps routed through the VPN on its network and qBittorrent on its forwarded port, asks trackers again for stalled torrents, and clears the backoff Sonarr, Radarr and Prowlarr put on what failed once it works again. Tracker logins are never retried after a failed sign-in.
- **Notifications:** what dockarr can't fix, an app that stays unhealthy or keeps restarting, and the VPN going down go to Discord and/or Pushover, once each, and again when it's over.
- **Requests:** approve or decline Seerr's requests from your phone, with posters; Seerr sends new ones to the same Discord and Pushover.
- **Backups:** every app's data and dockarr's database, daily, on the server with a copy on the share; restore an app from the Backups page.
- **Updates:** every app stays on a pinned version; dockarr finds newer ones, and updates one with a backup first and a rollback.
- **Live TV in Plex (optional):** one switch turns on Tunarr, Dispatcharr and MediaMTX. Tunarr makes 24/7 channels from your own shows and movies, reading the files straight from the share and transcoding at 720p for a CPU without a GPU. Dispatcharr brings in an IPTV provider's channels and guide from an M3U playlist or Xtream Codes login; you add them from dockarr, and the logins go straight to Dispatcharr. MediaMTX receives live video from OBS or a camera, and each stream becomes a channel. dockarr adds each tuner and its guide to Plex (your own server or the one in the stack; Live TV needs Plex Pass) and turns on its channels.
- **Your domain:** each app gets an HTTPS name such as `sonarr.example.com`. dockarr creates the Cloudflare DNS records pointing at the server, Traefik serves them with a Let's Encrypt certificate on your network, and, if you choose, a Cloudflare tunnel publishes only Seerr to the internet (at `seerr.` and `request.` names by default), with no open ports. Change a name anywhere and **Sync DNS** brings Cloudflare in step, removing dockarr's records for names no longer used; records you made yourself are left alone. Each app has links to its port, its HTTPS name and its public address.
- **Stack:** a catalog of 20 pinned services (gluetun, qBittorrent, SABnzbd, Sonarr, Radarr, Prowlarr, Bazarr, FlareSolverr, Plex, Tunarr, Dispatcharr, MediaMTX, Recyclarr, Unpackerr, Seerr, Traefik, cloudflared, Tautulli, Cleanuparr, qbit_manage), grouped by category with collapsible shared settings. Turn them on or off, edit their settings, review a diff of the generated `compose.yaml`, and apply everything or one app at a time, with live output. Secrets are encrypted at rest and kept out of the compose file.
- **Keyboard first, mouse friendly:** `⌘K`/`Ctrl K` command palette, `g`-key navigation, `j`/`k` lists, and `?` for every shortcut. Every action also works by click, and tooltips show its key.
- **Light and dark mode, five themes** (dockarr, Nord, Solarized, Dracula, Gruvbox; each one JSON file), comfortable or compact density, a collapsible sidebar, and a header with live stack status that slides away as you scroll.
- **Linux and macOS:** a Linux VM for the real stack, or a Mac with Docker Desktop for trying it out.
- **Responsive:** a bottom tab bar and touch-sized controls on phones.
- **Secure by default:** a first-run admin account, argon2id password hashing, **passkeys** (one per device, each viewable and removable), HttpOnly SameSite sessions, and login throttling.
- **Updates without downtime for your media:** dockarr is a separate compose project from the stack it manages, so updating dockarr never restarts the *arr apps.
- **Single binary:** a Go server with the web UI embedded. One container, one volume.

## Quick start

On a Linux host with Docker (on a Mac, run it natively instead; see [installation](docs/installation.md#on-a-mac)):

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
| [Architecture](docs/architecture.md) | How dockarr is built, with diagrams: system context, update isolation, stack engine, storage, passkeys, frontend |
| [Development](docs/development.md) | Running locally, regenerating API types, adding a service, checks, conventions |
| [Roadmap](docs/PLAN.md) | The full plan and phase status |

## Tech stack

Go (standard `net/http`, [huma](https://huma.rocks) for a typed REST API and OpenAPI, the Moby Docker client plus the bundled `docker compose` CLI, go-webauthn for passkeys, pure-Go SQLite with sqlc-generated queries and golang-migrate migrations behind a storage interface ready for PostgreSQL) and React with TypeScript (Vite, TanStack Router and Query, cmdk, Radix Tooltip, openapi-fetch).

## Contributing

Read [AGENTS.md](AGENTS.md) for the code rules that apply to every contributor, human or AI.
