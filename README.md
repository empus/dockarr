<img src="assets/icon.svg" width="64" height="64" alt="">

# dockarr

A self-hosted web console that sets up, wires together, monitors and manages an *arr media stack on Docker: Sonarr, Radarr, Prowlarr, qBittorrent behind a VPN, Seerr, Plex and their supporting apps.

> **Status: early testing.** Expect rough edges, and please [report them](https://github.com/empus/dockarr/issues).

![The Overview: headline numbers, VPN, storage and downloads, what Plex is playing and a tile per app](docs/images/overview.png)

<details>
<summary><b>More screenshots</b></summary>

**Downloads:** every download with its progress, source and what Sonarr or Radarr makes of it, including one waiting for a manual import.
![Downloads](docs/images/downloads.png)

**Settings:** one step per part of the stack, with live checks and one-click fixes.
![Settings](docs/images/settings.png)

**Statistics:** a week of Plex plays from Tautulli.
![Statistics](docs/images/statistics.png)

**Requests:** approve or decline what your Plex users asked for in Seerr.
![Requests](docs/images/requests.png)

**Stack:** pick the apps, then review the exact `compose.yaml` diff before applying.
![Stack](docs/images/stack.png)

**Backups:** daily backups of every app, with restore.
![Backups](docs/images/backups.png)

**Apps:** every container, and a new dockarr release to install in one click.
![Apps](docs/images/apps.png)

**An app:** live logs, resources, and update or roll back.
![An app's page](docs/images/app.png)

**Command palette** (`⌘K`): jump anywhere or run a command.
![Command palette](docs/images/palette.png)

**Light mode**, and five themes in each mode.
![Overview in light mode](docs/images/overview-light.png)

**On a phone:** Overview, Downloads and Settings.
<p><img src="docs/images/overview-phone.png" width="260" alt="Overview on a phone"> <img src="docs/images/downloads-phone.png" width="260" alt="Downloads on a phone"> <img src="docs/images/settings-phone.png" width="260" alt="Settings on a phone"></p>

The screenshots use made-up demo data. Film titles are the [Blender Foundation's open movies](https://studio.blender.org/films/) (CC BY) and public-domain films; the TV shows, users and addresses are fictional.

</details>

## What it does

- **Guided setup:** checks the host, mounts your NAS share or uses a local disk, brings up the VPN (ProtonVPN, PIA, Mullvad and more) and deploys the apps you pick.
- **Wires the apps together:** download clients, indexers, library folders, quality profiles, subtitles, Plex and Seerr, with no copying of API keys.
- **Keeps it running:** self-heal for the VPN and stalled downloads, alerts to Discord or Pushover, daily backups, and app updates with rollback.
- **Day to day:** a live dashboard, downloads, requests, Plex statistics and logs, on desktop or phone.
- **Your domain (optional):** HTTPS names for every app, and Seerr published through a Cloudflare tunnel.
- **Safe with your data:** it never moves, changes or deletes existing media. The stack runs separately, so updating dockarr never restarts your apps.

## Apps

Pick the ones you want in **Settings**; dockarr deploys them and connects them to each other.

| App | What it does |
|---|---|
| **Downloads** | |
| [Gluetun](https://github.com/qdm12/gluetun) | VPN tunnel with a kill switch and port forwarding |
| [qBittorrent](https://www.qbittorrent.org) | Torrent client, behind the VPN |
| [SABnzbd](https://sabnzbd.org) | Usenet downloader (optional) |
| [Unpackerr](https://github.com/Unpackerr/unpackerr) | Extracts downloaded archives for import |
| **Library** | |
| [Sonarr](https://sonarr.tv) | Finds, downloads and organises TV series |
| [Radarr](https://radarr.video) | Finds, downloads and organises movies |
| [Prowlarr](https://prowlarr.com) | Manages indexers and syncs them to Sonarr and Radarr |
| [FlareSolverr](https://github.com/FlareSolverr/FlareSolverr) | Gets Prowlarr past Cloudflare challenges |
| [Recyclarr](https://recyclarr.dev) | Keeps the 1080p quality profile and file sizes in line, plus optional 4K and anime profiles |
| [Bazarr](https://www.bazarr.media) | Downloads subtitles |
| **Upkeep** | |
| [qbit_manage](https://github.com/StuffAnThings/qbit_manage) | Tags torrents and applies seeding limits |
| [Cleanuparr](https://github.com/Cleanuparr/Cleanuparr) | Replaces stalled, slow and malicious downloads |
| **Plex and requests** | |
| [Plex](https://www.plex.tv) | Streams your library (or use a Plex server you already have) |
| [Tautulli](https://tautulli.com) | Plex activity and statistics |
| [Seerr](https://github.com/seerr-team/seerr) | Request portal for your Plex users |
| **Access** (optional) | |
| [Traefik](https://traefik.io) | HTTPS names on your domain for every app, on your network |
| [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/) | Publishes Seerr on the internet without opening ports |
| **Live TV** (optional) | |
| [Tunarr](https://tunarr.com) | 24/7 channels made from your own shows and movies |
| [Dispatcharr](https://github.com/Dispatcharr/Dispatcharr) | Your IPTV channels and guide in Plex |
| [MediaMTX](https://github.com/bluenviron/mediamtx) | Streams from OBS and cameras as channels |

## Install

Your media can be on a NAS or on the machine itself. A Linux VM is best for the real stack (4 vCPU, 8 GB RAM, a second disk for downloads); see [requirements](docs/installation.md#requirements).

<details open>
<summary><b>Linux</b> (Debian or Ubuntu)</summary>

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

This installs git and Docker if they're missing, then downloads the newest release of dockarr (amd64 or arm64) and starts it. Docker is enabled at boot, which brings dockarr and the stack back after a restart. To build from source instead, add `--build` (`… | bash -s -- --build`).

</details>

<details>
<summary><b>macOS</b> (for trying it out)</summary>

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

This installs Homebrew, git, Go, Node and Docker Desktop if they're missing, builds dockarr and starts it at login.

</details>

Then open `http://<machine>:8484` and create your admin account with the **setup code** the installer printed. **Settings** walks you through the rest.

Run the same command again to upgrade. [Installation](docs/installation.md) covers manual installs, options, HTTPS and uninstalling.

> Keep dockarr on your LAN or VPN. It controls Docker, so never expose port 8484 to the internet.

## Docs

Start at [Installation](docs/installation.md); the rest are listed in [docs](docs/README.md).

## Contributing

Read [AGENTS.md](AGENTS.md) for the rules that apply to every contributor. Run `make check` before sending a change.

## Licence

[MIT](LICENSE)
