<img src="assets/icon.svg" width="64" height="64" alt="">

# dockarr

A self-hosted web console that sets up, wires together, monitors and manages an *arr media stack on Docker: Sonarr, Radarr, Prowlarr, qBittorrent behind a VPN, Seerr, Plex and their supporting apps.

> **Status: early testing.** Expect rough edges, and please [report them](https://github.com/empus/dockarr/issues).

## What it does

- **Guided setup:** checks the host, mounts your NAS share or uses a local disk, brings up the VPN (ProtonVPN, PIA, Mullvad and more) and deploys the apps you pick.
- **Wires the apps together:** download clients, indexers, library folders, quality profiles, subtitles, Plex and Seerr, with no copying of API keys.
- **Keeps it running:** self-heal for the VPN and stalled downloads, alerts to Discord or Pushover, daily backups, and app updates with rollback.
- **Day to day:** a live dashboard, downloads, requests, Plex statistics and logs, on desktop or phone.
- **Your domain (optional):** HTTPS names for every app, and Seerr published through a Cloudflare tunnel.
- **Safe with your data:** it never moves, changes or deletes existing media. The stack runs separately, so updating dockarr never restarts your apps.

## Install

Your media can be on a NAS or on the machine itself. A Linux VM is best for the real stack (4 vCPU, 8 GB RAM, a second disk for downloads); see [requirements](docs/installation.md#requirements).

<details open>
<summary><b>Linux</b> (Debian or Ubuntu)</summary>

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

This installs git and Docker if they're missing, builds dockarr and starts it. Docker is enabled at boot, which brings dockarr and the stack back after a restart.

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

| | |
|---|---|
| [Installation](docs/installation.md) | Requirements, install, configuration, HTTPS and passkeys, upgrade, uninstall |
| [Management](docs/management.md) | Using dockarr: settings, pages, shortcuts, troubleshooting |
| [Architecture](docs/architecture.md) | How it's built |
| [Development](docs/development.md) | Running locally, adding a service, checks, releases |
| [Roadmap](docs/PLAN.md) | The plan and what's done |

## Contributing

Read [AGENTS.md](AGENTS.md) for the rules that apply to every contributor. Run `make check` before sending a change.

## Licence

[MIT](LICENSE)
