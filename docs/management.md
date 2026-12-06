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

## Setup

**Setup** (`g w`) walks through preparing the host, the VPN download path and the apps. The Overview page shows a reminder until every step is done. Each step:

1. explains what it does,
2. shows the settings it needs (saving them re-runs the checks),
3. runs its checks against the real host and lists each result (green ok, amber warning, red failure),
4. offers actions that fix what the checks find. The button for an action that would fix a failure is highlighted.

**Continue** (`n`) is enabled once a step has no failed checks. Warnings don't block it. **Run checks** (`c`) works on any step, at any time, so setup also works as a health check later.

| Step | What you do | What dockarr checks or does |
|---|---|---|
| **1 Host** | Nothing | Docker and Compose versions, CPU, memory, free space where Docker keeps images, whether another program already uses a port the stack needs, and the clock |
| **2 Scratch disk** | Mount a fast disk on the host (see [installation](installation.md#scratch-disk)) and enter its path. Set when downloads pause and resume | That the folder exists and is a separate disk, its size, and a write test as the stack user. **Prepare folder** (`p`) creates `incomplete/` if it doesn't exist |
| **3 Media share** | Enter the NAS address, then use **Find exports** to pick the export (it shows the IPs each one allows; NFS has no password). Set the folder names for torrents, TV, movies and usenet, and the TV and movie download categories, if yours differ from the defaults (`torrents`, `tv`, `movies`, `usenet`; categories `tv` and `movies`, inside the torrents folder). Also the recycle bin folder (`recycle`) and how many days deleted media stays in it (30) | **Mount and add to fstab** (on a Mac, **Mount**, into `/Volumes`) installs the NFS client if needed, test-mounts, backs up `/etc/fstab`, adds the share and mounts it. Then it lists which folders exist and whether the stack can write to them, and tests writing, reading, **hardlinks**, ownership and free space. **Create folders** (`p`) adds only the missing ones. On a Mac, **Mount** also makes macOS mount the share at startup; **Mount at startup** (`u`) does that for a share you mounted yourself |
| **4 VPN** | Paste your ProtonVPN WireGuard private key, and optionally countries | **Connect** (`d`) deploys gluetun and waits for the tunnel and a forwarded port. A live status line shows the tunnel, exit IP, location and forwarded port, refreshed every 5 seconds; when it changes, the checks run again by themselves. Checks: tunnel up, exit IP and country, no leak of your own IP, forwarded port. dockarr pins the server the VPN connects to (shown as *Pinned server*), so your exit IP stays the same across restarts, and moves to another only when it keeps failing; **Switch server** (`s`) moves now. **Test kill switch** (`k`) briefly stops the tunnel and confirms nothing gets out |
| **5 qBittorrent** | Choose the **app login**, one username and password for the web UIs of qBittorrent, Sonarr, Radarr, Prowlarr and Bazarr, and the download limit | **Deploy and configure** (`d`) starts qBittorrent inside the VPN and sets its folders, queue, login and listen port, and creates the TV and movie categories, each saving into its folder. **Sync port** (`y`) sets the forwarded port again, on the VPN's interface. It's offered when they differ, or when qBittorrent is bound to `lo`, which gluetun does while its tunnel is down and leaves qBittorrent unable to reach peers or trackers. dockarr also syncs it by itself after anything it does that restarts gluetun or qBittorrent. The check fails if qBittorrent's login isn't the current app login, e.g. after you change the password; **Deploy and configure** sets it again |
| **6 Apps** | The app login, if you didn't set it in step 5 (it's the same setting). Optionally an OpenSubtitles.com login for Bazarr; run **Deploy and connect** again after adding it | **Deploy and connect** (`d`) deploys Sonarr, Radarr, Prowlarr, Bazarr, FlareSolverr and Unpackerr (applying pending changes, starting stopped ones), then connects them; see [App wiring](#app-wiring). Its checks try each app's login and its own connection tests, and pass on the app's health warnings, one per line |
| **7 Indexers** | Add the private trackers and Usenet indexers you have accounts with: **Add indexer** (`a`), choose *Torrent trackers* or *Usenet indexers (NZB)*, search Prowlarr's list, fill in what it asks for (usually a username and password, an API key, or a cookie), then **Add and test**. Usenet indexers are Prowlarr's Newznab sites (NZBgeek, DrunkenSlug…); *Another Newznab indexer* takes any other site's address and API key. **Edit** changes an indexer's settings (saved passwords and keys aren't shown: leave them empty to keep them), and **Remove** deletes it after you confirm | Prowlarr signs in to the tracker to test it before adding it, then syncs it to Sonarr and Radarr straight away, so the checks go green without a manual sync; a wrong login shows the site's own reply, e.g. *Invalid passkey/username!*. A pass key or API key isn't your password: copy it from your account on the site. Check the values before adding: every try signs in to the site, and trackers lock you out after a few failed logins (FileList for an hour). A tracker behind Cloudflare is sent through FlareSolverr and tried again. **Test** on each indexer has Prowlarr test it now. Every add, edit and removal syncs to Sonarr and Radarr (a removed indexer disappears from them too). The checks list the indexers and any Prowlarr has seen failing, warn about a Usenet indexer while SABnzbd is off (or a tracker while qBittorrent is off), and whether Sonarr and Radarr have received them; if one hasn't, **Sync now** (`s`) is offered as its fix |

**One setup task at a time.** While one runs (checks, mounting, connecting, the kill switch test), a banner at the top of the setup page says what it's doing and for how long; **Show output** opens its live output. Other setup actions wait until it finishes. Connecting and the kill switch test show gluetun's own log as they wait.

**Your existing files are safe.** If the share already has a library, dockarr uses its folders as they are, including different capitalisation (`Movies/` for `movies`). Folders it doesn't use, like `downloads/` or `music/`, are never touched. It only creates folders that are missing, and never changes the owner or permissions of, moves, or deletes anything it didn't create. If an existing folder isn't writable by the stack's user, the check says so: set PUID/PGID to match the folder's owner, or change permissions on the NAS.

Steps 5 and 6 link to each app's own web UI. Sign in to any of them with the app login.

### App wiring

dockarr sets up the apps so they work together without configuring them by hand. It does this in step 6 and again after every **Apply** that touches an app, so a changed setting (a new password, a renamed folder) reaches every app.

| App | What dockarr sets |
|---|---|
| **Sonarr, Radarr** | The app login. The library folder (`tv`, `movies`) as root folder. qBittorrent as download client, with the TV or movie category. A recycle bin (`/data/recycle`, emptied after 30 days), so deleted or replaced files can be recovered. Hardlinks instead of copies. Permission changes and empty-folder clean-up off, so existing files keep their owner and permissions |
| **Prowlarr** | The app login. Sonarr and Radarr as apps, with full sync: indexers you add in Prowlarr appear in both. FlareSolverr as a proxy for indexers you tag `flaresolverr` |
| **Bazarr** | The app login. Connections to Sonarr and Radarr. English subtitles: English turned on, an *English* language profile, used by default for new series and movies, and subtitle sources that need no account (subtitles inside the media file, Gestdown and TVsubtitles for TV, YIFY Subtitles for movies), plus OpenSubtitles.com when you give it a login. Languages, profiles and sources you add yourself are kept, and so are your own default profiles |
| **Unpackerr** | Sonarr's and Radarr's addresses, keys and download folder, through its environment |

- **The one thing left to you is choosing indexers,** in step 7. Your tracker logins go straight to Prowlarr; dockarr doesn't store them. Trackers that sign in with a captcha must be added in Prowlarr itself.
- Each app gets an API key that dockarr generates (in its settings on the [Stack](#stack) page). It's fixed in the app's environment, so the apps and dockarr always agree on it.
- dockarr adds or updates only the things in the table, and leaves the rest of each app's settings alone. It never deletes anything in an app. Changing one of these settings inside the app works until the next wiring pass sets it back; change it in dockarr instead.
- Adding a root folder doesn't touch the files in it. Bringing an existing library into Sonarr or Radarr (*Library Import*) is up to you, and with renaming off (the default) it leaves file names as they are.
- Wiring skips apps that aren't running. A failure (for example the media share not mounted) is shown in the task output and in step 6's checks, and the apply itself still counts as done.

## Overview

The landing page shows:

- **Headline:** "All systems nominal", or how many apps need attention (unhealthy, restarting, or dead), or "Docker is unreachable".
- **Headline numbers:** running containers; the apps' CPU and memory, as a share of what Docker has (on a Mac, Docker Desktop's VM, which has only part of the machine); the whole machine's CPU and memory, everything running on it included; and the apps' network-in rate. CPU is always a percentage of all cores, so it never goes above 100%. `docker stats` counts each core as 100%, so its numbers are higher by the number of cores.
- **Self-heal:** what dockarr repaired by itself in the last while, and anything it couldn't fix (red), with how often each happened. See [Self-heal](#self-heal).
- **Services:** a tile per container with a status light, CPU sparkline, CPU and memory. Click a tile, or select it with `j`/`k` and press `↵`, to open its detail page. The ↗ icon in a tile's corner opens the app's own web UI in a new tab.

Stats refresh every 3 seconds over a live stream. The container list refreshes every 5 seconds.

## Self-heal

Every minute dockarr repairs what commonly breaks a running stack after a VPN blip or a restart. It only acts once it has confirmed the cause is gone, and the Overview lists what it did.

| What | When | What dockarr does |
|---|---|---|
| VPN server | The VPN connects and no server is pinned | Pins that server, so the exit IP stays the same across restarts |
| | The pinned server has had no tunnel or forwarded port for 5 minutes, left gluetun's list, or isn't in your countries any more | Moves to another port-forwarding server: in your countries, or else the same country, the same city first. At most once every 15 minutes, never while this machine itself is offline, and never back to a server that failed in the last day |
| qBittorrent's network | It's attached to a gluetun that was replaced or restarted | Recreates it on gluetun's network |
| qBittorrent's port | It's on `lo` or a port other than the forwarded one | Sets the VPN's interface and port |
| Stalled torrents | A torrent has no working tracker | Asks its trackers again: at once after the VPN recovers, otherwise at most every 30 minutes |
| Sonarr and Radarr | qBittorrent is on backoff ("unavailable due to failures") but answers | Tests it, which clears the backoff (at most every 10 minutes) |
| | A Prowlarr indexer is on backoff, but Prowlarr has it working | Tests it (at most hourly) |
| Prowlarr | A tracker is on backoff | Tests it at most every 6 hours. If it fails to sign in, dockarr stops testing it, because more failed logins could lock the account, and shows it in red: check its login in Setup → Indexers |

A test that fails makes Sonarr, Radarr and Prowlarr wait longer before trying again, which is why dockarr tests only when the dependency works. Self-heal never applies stack changes. When it moves the VPN, gluetun switches live and the new server is written into `compose.yaml`, so a restart keeps it. While dockarr is stopped the stack keeps running; it just isn't repaired. It pauses while a setup task runs.

## Apps

- **Apps** lists every container with status, CPU, memory, image and published ports. The ↗ icon next to an app's name opens its own web UI in a new tab.
- Press `/` to filter by name or image, and `Esc` to clear the filter.

Selecting an app opens its detail page:

| Tab | Contents |
|---|---|
| **Logs** (`1`) | The last 500 lines, then new lines as they arrive. Filter text with highlighted matches, level chips (info, warn, error, debug), follow (`f`), wrap (`w`), and download. Scrolling up pauses follow. |
| **Info** (`2`) | Networks, published ports, restart policy, and mounts |

- The **Resources** panel shows live CPU and memory graphs, with memory against its limit.
- **Wide** (`x`) on the logs gives them the full window width and moves the side panels below them. Press it again, or **Narrow**, to go back. The choice is remembered in this browser.
- **Open ↗** (`o`) opens the app's own web UI in a new tab, on the host port set for it on the Stack page (qBittorrent's is published by gluetun). The link always uses `http://`, since the apps don't serve HTTPS.

### App actions

| Button | Key | What it does |
|---|---|---|
| **Start** / **Stop** | `s` | Starts a stopped container, or stops a running one (after you confirm). dockarr won't stop itself. |
| **Restart** | `r` | Restarts the container after you confirm. |
| **Update** | `u` | Stack apps only. Pulls the pinned image and recreates the container, showing the output live. |

Start, stop and restart work on any container. qBittorrent runs inside gluetun's network, which Docker ties to one gluetun container. So restarting or starting gluetun recreates gluetun and qBittorrent together, and if qBittorrent won't start because gluetun was replaced, dockarr recreates it so it joins the current gluetun. Update is only shown for apps in the `dockarr-stack` project, because dockarr owns their definition. A stack app you stop stays stopped, even across reboots (`restart: unless-stopped`), until you start it or apply the stack.

## Stack

**Stack** (`g t`) is where you choose which apps make up your media stack and how they are set up. dockarr writes the result as a normal compose project, `dockarr-stack`, in `/opt/dockarr/stack/` on the host.

### Choosing and configuring apps

- A menu on the left groups the apps by role (VPN, download clients, indexers, library, subtitles, requests, remote access, monitoring, automation), with how many of each are on, and a mark where changes are pending or something needs fixing. `.` and `,` move to the next and previous group. On a phone the menu is a row of tabs.
- Each row shows whether the app is deployed, its image and version, and any pending change.
- The switch on each row turns an app on or off. SABnzbd and the Cloudflare tunnel are off by default; everything else is on.
- **Settings** on a row opens that app's settings, including its published ports. Fields marked *required* must be filled before the app can be applied (for example gluetun's WireGuard private key).
- Secret fields (keys, tokens, passwords) are never shown again after saving. They show *saved*; type a new value to replace one, or **Clear** to remove it. Some secrets, such as Recyclarr's API key, are generated for you.
- **Shared settings** apply to every app: PUID and PGID (the owner of app data and media files), time zone, and the host paths of the media share (`/data`) and scratch disk (`/scratch`).

Changes are saved as you make them, but **nothing happens to running containers until you apply**.

### Review and apply

- The header shows how many changes are pending. **Review & apply** (`a`) shows each change (add, update, remove, or secrets only), anything that needs fixing first, and the exact `compose.yaml` diff. Secret values are never shown in the diff.
- **Apply all** applies every pending change. An app's own **Apply** button applies just that app, plus any app it depends on that isn't deployed yet (applying qBittorrent also deploys gluetun).
- The output of `docker compose` streams into a dialog. You can close it; the apply carries on. When the apply touches Sonarr, Radarr, Prowlarr, Bazarr, qBittorrent or FlareSolverr, dockarr then [wires the apps](#app-wiring) again, in the same output.
- Compose only recreates containers whose definition changed, so applying one app doesn't restart the others. The exception is qBittorrent: applying or updating gluetun includes it, because it must follow gluetun's network.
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
| `g o` / `g w` / `g a` / `g t` / `g s` | Go to Overview / Setup / Apps / Stack / Settings |
| `j` `k` (or `↓` `↑`) | Move through tiles and lists |
| `↵` | Open the focused item |
| `1`–`9` | Focus a numbered panel (on app pages, `1`/`2` switch tabs) |
| `/` | Focus the page's filter box |
| `s` / `r` / `u` | On an app page: start or stop, restart, update |
| `a` | On the Stack page: review and apply changes |
| `.` / `,` | On the Stack page: next / previous group of apps |
| `x` | On an app's logs: full width or back |
| `c` / `n` | On a setup step: run checks / continue |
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

On narrow screens, the sidebar becomes a bottom tab bar (Overview, Setup, Apps, Stack, Settings, Search), and tiles and tables reflow to fit. Everything available on desktop works on mobile.

## Lost the admin password

If you have a passkey, sign in with it. Otherwise, until account management arrives, reset dockarr by deleting its database. **This removes all dockarr settings and accounts**; your containers are unaffected.

```sh
docker stop dockarr
sudo rm /opt/dockarr/dockarr.db*
docker start dockarr
```

The next visit shows the first-run account setup again.
