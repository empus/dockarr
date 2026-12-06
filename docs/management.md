# Management

How to use dockarr day to day. Features land phase by phase; this page covers what exists today.

## Signing in

- The first visit asks you to create the admin account. After that you sign in with it.
- Sessions last 30 days per browser. **Sign out** is in Settings and in the command palette.
- After 5 failed sign-ins (password or passkey) from the same IP, that IP is locked out for 15 minutes.
- With passkeys set up, choose **Sign in with a passkey**. No username is needed.

## Passkeys

Passkeys let you sign in with Touch ID, Face ID, Windows Hello, your phone or a security key instead of typing a password. They need dockarr on an HTTPS address ([setup](installation.md#https-and-passkeys)).

- **Add:** Settings → Passkeys, give it a name (for example "MacBook" or "iPhone"), then choose **Add passkey** and confirm on your device. Add one for each device you use. Passkeys stored in iCloud Keychain or Google Password Manager sync to your other devices automatically.
- **View:** each passkey shows when it was added and when it was last used.
- **Remove:** choose **Remove** and confirm. Do this for a lost or retired device. Your password and other passkeys keep working.

## Overview

The landing page shows:

- **Headline:** "All systems nominal", or how many apps need attention (unhealthy, restarting, or dead), or "Docker is unreachable".
- **Headline numbers:** running containers, total CPU, memory, and network-in rate across all containers.
- **Services:** a tile per container with a status light, CPU sparkline, CPU and memory. Click a tile, or select it with `j`/`k` and press `↵`, to open its detail page.

Stats refresh every 3 seconds over a live stream. The container list refreshes every 5 seconds.

## Apps

- **Apps** lists every container with status, CPU, memory, image and published ports.
- Press `/` to filter by name or image, and `Esc` to clear the filter.

Selecting an app opens its detail page:

| Tab | Contents |
|---|---|
| **Logs** (`1`) | The last 500 lines, then new lines as they arrive. Filter text with highlighted matches, level chips (info, warn, error, debug), follow (`f`), wrap (`w`), and download. Scrolling up pauses follow. |
| **Info** (`2`) | Networks, published ports, restart policy, and mounts |

- The **Resources** panel shows live CPU (with a sparkline) and memory against its limit.
- **Open ↗** (`o`) opens the app's own web UI on its first published port.

### App actions

| Button | Key | What it does |
|---|---|---|
| **Start** / **Stop** | `s` | Starts a stopped container, or stops a running one (after you confirm). dockarr won't stop itself. |
| **Restart** | `r` | Restarts the container after you confirm. |
| **Update** | `u` | Stack apps only. Pulls the pinned image and recreates the container, showing the output live. |

Start, stop and restart work on any container. Update is only shown for apps in the `dockarr-stack` project, because dockarr owns their definition. A stack app you stop stays stopped, even across reboots (`restart: unless-stopped`), until you start it or apply the stack.

## Stack

**Stack** (`g t`) is where you choose which apps make up your media stack and how they are set up. dockarr writes the result as a normal compose project, `dockarr-stack`, in `/opt/dockarr/stack/` on the host.

### Choosing and configuring apps

- Apps are grouped by role (VPN, download clients, indexers, library, subtitles, requests, remote access, monitoring, automation). Each row shows whether it is deployed, its image and version, and any pending change.
- The switch on each row turns an app on or off. SABnzbd and the Cloudflare tunnel are off by default; everything else is on.
- **Settings** on a row opens that app's settings, including its published ports. Fields marked *required* must be filled before the app can be applied (for example gluetun's WireGuard private key).
- Secret fields (keys, tokens, passwords) are never shown again after saving. They show *saved*; type a new value to replace one, or **Clear** to remove it. Some secrets, such as Recyclarr's API key, are generated for you.
- **Shared settings** apply to every app: PUID and PGID (the owner of app data and media files), time zone, and the host paths of the media share (`/data`) and scratch disk (`/scratch`).

Changes are saved as you make them, but **nothing happens to running containers until you apply**.

### Review and apply

- The header shows how many changes are pending. **Review & apply** (`a`) shows each change (add, update, remove, or secrets only), anything that needs fixing first, and the exact `compose.yaml` diff. Secret values are never shown in the diff.
- **Apply all** applies every pending change. An app's own **Apply** button applies just that app, plus any app it depends on that isn't deployed yet (applying qBittorrent also deploys gluetun).
- The output of `docker compose` streams into a dialog. You can close it; the apply carries on.
- Compose only recreates containers whose definition changed, so applying one app doesn't restart the others.
- Turning an app off and applying stops and removes its container. Its app data in `/opt/dockarr/appdata/<app>` is kept.
- If an apply fails, the previous files are restored and the change stays pending, so you can fix it and try again.
- Only one apply runs at a time.

### Editing the stack by hand

`/opt/dockarr/stack/compose.yaml` is readable and works with plain `docker compose` from that folder (for example `docker compose ps` or `docker compose logs sonarr`). dockarr overwrites it on the next apply, so make lasting changes through dockarr. Secrets are in `stack/secrets/<app>.env`, readable only by root.

## Keyboard shortcuts

Press `?` anywhere to see the shortcuts active on the current screen. Every shortcut has a clickable equivalent.

| Keys | Action |
|---|---|
| `⌘K` / `Ctrl K` | Command palette: jump to any app or page, change preferences, sign out |
| `g o` / `g a` / `g t` / `g s` | Go to Overview / Apps / Stack / Settings |
| `j` `k` (or `↓` `↑`) | Move through tiles and lists |
| `↵` | Open the focused item |
| `1`–`9` | Focus a numbered panel (on app pages, `1`/`2` switch tabs) |
| `/` | Focus the page's filter box |
| `s` / `r` / `u` | On an app page: start or stop, restart, update |
| `a` | On the Stack page: review and apply changes |
| `[` | Collapse or expand the sidebar |
| `?` | Show all shortcuts |
| `Esc` | Close a dialog or clear a filter |

## Settings

- **Density:** *Comfortable* or *Compact*. Compact tightens spacing and type so more fits on screen.
- **Sidebar:** expanded, or icons only.
- **Account:** shows who is signed in, with a sign-out button.
- **Passkeys:** see [Passkeys](#passkeys).

Appearance settings are saved per browser.

## On a phone

On narrow screens, the sidebar becomes a bottom tab bar (Overview, Apps, Stack, Settings, Search), and tiles and tables reflow to fit. Everything available on desktop works on mobile.

## Lost the admin password

If you have a passkey, sign in with it. Otherwise, until account management arrives, reset dockarr by deleting its database. **This removes all dockarr settings and accounts**; your containers are unaffected.

```sh
docker stop dockarr
sudo rm /opt/dockarr/dockarr.db*
docker start dockarr
```

The next visit shows the first-run account setup again.
