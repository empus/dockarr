# Installation

dockarr runs on a **Linux machine with Docker**, ideally a VM of its own. A **Mac** works for trying it out. One script installs it on either, along with everything it needs.

Your media can be **on a NAS** (dockarr mounts its share, over NFS or SMB) or **on the machine itself** (a local disk or folder). You choose in Settings → Media share.

- [Requirements](#requirements)
- [Install on Linux](#install-on-linux)
- [Install on a Mac](#install-on-a-mac)
- [Before you start setup](#before-you-start-setup)
- [Scratch disk](#scratch-disk)
- [Upgrade](#upgrade)
- [HTTPS and passkeys](#https-and-passkeys)
- [Reference](#reference): installer options, manual install, configuration, data folder, reboots
- [Uninstall](#uninstall)

## Requirements

| | Minimum | Recommended |
|---|---|---|
| **Machine** | 64-bit Linux (amd64 or arm64) with Docker Engine 24+ and Compose v2 | A Debian 13 or Ubuntu 24.04 LTS VM |
| **CPU** | 2 cores | 4 cores |
| **Memory** | 6 GB | 8 GB |
| **System disk** | 32 GB (20 GB free for images and app data) | 48–64 GB |
| **Downloads disk** | A folder on the system disk | A second disk of 100–150 GB on NVMe, the [scratch disk](#scratch-disk) |
| **Network** | Same LAN as the NAS, if you use one | 2.5 GbE |

The installer sets up Docker itself on Debian, Ubuntu and their derivatives. The Settings → Host step checks the CPU, memory and free space against these numbers.

- **On Proxmox**, use a full VM rather than an LXC container: Docker and NFS mounts inside unprivileged LXC containers are fragile. For the scratch disk, set `discard=on`, `ssd=1`, `iothread=1` and `backup=0`.
- **Ports:** dockarr uses 8484. With a domain, Traefik needs 80 and 443. Plex in the stack uses 32400, and Live TV uses 8000, 9191, 1935, 8554 and 8888. Every app's web UI port is in Stack. If another program already uses one, Settings → Host says which and **Use free ports** moves the stack's to free ones, and dockarr won't start an app on a port that's taken. Likewise for container names: if you already run, say, a container named `plex`, **Rename ours** gives the stack's another name.
- **On a Mac:** macOS 14 or later (Apple silicon or Intel), an administrator account, and at least 6 GB of memory for Docker Desktop (Settings → Resources).

## Install on Linux

As a user with `sudo`, or as root:

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

The installer shows its plan and asks once before going ahead. Then it:

1. installs git, curl and Docker if they're missing, and starts Docker at every boot;
2. clones dockarr into `~/dockarr` and checks out the newest release;
3. downloads that release's image for this machine (amd64 or arm64), or builds it with `--build`;
4. starts dockarr, with its data in `/opt/dockarr`, and prints the address and a one-time **setup code**.

Open `http://<machine>:8484` and create your admin account with the setup code, a username and a password (8 characters or more). dockarr then opens **Settings**, which walks you through the rest. Read [Before you start setup](#before-you-start-setup) first. Other people can have their own accounts later, as an admin, operator or viewer ([Users and roles](management.md#users-and-roles)).

Each step shows a spinner, then a tick and how long it took. If a step fails, the installer shows the end of its log and a hint. The full log is in `~/.local/state/dockarr/install.log`. See [installer options](#installer-options) to change the folders, pick a version or build from source.

dockarr and the media stack are separate compose projects, `dockarr` and `dockarr-stack`, so installing, updating or removing dockarr never stops your media apps.

> **Keep dockarr on your LAN or VPN.** It controls Docker on the host, so never expose port 8484 to the internet or through the Cloudflare tunnel. To reach it from outside, use your own VPN (Tailscale, WireGuard, Twingate…).

## Install on a Mac

As your own user (not with `sudo`):

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

The installer installs Homebrew, git, Go, Node 24+ and Docker Desktop if they're missing (accept Docker Desktop's terms the first time). It builds dockarr and adds a login item, `io.dockarr.dockarr`, which starts Docker Desktop and then dockarr when you log in. Open <http://localhost:8484> and sign up with the setup code it prints.

On a Mac, dockarr runs natively rather than in a container, so its checks and mounts see the Mac rather than Docker Desktop's VM. Its data is in `~/dockarr-data`, and its log in `~/dockarr-data/dockarr.log`. The install log is in `~/Library/Logs/dockarr/install.log`.

Things that differ on a Mac:

- **The defaults** are `/Volumes/media` for the share, `~/dockarr-data/scratch` for downloads in progress, and your own user for PUID and PGID.
- **Mount** puts a NAS share, over NFS or SMB, in `/Volumes/<share>` and mounts it again at startup. You can also mount a share in Finder yourself. See [Media share](reference.md#media-share).
- **The scratch folder** can be anywhere under `/Users` or `/Volumes`.
- **dockarr reaches the apps** through their published ports on `localhost`. Plex in the stack publishes port 32400 too, and shows up in your Plex account as `docker-desktop`.
- **Docker Desktop** handles file ownership itself, so dockarr doesn't `chown` anything.

Run the real stack on Linux; the Mac is for trying dockarr out.

## Before you start setup

Settings' guided setup asks for these. Have them ready:

| What | Notes |
|---|---|
| **The scratch disk**, mounted | See [Scratch disk](#scratch-disk). Downloads in progress go there |
| **Where your media lives** | **On a NAS:** turn on NFS for the share and allow this machine's IP (on a UniFi UNAS: UniFi Drive → Settings → Services → NFS, then turn NFS on for the drive and add the IP). NFS has no password. If the NAS only shares over SMB, choose SMB and have a NAS user that can read and write the share; hardlinks over SMB depend on the NAS, and the checks test them. **On this machine:** a disk mounted through `/etc/fstab` |
| **Your folder names**, if you already have a library | The defaults are `torrents`, `tv`, `movies` and `usenet` at the top of the share. dockarr uses existing folders as they are, matching names case-insensitively, and never touches others |
| **An app login** | A username and password that dockarr sets for the web UIs of qBittorrent, Sonarr, Radarr, Prowlarr and Bazarr |
| **Your VPN login** | Your provider's WireGuard private key (or OpenVPN username and password). On ProtonVPN, create the WireGuard config with **NAT-PMP (Port Forwarding)** on, for a P2P server. The VPN step says where to find each provider's |
| **Your Plex account** | To sign in on the Plex step. If you already have a Plex server, have it on |
| *Optional:* Usenet provider | Server, username and password, for SABnzbd |
| *Optional:* a domain on Cloudflare | And an API token, for HTTPS names for every app and to publish Seerr. The Domain step opens Cloudflare with the token's permissions filled in ([details](reference.md#domain)) |
| *Optional:* a NAS API key | To monitor the NAS's pools and disks ([how to get one](reference.md#nas-monitoring)) |
| *Optional:* an IRC account for a bot | Its nick registered with the network's services, for [IRC bots](reference.md#irc-bots). The bot connects from this machine's address unless you send it through the VPN, a SOCKS5 proxy, or a VPN on the host itself |

[Settings](management.md#settings) explains each step.

## Scratch disk

The scratch disk holds downloads in progress, so the share and the system disk never fill up with partial files. dockarr doesn't format disks. Add a second disk to the VM, then:

```sh
lsblk                                    # find the new, empty disk, e.g. /dev/sdb
sudo mkfs.ext4 -L scratch /dev/sdb       # erases it
sudo mkdir -p /scratch
echo 'LABEL=scratch /scratch ext4 defaults,noatime,discard,nofail,x-systemd.before=docker.service 0 2' | sudo tee -a /etc/fstab
sudo systemctl daemon-reload && sudo mount /scratch
findmnt /scratch                         # shows the new disk on /scratch
```

With `nofail`, the machine still boots if the disk is missing, and Docker waits for the disk, so downloads never land on the system disk. Leave out `discard` on a spinning disk. To keep a disk that's already formatted, skip `mkfs` and use `UUID=<uuid>` and the filesystem type from `lsblk -f`.

Then enter `/scratch` in Settings → Scratch disk. **Prepare folder** creates `incomplete/` in it (and `usenet/` for SABnzbd), owned by the stack's user. Existing folders are left as they are, so one you made yourself must be writable by the stack's user (`sudo chown PUID:PGID /scratch/incomplete`, with the PUID and PGID from Settings); the step's checks test it.

## Upgrade

On Linux with the release image, use **Update dockarr…** on the Overview or Apps page when a new version shows there. Or, on any install, run the installer again:

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

Run it from any folder, as the same or another user: it finds the checkout dockarr was installed from (on Linux from the running container, on a Mac from its login item) and updates that. If dockarr is installed but not from a checkout it can read, it stops and asks for `--dir`.

Either way only dockarr restarts; the media stack keeps running. Your data is kept, and the database is migrated on start. If the new version changes how the stack is defined, the Stack page shows the change for you to apply. dockarr never applies it on its own. A few minutes after starting a new version, dockarr re-runs the checks of every Settings step you finished; if the new version expects something different (a folder moved, a setting added), it shows in [Events](management.md#events), on the bell and in your notifications, with the step that fixes it.

**Going back to an earlier version:** `… | bash -s -- --ref vX.Y.Z`. If the newer version changed the database, the older one won't start on it. Restore a copy of `/opt/dockarr` from before the upgrade.

## HTTPS and passkeys

Passkeys (Touch ID, Face ID, Windows Hello, a phone or a security key) need dockarr on an **HTTPS address with a host name**. Passwords work either way.

**With a domain in Settings → Domain** and Traefik on, there's nothing to set up: dockarr is at `https://dockarr.<your domain>` on your network, and passkeys work there. Open that address and add a passkey under **Account → Passkeys**. The name points to a private address, so it isn't reachable from the internet. To use another address, set `DOCKARR_URL` to it.

<details>
<summary><b>Without a domain in dockarr:</b> use your own certificate</summary>

1. **Pick a name** that resolves to the machine on your LAN, such as `dockarr.home.example.com`, with a local DNS record on your router or Pi-hole. Don't point public DNS at it.
2. **Get a certificate** for the name. With a domain on Cloudflare, certbot's DNS challenge needs no open ports:

   ```sh
   sudo certbot certonly --dns-cloudflare --dns-cloudflare-credentials ~/.cloudflare.ini -d dockarr.home.example.com
   sudo mkdir -p /opt/dockarr/tls
   sudo cp -L /etc/letsencrypt/live/dockarr.home.example.com/{fullchain,privkey}.pem /opt/dockarr/tls/
   ```

   Copy them again and restart dockarr after each renewal. A certbot deploy hook can do both.
3. **Add to `deploy/.env`:**

   ```sh
   DOCKARR_URL=https://dockarr.home.example.com:8484
   DOCKARR_TLS_CERT=/config/tls/fullchain.pem
   DOCKARR_TLS_KEY=/config/tls/privkey.pem
   ```

   The URL must match what you type in the browser, port included.
4. Run `sudo docker compose -f ~/dockarr/deploy/compose.yaml up -d` and add a passkey under **Account → Passkeys**.

</details>

A passkey only works on the host name it was made on. If you change dockarr's address (its subdomain, your domain or `DOCKARR_URL`), remove your passkeys and add them again.

## Reference

### Installer options

Pass them after `bash -s --`, for example `curl -fsSL …/install.sh | bash -s -- --data /srv/dockarr`.

| Option | What it does |
|---|---|
| `--ref vX.Y.Z` | Install that version, newer or older. A branch name builds from source |
| `--build` | Build from source instead of downloading the image (Linux). Remembered for upgrades until you pass `--ref vX.Y.Z` |
| `--data DIR` | dockarr's data folder (default `/opt/dockarr`, or `~/dockarr-data` on a Mac) |
| `--dir DIR` | Where the source goes (default: the checkout the installed dockarr runs from, or `~/dockarr`) |
| `--yes` | Don't ask before going ahead |
| `--verbose` | Show every command's output |
| `--uninstall` | Remove dockarr (see [Uninstall](#uninstall)) |

The installer also builds from source when there's no release yet, or when the image can't be downloaded (it says why).

### Without the installer

<details>
<summary><b>Linux</b></summary>

Install Docker ([docs.docker.com/engine/install](https://docs.docker.com/engine/install/)) and git, then:

```sh
sudo systemctl enable --now docker
git clone https://github.com/empus/dockarr.git ~/dockarr && cd ~/dockarr
git checkout vX.Y.Z   # the release you want
printf 'DOCKARR_IMAGE=ghcr.io/empus/dockarr:vX.Y.Z\nDOCKARR_DEPLOY_DIR=%s\n' "$PWD/deploy" >deploy/.env
sudo docker compose -f deploy/compose.yaml pull dockarr
sudo docker compose -f deploy/compose.yaml up -d --no-build
sudo cat /opt/dockarr/setup-code
```

To build from source, leave `DOCKARR_IMAGE` out and run `up -d --build`. To upgrade, check out the new tag, change `DOCKARR_IMAGE`, then `pull` and `up` again.

</details>

<details>
<summary><b>macOS</b></summary>

Install Docker Desktop, Go and Node 24+, then:

```sh
git clone https://github.com/empus/dockarr.git ~/dockarr && cd ~/dockarr
make build
DOCKARR_CONFIG_DIR=$HOME/dockarr-data ./bin/dockarr
```

To upgrade, check out the new tag, `make build`, then `launchctl kickstart -k gui/$(id -u)/io.dockarr.dockarr`.

</details>

### Configuration

dockarr reads these environment variables. Set them in `~/dockarr/deploy/.env` (git-ignored), then run `sudo docker compose -f ~/dockarr/deploy/compose.yaml up -d`.

| Variable | Default | Purpose |
|---|---|---|
| `DOCKARR_URL` | *(empty)* | The address you open dockarr at, for passkeys. Not needed when dockarr is on your domain through Traefik |
| `DOCKARR_TLS_CERT`, `DOCKARR_TLS_KEY` | *(empty)* | Certificate and key inside the container, e.g. `/config/tls/fullchain.pem`. With both, dockarr serves HTTPS |
| `DOCKARR_SECURE_COOKIES` | `true` with HTTPS | Override the cookies' `Secure` flag |
| `DOCKARR_HOME` | `/opt/dockarr` | The data folder on the host |
| `DOCKARR_IMAGE` | `dockarr:local` | The image to run. The installer sets it to a release, `ghcr.io/empus/dockarr:vX.Y.Z`. `dockarr:local` is a source build |
| `DOCKARR_DEPLOY_DIR` | *(empty)* | The host's `deploy/` folder, so dockarr can update itself. The installer sets it |
| `DOCKARR_BUILD` | *(empty)* | `1` makes the installer build from source on upgrades |
| `DOCKARR_ADDR` | `:8484` | The listen address inside the container |
| `DOCKARR_CONFIG_DIR` | `/config` | The data folder inside the container |
| `DOCKARR_HOST_DIR` | from `DOCKARR_HOME` | The data folder as the Docker host sees it, for the stack's bind mounts |
| `DOCKARR_DATABASE_URL` | *(empty)* | Empty uses SQLite in the data folder. PostgreSQL isn't supported yet |
| `DOCKER_HOST` | the Docker socket | Use another Docker daemon |

### What's in /opt/dockarr

| Path | Contents |
|---|---|
| `dockarr.db` | Accounts, passkeys and settings, with secrets encrypted |
| `secret.key` | The key for those secrets. **Back it up with the database**, or saved secrets must be entered again |
| `stack/compose.yaml` | The media stack as last applied, a normal compose project |
| `stack/secrets/<app>.env` | Each app's secret environment variables, readable by root only |
| `appdata/<app>/` | Each app's configuration and database, owned by PUID:PGID. Includes the configs dockarr writes for Traefik, Recyclarr, qbit_manage and gluetun |
| `appdata/traefik/acme.json` | Traefik's Let's Encrypt certificate. Keep it, as Let's Encrypt limits how often you can get a new one |
| `backups/` | The daily backups ([Backups](management.md#backups)) |
| `tls/` | Your own certificate, if you use one |

The media share and the scratch disk are host paths, `/data` and `/scratch` by default. dockarr won't deploy apps that use them until they exist (and the share is mounted), so Docker never creates them empty on the system disk.

### After a reboot

Everything comes back on its own:

- **Docker** starts at boot (on a Mac, the login item opens Docker Desktop).
- **dockarr and every app** restart with `restart: unless-stopped` (on a Mac, the login item starts dockarr).
- **The NAS share** is in `/etc/fstab`, and dockarr adds a systemd drop-in so Docker starts after it's mounted. On a Mac, a launch daemon, `io.dockarr.media-share`, mounts it.
- **The scratch disk and a local media disk** come from your own `/etc/fstab` entries.

The Media share step's **Mounted again after a reboot** check confirms this. To test it, reboot and open dockarr: the Overview should show every app running.

## Uninstall

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash -s -- --uninstall
```

This stops dockarr and removes its container (or, on a Mac, its login item). Your media, dockarr's data and the media stack are left alone. To remove the rest by hand:

- **The media stack:** `cd /opt/dockarr/stack && sudo docker compose down` (on a Mac, `~/dockarr-data/stack`). This removes its containers, not app data or media.
- **dockarr's data:** `sudo rm -rf /opt/dockarr` (on a Mac, `~/dockarr-data`).
- **The NAS mount on Linux:** its `/etc/fstab` entry (marked `# Media share, added by dockarr`), `/etc/systemd/system/docker.service.d/dockarr-media-share.conf` and, for an SMB share, its login in `/etc/dockarr/`.
- **The NAS mount on a Mac:** `sudo launchctl bootout system/io.dockarr.media-share && sudo rm /Library/LaunchDaemons/io.dockarr.media-share.plist`. For an SMB share, also its password: `sudo security delete-generic-password -s io.dockarr.media-share /Library/Keychains/System.keychain`.

dockarr never touches containers it didn't create.
