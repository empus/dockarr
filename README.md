<img src="assets/icon.svg" width="64" height="64" alt="">

# dockarr

A self-hosted web console that sets up, wires together, monitors and manages an *arr media stack on Docker: Sonarr, Radarr, Prowlarr, qBittorrent behind a VPN, Seerr, Plex and their supporting apps.

> **Status: early testing.** Expect rough edges, and please [report them](https://github.com/empus/dockarr/issues).

![The Overview: headline numbers, VPN, storage and downloads, what Plex is playing and a tile per app](docs/images/overview.png)

**[More screenshots →](docs/management.md)** Every page, with Settings, Downloads, Calendar, Add, Requests, Statistics, Backups, Apps and the phone view.

## What it does

- **Guided setup:** checks the host, mounts your NAS share (NFS or SMB) or uses a local disk, brings up the VPN (ProtonVPN, PIA, Mullvad and more) and deploys the apps you pick.
- **Wires the apps together:** download clients, private and public indexers, library folders, quality profiles (1080p, with optional 4K and anime), seeding limits with per-tracker overrides, subtitles in your languages, Plex and Seerr, with no copying of API keys.
- **Keeps it running:** self-heal for the VPN and stalled downloads, alerts to Discord, Pushover or IRC, daily backups (optionally encrypted on the share), app updates with rollback, and one-click updates of dockarr itself.
- **Day to day:** a live dashboard, downloads (including ones that need a manual import), a calendar of episodes and films due, adding new shows and films, requests, Plex statistics, logs, and an event log of what broke, what dockarr fixed and who changed what, on desktop or phone, or added to your phone's home screen.
- **Your household:** admin, operator and viewer accounts, with passkeys.
- **On IRC (optional):** bots that post alerts to your channels and answer commands: status, downloads, health, and requests by season, made as each person's own Seerr user.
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
| [Bazarr](https://www.bazarr.media) | Downloads subtitles in the languages you pick |
| **Upkeep** | |
| [qbit_manage](https://github.com/StuffAnThings/qbit_manage) | Tags torrents and applies seeding limits, with optional per-tracker overrides |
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

Your media can be on a NAS or on the machine itself.

| | Minimum | Recommended |
|---|---|---|
| Machine | 64-bit Linux (amd64 or arm64) | A Debian 13 or Ubuntu 24.04 VM |
| CPU | 2 cores | 4 cores |
| Memory | 6 GB | 8 GB |
| Disk | 32 GB | 48–64 GB, plus a 100–150 GB NVMe disk for downloads |

A Mac with Docker Desktop works for trying it out. See [requirements](docs/installation.md#requirements) for the details.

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

Then open `http://<machine>:8484` and create your admin account with the **setup code** the installer printed. dockarr then walks you through the rest in **Settings**.

Run the same command again to upgrade. [Installation](docs/installation.md) covers manual installs, options, HTTPS and uninstalling.

> Keep dockarr on your LAN or VPN. It controls Docker, so never expose port 8484 to the internet.

## Docs

Start at [Installation](docs/installation.md); the rest are listed in [docs](docs/README.md).

## Contributing

Read [AGENTS.md](AGENTS.md) for the rules that apply to every contributor. Run `make check` before sending a change.

Found a security problem? Report it privately, as [SECURITY.md](SECURITY.md) describes.

## Licence

[MIT](LICENSE)

dockarr manages software that downloads media; it doesn't host, index or provide any content. It's meant for media you have the right to download, and it doesn't condone piracy. How you use it is your responsibility, including following the laws where you live.
