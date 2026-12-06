# Installation

## Host requirements

dockarr is built for a **dedicated Linux VM**. Use a full VM on Proxmox rather than an LXC container: Docker plus NFS mounts inside unprivileged LXC containers is fragile.

| Resource | Recommended | Notes |
|---|---|---|
| OS | Debian 13 or Ubuntu 24.04 LTS | Any Linux with Docker Engine 24+ and Compose v2 |
| vCPU | 4 | Unpacking, qBittorrent, and FlareSolverr's headless Chrome are the heavy parts |
| RAM | 8 GB (6 GB minimum) | |
| Disk 1 — system | 48–64 GB | OS, images, app databases, local backups |
| Disk 2 — scratch | 100–150 GB on NVMe | In-progress downloads only (used from Phase 3) |
| Network | VirtIO NIC on the same LAN as the NAS | 2.5 GbE if available |

**Proxmox settings for the scratch disk:** `discard=on`, `ssd=1`, `iothread=1`, and `backup=0` (leave it out of vzdump backups).

## Install Docker

Follow Docker's official guide for your distribution: <https://docs.docker.com/engine/install/>. Then check:

```sh
docker version
docker compose version
```

## Install dockarr

dockarr doesn't publish a prebuilt image yet, so build it from source on the host:

```sh
sudo mkdir -p /opt/dockarr
git clone https://github.com/empus/dockarr.git ~/dockarr && cd ~/dockarr
docker compose -f deploy/compose.yaml up -d --build
```

This starts one container, `dockarr`, which:

- listens on port **8484**
- mounts the Docker socket, so it can see and manage containers
- stores its data in **`/opt/dockarr`** on the host (mounted at `/config`)

Open `http://<vm-ip>:8484`. On first visit you create the **admin account**: a username and a password of at least 10 characters.

dockarr runs as its own compose project, `dockarr`. The media stack it deploys later is a separate project (`dockarr-stack`), so installing, updating or removing dockarr never stops your media apps.

> **Keep the admin UI on your LAN or VPN.** Anyone who controls dockarr controls Docker on the host. Never expose port 8484 to the internet or through the Cloudflare Tunnel. Reach it remotely through your own VPN (Twingate, Tailscale, WireGuard…).

## Configuration

Settings come from environment variables on the `dockarr` service. Put them in `deploy/.env` next to the compose file, and compose picks them up (that file is git-ignored).

| Variable | Default | Purpose |
|---|---|---|
| `DOCKARR_ADDR` | `:8484` | Listen address inside the container |
| `DOCKARR_CONFIG_DIR` | `/config` | Where `dockarr.db` (and later the generated stack) lives |
| `DOCKARR_URL` | *(empty)* | The address you open dockarr at, e.g. `https://dockarr.home.example.com`. Required for passkeys |
| `DOCKARR_TLS_CERT` / `DOCKARR_TLS_KEY` | *(empty)* | PEM certificate and key paths inside the container (e.g. `/config/tls/fullchain.pem`). When both are set, dockarr serves HTTPS on `DOCKARR_ADDR` |
| `DOCKARR_SECURE_COOKIES` | `true` with HTTPS, else `false` | Override the cookie `Secure` flag |
| `DOCKARR_DATABASE_URL` | *(empty)* | Leave empty to use SQLite in `DOCKARR_CONFIG_DIR`. PostgreSQL is planned but not supported yet |
| `DOCKER_HOST` | Docker socket | Talk to a different Docker daemon |
| `DOCKARR_HOME` (compose only) | `/opt/dockarr` | Host folder mounted at `/config` |

## HTTPS and passkeys

Passkeys (Touch ID, Face ID, Windows Hello, phone or security key) need dockarr on an **HTTPS address with a host name**. Browsers refuse WebAuthn over plain HTTP and on bare IP addresses. Passwords work either way.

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
4. Run `docker compose -f deploy/compose.yaml up -d`, open the URL, then go to **Settings → Passkeys → Add passkey**.

> Changing `DOCKARR_URL` to a different host name makes existing passkeys stop working, because each passkey is bound to its host. Remove them and add them again.

## Upgrade

```sh
cd ~/dockarr && git pull
docker compose -f deploy/compose.yaml up -d --build
```

Your data in `/opt/dockarr` is kept, and the database is migrated automatically on start. Only the `dockarr` container is replaced. The media stack is a separate compose project and keeps running throughout. If the new version would change how the stack is defined, dockarr shows the change for you to apply; it never applies it on its own. See [architecture](architecture.md#updating-dockarr-without-disrupting-the-stack).

## Uninstall

```sh
cd ~/dockarr && docker compose -f deploy/compose.yaml down
sudo rm -rf /opt/dockarr   # deletes dockarr's database and settings
```

Containers that dockarr didn't create are never touched.
