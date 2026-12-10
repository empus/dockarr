# Installation

dockarr runs on a **Linux machine with Docker**, ideally a dedicated VM, or on a **Mac with Docker Desktop** for trying it out. One script installs it on either, along with everything it needs.

Your media can live **on a NAS** (dockarr mounts its NFS share) or **on this machine** (a local disk or folder, used as it is with nothing mounted). You choose in Settings → Media share.

## Requirements

Use a full VM on Proxmox rather than an LXC container: Docker plus NFS mounts inside unprivileged LXC containers is fragile.

| Resource | Recommended | Notes |
|---|---|---|
| OS | Debian 13 or Ubuntu 24.04 LTS | The installer supports Debian, Ubuntu and their derivatives. Other distributions work with Docker Engine 24+ and Compose v2 installed first |
| vCPU | 4 | Unpacking, qBittorrent, and FlareSolverr's headless Chrome are the heavy parts |
| RAM | 8 GB (6 GB minimum) | |
| Disk 1 — system | 48–64 GB | OS, images, app databases, local backups |
| Disk 2 — scratch | 100–150 GB on NVMe | Downloads in progress only ([scratch disk](#scratch-disk)) |
| Network | On the same LAN as the NAS, if you use one | 2.5 GbE if available. With a domain, Traefik needs ports 80 and 443; Plex in the stack uses 32400 on the host's network. Live TV, when on, uses 8000 (Tunarr), 9191 (Dispatcharr), and 1935, 8554 and 8888 (MediaMTX) |

**Proxmox settings for the scratch disk:** `discard=on`, `ssd=1`, `iothread=1`, and `backup=0` (leave it out of vzdump backups).

On a Mac: macOS 14 or later, Apple silicon or Intel, with an administrator account.

## Install

### Linux

As a user with `sudo` (or as root):

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

The installer shows its plan (what it will install or change, where the data goes) and asks once, `Continue? [Y/n]`. If it needs `sudo`, it asks for your password once, up front. Then it:

1. installs `git` and `curl` if missing, and **Docker Engine with the Compose plugin** from Docker's own apt repository (Debian, Ubuntu and derivatives);
2. **enables Docker at boot** (`systemctl enable --now docker`);
3. clones dockarr into `~/dockarr` and checks out the newest release (`vX.Y.Z` tag). It needs the source for `deploy/compose.yaml`;
4. **downloads the image** of that release, `ghcr.io/empus/dockarr:vX.Y.Z`, for this machine's chip (amd64 or arm64, such as a Raspberry Pi 4 or 5), and starts the `dockarr` container, with its data in **`/opt/dockarr`**;
5. prints a summary: the address, the one-time **setup code**, the data folder, and how to see the logs, upgrade and uninstall.

Open `http://<vm-ip>:8484` and create the **admin account**: the setup code, a username, and a password of at least 8 characters. dockarr listens on port **8484**, mounts the Docker socket so it can manage containers, and keeps its data in `/opt/dockarr` (mounted at `/config`).

**Image or source build.** The installer writes the image to `~/dockarr/deploy/.env` as `DOCKARR_IMAGE=ghcr.io/empus/dockarr:vX.Y.Z`, then runs `docker compose pull dockarr` and `up -d --no-build`. It builds the image from source on the machine instead (a few minutes) when:

- you pass **`--build`**;
- `--ref` names a **branch**, or there's no release yet, since images exist only for releases;
- the **download fails**, for example when there's no image for this chip or the package isn't public yet. It says why on screen, then builds.

`--build` and a failed download are remembered (`DOCKARR_BUILD=1` in `deploy/.env`), so running the installer again to upgrade builds again. Passing `--ref vX.Y.Z` without `--build` goes back to the image.

**A specific version:** `--ref vX.Y.Z` installs that release, newer or older than the one running. Use it to go back to a previous version. Database migrations only move forward, so if the newer version changed dockarr's database, the older one won't start on it: restore a copy of `/opt/dockarr` from before the upgrade.

**Options:** `--data DIR` (data folder, saved in `~/dockarr/deploy/.env`), `--dir DIR` (source folder), `--ref REF` (a version, `vX.Y.Z`, or a branch), `--build` (build from source), `--yes` (no questions), `--verbose` (show every command's output), `--uninstall`. Pass them after `bash -s --`, e.g. `curl -fsSL …/install.sh | bash -s -- --data /srv/dockarr`. Run `install.sh --help` for the list.

**Progress and the log.** Each step shows a spinner with its latest line of output, then a tick and how long it took. Everything the commands print goes to a log, `~/.local/state/dockarr/install.log` (on a Mac, `~/Library/Logs/dockarr/install.log`), whose path the plan shows. `--verbose` also prints it all on screen. If a step fails, the installer shows the last lines of the log and a hint (no internet, low disk space, Docker not running). Piped into a file, or with `NO_COLOR` set, it prints plain lines instead.

**Without the installer:** install Docker ([docs.docker.com/engine/install](https://docs.docker.com/engine/install/)) and git, run `sudo systemctl enable --now docker`, then:

```sh
git clone https://github.com/empus/dockarr.git ~/dockarr && cd ~/dockarr
git checkout vX.Y.Z   # the release you want
printf 'DOCKARR_IMAGE=ghcr.io/empus/dockarr:vX.Y.Z\nDOCKARR_DEPLOY_DIR=%s\n' "$PWD/deploy" >deploy/.env
sudo docker compose -f deploy/compose.yaml pull dockarr
sudo docker compose -f deploy/compose.yaml up -d --no-build
sudo cat /opt/dockarr/setup-code
```

To build from source instead, leave out `DOCKARR_IMAGE` and run `sudo docker compose -f deploy/compose.yaml up -d --build`.

dockarr runs as its own compose project, `dockarr`. The media stack it deploys is a separate project (`dockarr-stack`), so installing, updating or removing dockarr never stops your media apps.

### macOS

On a Mac, dockarr runs natively rather than in a container. In a container, its host checks and mounts would see Docker Desktop's Linux VM, not your Mac. As your own user (not with `sudo`):

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

The installer shows its plan and asks once, with the same progress, log and summary as on Linux. Then it:

1. installs **Homebrew** if missing, then `git`, **Go** and **Node** (24+) if missing;
2. installs and opens **Docker Desktop** (accept its terms the first time);
3. clones dockarr into `~/dockarr`, checks out the newest release and builds it (`make build`);
4. adds a **login item**, `~/Library/LaunchAgents/io.dockarr.dockarr.plist`, that starts Docker Desktop and then dockarr whenever you log in, and restarts dockarr if it stops;
5. prints the address and the **setup code**.

Open <http://localhost:8484>. dockarr keeps its data in `~/dockarr-data`, and logs to `~/dockarr-data/dockarr.log`. It finds Docker Desktop's socket and CLI on its own.

**Without the installer:** install Docker Desktop, Go and Node 24+, then:

```sh
git clone https://github.com/empus/dockarr.git ~/dockarr && cd ~/dockarr
make build
DOCKARR_CONFIG_DIR=$HOME/dockarr-data ./bin/dockarr
```

A few things work differently on a Mac:

- **Defaults:** the data share defaults to `/Volumes/media`, the scratch folder to `scratch/` in dockarr's data folder (`~/dockarr-data`) (**Prepare folder** creates it), and PUID/PGID to your Mac user. Settings you already saved keep their values.
- **Media share:** allow the Mac's IP for the share on the NAS, as for the VM. **Mount** mounts the NFS share at `/Volumes/<share name>`, makes that folder the data share, and adds a launch daemon (`/Library/LaunchDaemons/io.dockarr.media-share.plist`) that mounts it again at startup, retrying until the network is up. macOS asks for your password once: NAS NFS servers usually accept only privileged ports, which on a Mac need administrator rights. That's also why Finder's *Connect to Server* fails on them with error -5014. You can also mount it in Finder and set the data share to its `/Volumes/…` folder, including over SMB with your NAS username and password (`smb://<nas>/media`), which needs no IP allow list. Whether hardlinks work over SMB depends on the NAS; the wizard tests it. For an NFS share you mounted yourself, **Mount at startup** (`u`) adds the launch daemon. Nothing is written to `/etc/fstab`.
- **Share tests run on the Mac itself,** not in a container. Docker Desktop's file sharing keeps files open after they're deleted, so on NFS a removed test file would linger as `.nfs.*` until Docker Desktop restarts. The same can happen to files the stack deletes on the share. That's fine for trying dockarr out; it's one more reason to run the real stack on Linux.
- **Scratch disk:** any folder under `/Users` or `/Volumes`. Docker Desktop shares these with containers by default.
- **Ownership:** Docker Desktop maps file ownership itself, so dockarr doesn't `chown` the folders it creates.
- **Reaching the apps:** dockarr isn't in a container, so it can't join the stack's network. It calls the apps through their published ports on `localhost`.
- **Plex in the stack** uses the host's network. On a Mac, Docker's host network is Docker Desktop's VM, which your LAN can't reach, so dockarr publishes port 32400 instead. Plex then shows up in your Plex account named after that VM (`docker-desktop`).

A Linux VM remains the place for the real stack; the Mac is for trying dockarr out.

## First-time setup

After signing in, open **Settings**: its guided setup walks through every step ([details](management.md#settings)). Before you start, have these ready:

- **The scratch disk** mounted on the host (next section).
- **Where your media lives.** With media on this machine, have the disk mounted (in `/etc/fstab`, like the [scratch disk](#scratch-disk)) and choose **On this machine** in the Media share step. dockarr then uses the folder as it is, creates it if it's missing (its parent must exist), and skips everything about the NAS below. A disk of its own is best, so the library can't fill the system disk. If your own Plex runs on another machine, that machine needs to reach the folder (over SMB or NFS from this one); dockarr doesn't set that up, and the Plex step warns about it.
- **With media on a NAS: NFS turned on for the share**, with this VM's IP allowed. NFS has no username or password: the NAS lets each machine in by its IP. On a UniFi UNAS: UniFi Drive → Settings → Services → NFS, then on the shared drive (e.g. `media`) turn NFS on, choose a squash mode (*Collaborative / All Squash* is recommended) and add the VM's IP. In the wizard, **Find exports** lists the paths the NAS exports and the IPs each one allows. On a UNAS with NFS v4 on, the path is `/var/nfs/shared/<drive name>`. dockarr mounts it and adds it to `/etc/fstab` for you.
- **The folder names on that share**, if you already have some. By default dockarr uses `torrents/` for finished downloads, with `torrents/tv/` and `torrents/movies/` for qBittorrent's TV and movie categories, `tv/` and `movies/` for the library, and `usenet/` when SABnzbd is on, all at the top of the share. Change them on the setup page to match what you have, e.g. `media/TV Shows`. dockarr uses existing folders as they are, matching names case-insensitively, and leaves any other folders (`downloads/`, `music/`, `torrents/incomplete/`…) alone. Downloads in progress go to the scratch disk, not the share.
- **Optional, to monitor the NAS itself:** an API key. On a UniFi UNAS: UniFi OS (the UNAS's own address) → Settings → Control Plane → Integrations → **Create API key**. dockarr only reads with it: Drive's pools, disks and system data. It can't see the shares' contents, the users or the notifications. UniFi OS uses its own HTTPS certificate, so turn on **Skip certificate verification** in the step. Ubiquiti doesn't publish this API, so a UniFi Drive update could change it; dockarr then says it can't read the NAS rather than reporting a false problem. On TrueNAS (25.04 or later): create a user for dockarr with the **Read-Only Administrator** role, sign in as it, and create an API key (user menu → **API Keys**); enter the user's name and the key. Use an `https://` address: TrueNAS revokes a key sent without HTTPS. On Unraid (7.2 or later, or earlier with the Unraid Connect plugin): Settings → Management Access → **API Keys**, create a key with the **Viewer** role, which can only read. On Synology (DSM 7), which has no API keys: create a user for dockarr (Control Panel → User & Group), add it to the **administrators** group (DSM shows storage only to them), deny it every application but DSM, and leave two-step verification off for it, since dockarr can't answer a code. Enter its username and password, and the address with DSM's HTTPS port, like `https://192.168.1.20:5001`. dockarr reads it every 15 minutes, so the disks can sleep in between. A wrong password isn't tried again until you change it, since DSM's Auto Block blocks an IP after repeated failed sign-ins.
- **An app login:** a username (default `admin`) and password you'll use for the web UIs of qBittorrent, Sonarr, Radarr, Prowlarr and Bazarr. dockarr sets it in each of them.
- **Your VPN login.** dockarr connects through gluetun to ProtonVPN (the default), Private Internet Access, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe or IVPN, or to any WireGuard server of your own. For WireGuard (the default), have your provider's WireGuard config: its private key, and for most providers its address (and AirVPN's and Windscribe's preshared key). For OpenVPN, have the OpenVPN or service username and password from your provider's account, which is often not your login. With ProtonVPN, create the WireGuard config with **NAT-PMP (Port Forwarding)** on, for a P2P server (Proton account → Downloads → WireGuard configuration), and copy the `PrivateKey` value. The VPN step says what each provider needs and links to where to get it.
- **Your Plex account,** to sign in with on the Plex step. Your existing Plex server, if you have one, should be on and reachable on your network.
- **Optional, for SABnzbd:** your Usenet provider's server, username and password.
- **Optional, for names on your domain:** a domain on Cloudflare and an API token with Zone → DNS → Edit and Zone → Zone → Read for that domain. To publish Seerr on the internet, the token also needs Argo Tunnel (Legacy) → Edit (Cloudflare's current name for the tunnel permission, under *Cloudflare One / Zero Trust*), which Cloudflare offers only on account-owned tokens. The Domain step links to Cloudflare's token page with these filled in. Turn on Traefik in the first setup step; public access for Seerr is switched on in the Domain step.

### Scratch disk

dockarr doesn't format disks. Add the second disk in Proxmox (see [requirements](#requirements)), then on the VM:

```sh
lsblk                                    # find the new, empty disk, e.g. /dev/sdb
sudo mkfs.ext4 -L scratch /dev/sdb       # erases it
sudo mkdir -p /scratch
echo 'LABEL=scratch /scratch ext4 defaults,noatime,discard,nofail,x-systemd.before=docker.service 0 2' | sudo tee -a /etc/fstab
sudo systemctl daemon-reload
sudo mount /scratch
findmnt /scratch                         # shows the new disk on /scratch
```

`nofail` lets the VM boot if the disk is missing, and `x-systemd.before=docker.service` makes Docker wait for it, so downloads never land on the system disk. Leave out `discard` on a spinning disk. To keep a disk that's already formatted, skip `mkfs` and use `UUID=<uuid>` and its filesystem type from `lsblk -f` in the fstab line. If the Scratch disk step says the folder is on the system disk, the disk isn't mounted there.

The Scratch disk step then creates `incomplete/` and hands it to the stack's user.

## After a reboot

Everything comes back on its own:

| | Linux | macOS |
|---|---|---|
| Docker | Enabled at boot by the installer | Started by dockarr's login item |
| dockarr | `restart: unless-stopped` | The login item (`io.dockarr.dockarr`), after you log in |
| The media stack | `restart: unless-stopped` on every app | The same, once Docker Desktop is up |
| NAS share | `/etc/fstab` entry (`_netdev,nofail`), and Docker waits for it at boot | Launch daemon `io.dockarr.media-share`, retrying until the network is up |
| Media on a local disk | Your `/etc/fstab` entry; with `nofail`, Docker waits for it too (see below) | macOS mounts it when it's connected |
| Scratch disk | Your `/etc/fstab` entry ([above](#scratch-disk)) | A folder on the Mac |

On Linux, **Mount** in the Media share step adds the share to `/etc/fstab` and a drop-in (`/etc/systemd/system/docker.service.d/dockarr-media-share.conf`) that starts Docker after the share is mounted, so the apps never see an empty folder. If the NAS is down at boot, Docker still starts once the mount gives up. The step's **Mounted again after a reboot** check confirms both, and **Mount at startup** (`u`) adds the drop-in for a share mounted before dockarr did this. With media on this machine, the same check looks at the disk that holds the data folder: on the system disk there's nothing to wait for; on its own disk it should be in `/etc/fstab`, and with `nofail` the same fix makes Docker wait for it.

To check, reboot and open dockarr: the Overview should show every app running, and Settings → Media share should pass its checks.

## What's in /opt/dockarr

| Path | Contents |
|---|---|
| `dockarr.db` | Accounts, passkeys and stack settings (secrets inside are encrypted) |
| `secret.key` | The key that encrypts secret settings. **Back it up with the database**: without it, saved secrets can't be read and must be entered again |
| `stack/compose.yaml` | The media stack as last applied, a normal compose project you can inspect with `docker compose` |
| `stack/secrets/<app>.env` | Secret environment variables for each app, readable by root only |
| `appdata/gluetun/auth/config.toml` | gluetun control server access (written by dockarr) |
| `appdata/traefik/dynamic/dockarr.yml` | Traefik's routes: each app's name on your domain (written by dockarr) |
| `appdata/traefik/acme.json` | Traefik's Let's Encrypt certificate and account. Keep it: getting the certificate again too often runs into Let's Encrypt's limits |
| `appdata/recyclarr/recyclarr.yml`, `appdata/qbit_manage/config.yml` | Their configs (written by dockarr) |
| `appdata/<app>/` | Each app's own configuration and database, owned by PUID:PGID |
| `tls/` | Optional HTTPS certificate (see below) |

The data folder (the NAS share or a local folder) and the scratch disk are host paths, `/data` and `/scratch` by default. Change them in **Settings → Media share** and **Settings → Scratch disk** if yours differ. dockarr refuses to deploy apps that use them until they exist (and, with media on a NAS, until the share is mounted), so Docker never creates them empty on the system disk.

> **Keep the admin UI on your LAN or VPN.** Anyone who controls dockarr controls Docker on the host. Never expose port 8484 to the internet or through the Cloudflare Tunnel. Reach it remotely through your own VPN (Twingate, Tailscale, WireGuard…).

## Configuration

Settings come from environment variables on the `dockarr` service. Put them in `deploy/.env` next to the compose file, and compose picks them up (that file is git-ignored).

| Variable | Default | Purpose |
|---|---|---|
| `DOCKARR_ADDR` | `:8484` | Listen address inside the container |
| `DOCKARR_CONFIG_DIR` | `/config` | Where `dockarr.db`, `secret.key`, the generated stack and app data live |
| `DOCKARR_HOST_DIR` | `DOCKARR_CONFIG_DIR` | The same folder as the Docker host sees it (absolute). The stack's bind mounts use it. `deploy/compose.yaml` sets it from `DOCKARR_HOME` |
| `DOCKARR_URL` | *(empty)* | The address you open dockarr at, e.g. `https://dockarr.home.example.com`. Required for passkeys |
| `DOCKARR_TLS_CERT` / `DOCKARR_TLS_KEY` | *(empty)* | PEM certificate and key paths inside the container (e.g. `/config/tls/fullchain.pem`). When both are set, dockarr serves HTTPS on `DOCKARR_ADDR` |
| `DOCKARR_SECURE_COOKIES` | `true` with HTTPS, else `false` | Override the cookie `Secure` flag |
| `DOCKARR_DATABASE_URL` | *(empty)* | Leave empty to use SQLite in `DOCKARR_CONFIG_DIR`. PostgreSQL is planned but not supported yet |
| `DOCKER_HOST` | Docker socket | Talk to a different Docker daemon |
| `DOCKARR_HOME` (compose only) | `/opt/dockarr` | Host folder mounted at `/config` |
| `DOCKARR_IMAGE` | `dockarr:local` | The image to run, e.g. `ghcr.io/empus/dockarr:v0.1.0`; `dockarr:local` is a source build. The installer sets it, and compose passes it into the container too |
| `DOCKARR_DEPLOY_DIR` | *(empty)* | The host's `deploy/` folder, so dockarr can update itself from the Apps page. The installer sets it |
| `DOCKARR_BUILD` (installer only) | *(empty)* | `1` makes the installer build from source on upgrades (set by `--build` or a failed download) |

## HTTPS and passkeys

Passkeys (Touch ID, Face ID, Windows Hello, phone or security key) need dockarr on an **HTTPS address with a host name**. Browsers refuse WebAuthn over plain HTTP and on bare IP addresses. Passwords work either way.

**The easy way: your domain.** If you set up a domain in Settings → Domain, dockarr is already at `https://dockarr.<your domain>` on your network, through Traefik, with a Let's Encrypt certificate. Set `DOCKARR_URL=https://dockarr.example.com` (and `DOCKARR_SECURE_COOKIES=true`) in `deploy/.env`, run `sudo docker compose -f deploy/compose.yaml up -d` in `~/dockarr`, open that address, then add a passkey. The name points to a private address, so it isn't reachable from the internet, and the tunnel never publishes it. Behind Traefik, dockarr sees every request as coming from Traefik, so login throttling counts all browsers together.

**Or with dockarr's own certificate:**

1. **Pick a name** that resolves to the VM on your LAN, e.g. `dockarr.home.labrix.io`. Add a local DNS record on your router, Pi-hole or UniFi gateway. If you use Twingate, add it as a resource. Don't publish it on public DNS pointing at the internet, and never route it through the Cloudflare tunnel.
2. **Get a certificate** for that name. The easiest way for a LAN-only host is a Let's Encrypt **DNS-01** challenge with a Cloudflare API token, which needs no open ports. For example, with certbot and its Cloudflare plugin:

   ```sh
   sudo certbot certonly --dns-cloudflare --dns-cloudflare-credentials ~/.cloudflare.ini \
     -d dockarr.home.labrix.io
   sudo mkdir -p /opt/dockarr/tls
   sudo cp -L /etc/letsencrypt/live/dockarr.home.labrix.io/{fullchain,privkey}.pem /opt/dockarr/tls/
   ```

   Repeat the copy and restart dockarr after each renewal (a certbot deploy hook can do both). Restarting dockarr doesn't affect the media stack. Built-in certificate automation is planned.
3. **Configure dockarr** in `deploy/.env`:

   ```sh
   DOCKARR_URL=https://dockarr.home.labrix.io:8484
   DOCKARR_TLS_CERT=/config/tls/fullchain.pem
   DOCKARR_TLS_KEY=/config/tls/privkey.pem
   ```

   To use the standard HTTPS port instead, change the port mapping in `deploy/compose.yaml` to `"443:8484"` and drop `:8484` from the URL. The URL must match exactly what you type in the browser, including the port.
4. Run `sudo docker compose -f deploy/compose.yaml up -d`, open the URL, then go to **Settings → Passkeys → Add passkey**.

> Changing `DOCKARR_URL` to a different host name makes existing passkeys stop working, because each passkey is bound to its host. Remove them and add them again.

## Upgrade

Run the installer again. It fetches the newest release, downloads its image (or rebuilds dockarr, if it was built from source) and restarts only dockarr. The summary shows the version change, such as `v0.1.0 → v0.2.0`:

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash
```

On a Linux install from the release images, **Update dockarr…** on the Apps page does the same without a terminal ([management](management.md)).

Your data is kept, and the database is migrated automatically on start. The media stack is a separate compose project and keeps running throughout. If the new version would change how the stack is defined, dockarr shows the change for you to apply; it never applies it on its own. See [architecture](architecture.md#updating-dockarr-without-disrupting-the-stack).

Without the installer, on Linux: `cd ~/dockarr && git fetch --tags && git checkout vX.Y.Z`, set `DOCKARR_IMAGE=ghcr.io/empus/dockarr:vX.Y.Z` in `deploy/.env`, then `sudo docker compose -f deploy/compose.yaml pull dockarr` and `sudo docker compose -f deploy/compose.yaml up -d --no-build` (for a source build, `up -d --build`). On a Mac: check out the release, `make build`, then `launchctl kickstart -k gui/$(id -u)/io.dockarr.dockarr`.

## Uninstall

```sh
curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash -s -- --uninstall
```

This stops dockarr and removes its container (Linux) or login item (macOS). It leaves the media stack, your data and media alone, and prints what's left to remove by hand:

- **The media stack** (stops and deletes its containers, not app data or media): `cd /opt/dockarr/stack && sudo docker compose down` (on a Mac, `~/dockarr-data/stack`).
- **dockarr's data** (database, settings, stack files and app data): `sudo rm -rf /opt/dockarr` (on a Mac, `~/dockarr-data`).
- **The NAS mount on Linux:** its `/etc/fstab` entry (marked `# Media share, added by dockarr`) and `/etc/systemd/system/docker.service.d/dockarr-media-share.conf`.
- **The NAS mount on a Mac:** `sudo launchctl bootout system/io.dockarr.media-share && sudo rm /Library/LaunchDaemons/io.dockarr.media-share.plist`.

Containers that dockarr didn't create are never touched.
