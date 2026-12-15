# Reference

The details behind [Management](management.md): what each Settings step does, how dockarr connects the apps, the quality profiles, self-heal and the Stack page. Every action's keyboard shortcut is shown on its button or tooltip.

## Settings steps

| Step | What you enter | What dockarr checks or does |
|---|---|---|
| **1 Services** | The services you want (changeable later on the Stack page) | That you picked Sonarr or Radarr, and qBittorrent or SABnzbd |
| **2 Host** | Time zone, **the app login** (one username and password dockarr sets in the apps' web UIs), and when CPU and memory show as busy (80% amber, 95% red) | Docker and Compose versions, CPU, memory, free space, ports already in use (**Use free ports** moves the stack's to the next free ones), container names other containers already have (**Rename ours** renames the stack's, e.g. to `dockarr-plex`; dockarr never touches the other container), the clock |
| **3 Scratch disk** | A fast disk's path ([installation](installation.md#scratch-disk)), and when downloads pause and resume | That it's a separate disk, its size, a write test as the stack user in each folder. **Prepare folder** creates `incomplete/`, and `usenet/` with SABnzbd on, if missing |
| **4 Media share** | Where media lives (a NAS or this machine), the share, its folders, optional NAS monitoring. See [Media share](#media-share) | Mount, folders, write, read, **hardlink**, ownership and free space. **Create folders** adds only missing ones |
| **5 VPN** | Provider (ProtonVPN by default; PIA, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe, IVPN, or a custom WireGuard server), connection (WireGuard or OpenVPN), its login, optional locations, and which apps use it | **Connect** deploys gluetun and waits for the tunnel (and a forwarded port with ProtonVPN and PIA). Checks the exit IP, leaks and the forwarded port. **Test kill switch** briefly stops the tunnel and confirms nothing gets out. **Switch server** moves now (see [Self-heal](#self-heal)) |
| **6 qBittorrent** | Downloads at once, whether it goes through the VPN, and without it, the port for incoming peers (6881) | **Deploy and configure** sets folders, queue, login and port, and creates the TV and movie categories. **Sync port** puts the forwarded port back on the VPN's interface; dockarr also does this itself after restarting gluetun or qBittorrent |
| **7 Usenet** | With SABnzbd on: your news server and login | **Deploy and connect** creates `usenet/` on the scratch disk if missing, adds the server over SSL, sets folders (and checks SABnzbd kept them: it changes the download folder only when nothing is queued or unpacking, so [self-heal](#self-heal) moves it once they've finished) and categories, and adds SABnzbd to Sonarr and Radarr |
| **8 Apps** | Subtitle languages (Bazarr), [quality profile](#quality-profile), [seeding limits](#seeding-limits), replacing stalled downloads | **Deploy and connect** deploys and [connects](#app-wiring) the apps; **Connect apps** only connects the running ones again, putting back settings changed in the apps (the fix a failed app check offers). Checks each app's login, connections and health warnings, and offers to move shows and movies on other profiles |
| **9 Indexers** | Your private trackers, Usenet indexers and, if you like, public trackers, from Prowlarr's list, or your own Newznab or Torznab site | Prowlarr tests each before adding it and syncs it to Sonarr and Radarr. Shows the site's own error, e.g. *Invalid passkey/username!*. **Sync now** if they haven't received it |
| **10 Plex** | **Sign in with Plex**, then one of your servers or *a new Plex Media Server in the stack*. A Plex container on this machine that isn't the stack's is pointed out, with its server marked *this machine* | **Set up Plex** finds or starts the server, adds *TV Shows* and *Movies* libraries (read-only), starts Tautulli, and makes Sonarr and Radarr tell Plex to rescan |
| **11 Live TV** | With Tunarr, Dispatcharr or MediaMTX on: a streaming password and stream names | **Deploy and connect** sets them up and adds them to Plex ([Live TV](#live-tv)). **Register in Plex** does it again, or turns on new channels |
| **12 Domain** | With Traefik or the tunnel on: your Cloudflare domain and token. See [Domain](#domain) | DNS records, HTTPS through Traefik, and optionally Seerr through the Cloudflare tunnel |
| **13 Requests** | With Seerr on: nothing | **Set up Seerr** signs it in with your Plex account (its admin), connects Plex, Sonarr and Radarr, and sets its public address. Your Plex users sign in with their own accounts |
| **14 Notifications** | A Discord webhook, Pushover keys, or both | Checks them without sending anything. **Send a test**. With Seerr on, **Send Seerr's requests here**. See [Notifications](#notifications). Below them, each [IRC bot](#irc-bots)'s state |
| **15 Backups** | Daily or not, the hour, how many to keep, a copy on the share | **Back up now** ([Backups](management.md#backups)). Checks the schedule, the latest backup and the share copy. **Finish setup** opens the Overview |

- **Steps for services you turned off are skipped.** Turning a service on brings its step back. Steps link to each app's web UI; sign in to any with the app login.
- **One setup task runs at a time.** A banner shows what's running, with **Show output**; other actions wait.
- **Which apps use the VPN.** qBittorrent goes through it by default; SABnzbd doesn't (Usenet over SSL doesn't show your IP to peers). A routed app shares gluetun's network, so the kill switch covers it, and it can't be applied while gluetun is off. Turning qBittorrent's switch off asks first, and it's flagged *no VPN* while off. Inside the VPN, SABnzbd's web UI moves to port 8085; its host port stays. Without the VPN, qBittorrent's port for incoming peers (6881 by default, changeable) is published on this machine, TCP and UDP, and set as its listen port; forward it on your router to this machine. With the VPN, the VPN's forwarded port is used instead and nothing is published. If another program uses the port, the Host step and every apply name the next free one.

## Media share

- **On this machine:** dockarr uses the folder as it is and mounts nothing. It warns when it's the system disk; **Create folders** makes it if its parent exists.
- **On a NAS over NFS** (the default, and the safe choice: hardlinks always work): enter the NAS address, **Find exports**, pick one. **Mount and add to fstab** installs the NFS client if needed, test-mounts, backs up `/etc/fstab`, adds the share and mounts it. On a UniFi UNAS, set the share's NFS squash mode to *Collaborative / All Squash*.
- **Over SMB:** save a NAS user's login (the password is sealed and never shown again) and the share's name. The login goes in a root-only file under `/etc/dockarr/`; fstab names that file, never the password. SMB can't store Linux owners, so every file shows as PUID:PGID, and hardlinks depend on the NAS. If the hardlink check fails, use NFS.
- **To use another share** or switch protocols, stop the stack, unmount the old one and remove its lines (`# Media share, added by dockarr` and the entry below it) from `/etc/fstab` yourself. dockarr never unmounts a share or edits an existing entry.
- **Folders:** torrents, TV, movies and usenet folders, the download categories, and the recycle bin (`recycle`, emptied after 30 days), if yours differ from the defaults.
- **A NAS or disk that stores every file as its own user** (squashing, like a UNAS, or exFAT): **Run as that owner** runs the stack as that user.
- **Alerts:** when the share is getting full (85%, then 95%; see [Storage](management.md#storage)) and when a disk is too hot. On TrueNAS and Unraid, **Pass on the NAS's own alerts**.
- **On a Mac,** **Mount** puts the share in `/Volumes/<share>` and mounts it again at startup. macOS asks for your password once, because NAS NFS servers usually accept only privileged ports (also why Finder's *Connect to Server* fails with error -5014). Over SMB the password goes in the System keychain.

**Your existing files are safe.** dockarr uses your folders as they are, in any capitalisation (`Movies/` for `movies`), and ignores folders it doesn't use. It only creates what's missing, and never changes the owner or permissions of, moves, or deletes anything it didn't create. If a folder isn't writable by the stack's user, the check says so: set PUID/PGID to its owner, or change permissions on the NAS.

### NAS monitoring

Optional, and read-only: dockarr reads pools, disks and system data, never the shares' contents or users. Choose your NAS, its address and credentials, and turn on **Skip certificate verification** for a NAS's own certificate.

- **UniFi UNAS:** UniFi OS → Settings → Control Plane → Integrations → **Create API key**. Ubiquiti doesn't publish this API; if an update changes it, dockarr says it can't read the NAS rather than reporting a false problem.
- **TrueNAS** (25.04 or later): a user with the **Read-Only Administrator** role, and an API key created as it (user menu → **API Keys**). Enter both, with an `https://` address: TrueNAS revokes a key sent without HTTPS.
- **Unraid** (7.2 or later, or earlier with Unraid Connect): Settings → Management Access → **API Keys**, with the **Viewer** role.
- **Synology** (DSM 7) has no API keys: a user in **administrators** (only they see storage), denied every application but DSM, without two-step verification, and the address with DSM's HTTPS port (`https://192.168.1.20:5001`). Read every 15 minutes so disks can sleep. A wrong password isn't retried until you change it, so DSM's Auto Block doesn't block dockarr.

## Domain

Enter your Cloudflare domain, then an API token. **Create the token in Cloudflare** opens Cloudflare's page with the permissions filled in; choose the zone yourself. The token needs **Zone → DNS → Edit** and **Zone → Zone → Read**. Publishing Seerr also needs **Argo Tunnel (Legacy) → Edit** (under *Cloudflare One / Zero Trust*), which only account-owned tokens offer; a **User token** sets up the names on your network only. The token is stored encrypted, and Traefik uses it for the certificate.

- **Names on your network:** **Set up names** creates a record for each app's name (its *Subdomain*, e.g. `sonarr.example.com`) pointing at this server's LAN IP, and starts Traefik with one wildcard Let's Encrypt certificate.
- **Public access to Seerr (optional):** **Publish Seerr on the internet**, then **Set up public access** creates or reuses the tunnel (**Tunnel name**, `dockarr` by default; a second dockarr in the same account needs its own), points Seerr's names at it and starts cloudflared. Seerr stays published until **Stop public access**.
- Both remove dockarr's own records for names no app uses any more ([Names and DNS](#names-and-dns)).
- **Changing the domain:** either button then also connects the apps again, so Seerr's address and its links to Sonarr and Radarr move to the new names. If that fails, **Stack → Connect apps** tries again.
- **dockarr by name:** dockarr is also at `https://dockarr.example.com` (empty its subdomain to turn this off), where passkeys work ([installation](installation.md#https-and-passkeys)).

**DNS records you made yourself are safe.** dockarr marks its records *managed by dockarr* and changes only those. A name with someone else's record is *in the way* and left alone, unless you tick it and choose **Replace records**: after a confirmation listing every change, dockarr replaces that name's `A`, `AAAA` and `CNAME` records (others, like `TXT` and `MX`, stay), and the output keeps the old values.

**The names only work on your network,** since they point at a private address. Routers with DNS rebinding protection drop such answers; the check spots it. Allow your domain in the router (`rebind-domain-ok=/example.com/` in dnsmasq or OpenWrt, a *private-domain* in pfSense), or add local DNS records. Only Seerr is reachable from the internet; the tunnel answers 404 for any other name.

## App wiring

dockarr connects the apps so you don't configure them by hand: in the Apps, Usenet, Plex and Live TV steps, and after every **Apply** that touches an app, so a changed setting reaches every app.

| App | What dockarr sets |
|---|---|
| **Sonarr, Radarr** | The app login, the library folder, qBittorrent (and SABnzbd) as download clients, a recycle bin, hardlinks instead of copies, permission changes and empty-folder clean-up off, renaming of new imports (the app's **Rename** setting), and a Plex connection |
| **Prowlarr** | The app login, Sonarr and Radarr with full sync, FlareSolverr for indexers tagged `flaresolverr` |
| **Bazarr** | The app login, Sonarr and Radarr, your **Subtitle languages** and a default profile named after them (e.g. *English + Spanish*), and free subtitle sources, plus OpenSubtitles.com with a login. Languages, profiles and sources you add are kept |
| **SABnzbd** | Your server over SSL, `/scratch/usenet` for downloads in progress, the share's usenet folder for finished ones |
| **Unpackerr** | Sonarr's and Radarr's addresses and keys. It keeps archives, which may still be seeding |
| **Recyclarr** | The [quality profile](#quality-profile) and sizes, and optional [4K and anime profiles](#4k-and-anime-profiles), every wiring pass and nightly. Never deletes formats or profiles |
| **qbit_manage** | Tags and your [seeding limits](#seeding-limits). Every clean-up, recycle and move feature is off, so it never deletes or moves anything |
| **Cleanuparr** | Its login, Sonarr, Radarr and qBittorrent. Its cleaners stay off, except **Replace stalled downloads** |
| **Tautulli** | Your Plex server, the app login, and an API key for [Statistics](management.md#statistics) |
| **Seerr** | Set up in step 13; afterwards each pass keeps its Plex server, Sonarr, Radarr and public address current. It never turns back on libraries you turned off |

- **Indexers are left to you** (step 9). Tracker logins go straight to Prowlarr; dockarr doesn't store them. Captcha trackers must be added in Prowlarr.
- **dockarr only adds or updates what's in the table, and never deletes anything in an app.** A change made inside the app is set back on the next pass; change it in dockarr.
- Adding a root folder doesn't touch its files; importing an existing library (*Library Import*) is up to you. Wiring skips apps that aren't running, and a failure shows in the output and step 8's checks without failing the apply.
- **Settings with no compose change** (folders, categories, the recycle bin, SABnzbd's server, subtitles, qBittorrent's download limit, **Rename**) show **Connect apps** on the Stack page, which sends them without restarting anything. qBittorrent's login and folders change only with **Deploy and configure**.

## Seeding limits

qbit_manage's **Seeding limits** decide how long Sonarr's and Radarr's torrents seed; other categories are never touched. Changes reach it with **Connect apps**, which first shows the change to `config.yml` as a diff.

| Preset | Private torrents | Public torrents |
|---|---|---|
| **Seed until you remove them** (default) | No limit | No limit |
| **Balanced** | At least 14 days, then stop at ratio 2 or 30 days | Stop at ratio 1 or 7 days |
| **Light** | Stop at 14 days | Stop at ratio 1 or 2 days |

- Fourteen days meets most private trackers' hit-and-run rules. At a limit qBittorrent **stops** the torrent; nothing is deleted, and with hardlinks a finished torrent takes no extra space.
- **Tracker overrides** give one tracker (matched by its announce address, e.g. `torrentleech.org`; `|` separates alternatives) its own minimum time, ratio and maximum time, ahead of the preset.
- **Replace stalled downloads** (Cleanuparr, off by default): a download with no progress for an hour is removed through Sonarr or Radarr, which blocklist it and search again. Private torrents stay in qBittorrent.

## Quality profile

Recyclarr's **Quality profile** picks the 1080p profile Sonarr, Radarr and Seerr use. Neither allows CAMs, telesyncs, screeners, Remux, 4K or disc images.

| Profile | What it gets |
|---|---|
| **Compact 1080p** (default) | Small files (movies about 2–6 GB, episodes about 1 GB): 1080p WEB and Bluray, or 720p when that's all there is, x265 preferred, TRaSH's unwanted formats blocked. Movies upgrade once, WEB to Bluray; then upgrades stop |
| **TRaSH Guides 1080p** | TRaSH's *WEB-1080p* and *HD Bluray + WEB*: bigger x264 encodes, often 10–20 GB a movie |

- **File sizes** (Compact): **Largest movie** in GB for a 2-hour film (6), **Largest episode** in GB per hour (2). They apply to every profile in the app.
- **Changing the profile or sizes** is a pending change on the Stack page. The old profile stays in the apps, no longer updated.
- **Existing titles** keep their profile. Step 8 counts those on another one and offers to move them. Moving changes no files: the app upgrades them as better releases appear (**Wanted → Cutoff Unmet**), and replaced files go to the recycle bin.

### 4K and anime profiles

**4K profile** and **Anime profiles** (both off) add TRaSH profiles next to the 1080p one: *WEB-2160p* (Sonarr) and *UHD Bluray + WEB* (Radarr), and *[Anime] Remux-1080p* in both. New titles still get the 1080p profile; you move titles yourself.

- **One file per title:** there's no second 4K Sonarr or Radarr, so a title on the 4K profile has its 1080p file replaced once a 4K release arrives.
- **In Seerr,** choose the 4K profile in a request's advanced options (admins, and users with *Advanced Requests*). Seerr's **Request 4K** stays off: with the same Sonarr or Radarr as its 4K server, Seerr would show every title as available in 4K.
- **Anime series** from Seerr get the anime profile while it's on. For movies, pick it in the request's advanced options or in Radarr.
- **Sizes** are per quality, shared by all profiles: Compact's **Largest episode** caps anime episodes too. **Turning one off** leaves its profile and titles in place, no longer updated.

## Live TV

Tunarr, Dispatcharr and MediaMTX are off by default (**All of Live TV** turns all three on). Plex shows their channels under Live TV, wherever Plex runs. **Live TV in Plex needs Plex Pass.**

- **Tunarr** makes 24/7 channels from your library. dockarr adds Plex as its source, has it read files straight from the share (read-only), turns on the share's TV and Movies libraries, and adds a CPU-friendly transcode profile, *720p for CPUs (dockarr)*, for new channels. You make channels in Tunarr.
- **Dispatcharr** brings in IPTV channels and guides. dockarr creates its admin with the app login and limits it to your network. Add M3U playlists, Xtream Codes logins or XMLTV guides under **Your channels**; logins go straight to Dispatcharr, and dockarr never stores or shows them. **Route through the VPN** is off by default; some providers block VPN addresses.
- **MediaMTX** receives live video from OBS (`rtmp://<this server>:1935`) or cameras (RTSP on 8554). Each name under **Live streams** becomes a Dispatcharr channel from 900. Publishing needs the streaming password, which dockarr keeps encrypted and never shows; anyone on your network can watch. Don't restream paid services.
- dockarr adds each tuner to Plex at this server's LAN address with its guide, and new channels are turned on within a minute by [self-heal](#self-heal). **dockarr never removes a tuner from Plex**: removing one in use can hang Plex's Live TV. If the LAN address changes, remove the old tuner in Plex yourself.

## Self-heal

Every minute dockarr repairs what commonly breaks after a VPN blip or a restart, only once it has confirmed the cause is gone, lists what it did on the Overview, and keeps it in the [event log](management.md#events).

| What | When | dockarr |
|---|---|---|
| VPN server | Connected with nothing pinned, or the pinned server failing for 5 minutes or outside your locations | Pins the server, so your exit IP stays the same; moves a failing one (same city, then country or region) at most every 15 minutes, never while offline, never back to one that failed in the last day |
| Apps' network | qBittorrent or SABnzbd lost gluetun's network | Recreates it on the current gluetun |
| qBittorrent's port | Not the forwarded port on the VPN's interface | Sets it |
| Stalled torrents | No working tracker | Re-announces: at once after the VPN recovers, else every 30 minutes |
| Sonarr, Radarr | A working qBittorrent, SABnzbd or indexer is on backoff | Tests it, which clears the backoff |
| Download clients | After the Apps step is done, qBittorrent or SABnzbd is missing from Sonarr or Radarr (it was down while the apps were connected, or was removed there) and is answering | Adds it back, at most every 10 minutes. To stop it, turn that client off in the stack |
| Prowlarr | A tracker is on backoff | Tests it every 6 hours; stops after a failed sign-in, so the account isn't locked |
| Imports that already happened | A finished download Sonarr or Radarr keeps trying to import, though it finds nothing to import (its folder is gone) and every episode (or the film) it was for is in the library: usually one it moved into the library while restarting | Takes it off that app's queue, so it stops logging errors. Nothing is blocklisted or searched for, and the download client and its files are left alone. If the same download comes back (the app found it again after restarting), dockarr clears it again and tells you, as a problem that stays open until you dismiss it on the Events page, to delete it from SABnzbd's history or qBittorrent |
| SABnzbd paused for space | SABnzbd paused its whole queue itself ("Too little diskspace") in the last 12 hours and wasn't running since. It never resumes by itself | Resumes it once its download folder has 5 GB more free than SABnzbd's own limit (Settings → Folders → Minimum free space), at most once an hour; until then tells you why it's paused |
| SABnzbd's download folder | Not `/scratch/usenet`, because jobs were queued when the Usenet step set it (SABnzbd changes it only with nothing queued or unpacking) | Points it at `/scratch/usenet` within a minute of nothing being queued or unpacking (no files are moved), tried at most once an hour |
| Live TV | A new channel with guide data | Turns it on in Plex; channels you turned off stay off |
| Requests not in Plex | An approved Seerr request that Sonarr or Radarr already has on disk, but Plex doesn't show (usually a film or show that was on the share before it was requested, so it was never imported) | Asks Plex to scan just that folder, checked every 5 minutes and at most every 6 hours per folder |
| Scratch disk | At the pause level (85%) | Pauses unfinished downloads; below 70% resumes exactly those |
| Share writes | Writing an empty test file takes over 30 seconds, twice in a row (checked every 5 minutes, then every minute after a failure); or, at once, the NAS share isn't mounted (after a reboot with the NAS down, the apps would write to the system disk), is read-only, or answers "stale file handle" | Pauses unfinished downloads, says what's wrong and how to fix it (usually **Mount** in Settings → Media share), checks every minute and resumes once a write works, even after dockarr restarts |
| Apps that started before the share | Once the share is mounted, an app that sees a different disk at `/data` (it started before the mount, so it writes to the folder underneath) | Restarts it, at most hourly per app |
| System disk | The disk holding dockarr's data (apps' data, backups) or Docker's images past 85% full, or under 3 GB free; read every 10 minutes, every minute while past it | Removes old versions of the apps' images, at most hourly. If it's still past 85%, tells you what uses the space (images, backups) and how to free it, and again when it's below. Backups and updates check for room first and stop with that message instead of filling it |
| Apps that stopped answering | A running web app that answered before doesn't answer for 15 minutes (asked every 5) | Restarts it, at most every 6 hours; if that doesn't help, tells you, and again when it answers. An app dockarr never got an answer from is left alone, and so is one routed through a VPN that is down |
| Apps that didn't start | Docker couldn't start an app that's on (a port taken, a folder it couldn't mount), for 2 minutes; an app stopped without an error, or by a backup, doesn't count | Tells you Docker's reason and starts it again, at most hourly, saying when that worked |
| Media share, NAS, apps' health | Share at 85% or 95%; a NAS pool or disk problem; an app unhealthy or restarting for 2 minutes | Only [tells you](#notifications), and again when it's over |
| Apps' own health checks | Every 5 minutes: Sonarr, Radarr and Prowlarr's health page (not Allowed Hosts or in-app updates, which dockarr leaves off on purpose) and SABnzbd's warnings from the last hour | Only records them in the event log, open until the app stops reporting them; an error is also [sent](#notifications) |

A failed test makes Sonarr, Radarr and Prowlarr back off longer, which is why dockarr tests only what works. Self-heal never deletes anything and never applies stack changes; a moved VPN server is written into `compose.yaml` so a restart keeps it. It pauses while a setup task runs (except a backup, during which it leaves the app being backed up alone), and while dockarr is stopped the stack keeps running unrepaired. How each repair works is in [architecture](architecture.md#self-heal).

## Notifications

dockarr sends to Discord, Pushover or both: problems self-heal can't fix, unhealthy apps and the VPN going down, the share filling, NAS problems, downloads held for [import](management.md#downloads), failed backups, new versions, and when each is over. When three alerts in a row can't be delivered (a deleted webhook, a revoked key), that's kept open in the [event log](management.md#events), linked to Settings → Notifications, until one is. Each problem is sent once while it lasts; on Discord and Pushover it ends with a link to the Events page (with a domain set), where each open problem links to its fix. **Also tell me what dockarr fixes by itself** adds repairs (quiet on Pushover). With Seerr on, its new, failed and automatically approved requests go to the same places, and so do requests that are ready to watch unless you turn off **Tell me when a request is ready to watch**; other request types you change in Seerr are kept. The webhook and keys are encrypted and never shown again, and the webhook must be Discord's. [IRC Bots](#irc-bots) can post the same alerts, chosen per channel.

## IRC Bots

Optional bots that join your IRC channels, post dockarr's alerts there and answer commands. They run inside dockarr: stopping or updating dockarr takes them off IRC (they send QUIT) and the stack keeps running. Set them up on the **IRC Bots** page ([management](management.md#irc-bots)); a bot needs [Seerr](#settings-steps) set up first.

### Networks

| Network | Login | Users are recognised by |
|---|---|---|
| Libera.Chat | SASL, or NickServ | Their account (full IRCv3 account tracking) |
| OFTC | NickServ, or a client certificate (CertFP); no SASL | Their registered nick, from WHOIS |
| Undernet | X, or Login on Connect in the server password (`+x! user pass`); no TLS | Their X username |
| QuakeNet | Q; no TLS | Their Q account |
| EFnet | None; no services | Host masks only |
| IRCnet | SASL (still in testing) | Mostly host masks |
| Rizon | SASL, or NickServ | Their registered nick, from WHOIS |
| DALnet | NickServ; no SASL | Their registered nick, from WHOIS |

**Other network** takes any server. A bot can have several servers and moves to the next when one fails, backing off from 5 seconds to 5 minutes (30 minutes to 6 hours when banned). TLS certificates are verified; for a self-signed one, give its SHA-256 fingerprint. On-connect commands, invite and unban commands can use `{nick}`, `{user}` and `{password}` (the services password).

### Connecting

- **Directly:** from this machine's address, or its own VPN if the host has one.
- **Through the VPN:** through Gluetun's HTTP proxy, turned on with Gluetun's **Proxy for IRC Bots** setting, in Settings or in the bot's own settings, and applied with Gluetun. The bot looks the proxy up on every try, so it connects once the proxy is applied, and until then the status and log say why it can't. The proxy is on the stack's network only, never published, with a password dockarr generates; on a Mac, where dockarr runs outside Docker, it reaches the proxy from inside Gluetun's container. When the VPN reconnects, so do the bots. Some networks (Libera.Chat) refuse VPN addresses without SASL.
- **A SOCKS5 proxy** of your own.

### Users and roles

Each bot has its own users: the same person can have different accounts on different networks. A user is matched by their services account (or, on networks without account names, their registered nick); a host mask is weaker and never counts above operator.

| Role | May |
|---|---|
| anyone | `help` and `version`, plus any read-only user commands you open to everyone |
| user | Status, health, downloads, storage, search, requests, upcoming, recent |
| operator | Also approve and decline requests, restart apps, run the self-heal checks, see the VPN and streams, and voice, kick, invite and set topics |
| admin | Also op, ban, make the bot speak, reconnect it, and manage users below admin |
| owner | Everything. Owners are added only on the IRC Bots page |

Every user is linked to a Seerr user, and their requests are made as that Seerr user, with its permissions, auto-approval and limits. If the Seerr user is deleted, the bot refuses their requests and the IRC Bots page asks you to link another.

### Commands

The command character is `!` unless you change it (per bot or per channel). In a channel, `dockarr: status` works too; in a private message, the character is optional. Mistyped commands get a suggestion, and a command that needs more says how to use it.

| Command | Who | What it does |
|---|---|---|
| `help [command]` | anyone | What you can ask, or how to use one command |
| `version` | anyone | dockarr's version, build and uptime |
| `whoami` | anyone | Who the bot thinks you are, your role and Seerr user |
| `more` | anyone | The next page of the last long reply |
| `status` (st) | user | A summary of the stack: apps, downloads, storage, VPN |
| `health [app\|all]` (h) | user | Apps with problems, every app, or one app |
| `downloads [list [state]\|find <pattern>\|show <id>] [key:value…]` (dl) | user | A summary of the downloads; list, search (with * and ?) or show them |
| `storage` | user | How full the share and scratch disk are, and the NAS's health |
| `search <title> [year] \| tmdb:<id> \| tvdb:<id> \| imdb:<id>` | user | Find a film or show to request or watch, what's in Plex first |
| `watch <number from search\|movie\|tv> [title] [year]` (play, plex) | user | A link to play a film or show in Plex |
| `request <number from search\|movie\|tv> [title] [seasons]` (req) | user | Request a film, or a show's seasons (s1, 1-3, s1,3,5, all, latest), as your Seerr user |
| `requests [mine\|pending\|find <pattern>]` | user | Recent requests, yours, the pending ones, or a search |
| `upcoming [days]` | user | Episodes airing soon |
| `recent` | user | What was added to Plex lately |
| `approve <request id>` | operator | Approve a pending request |
| `decline <request id>` | operator | Decline a pending request |
| `vpn` | operator | Whether the VPN is up and its port forwarded (never its address) |
| `streams` | operator | Who's watching what on Plex |
| `restart <app>` | operator | Restart one of the stack's apps |
| `recheck` | operator | Run the self-heal checks now |
| `voice [#channel] [nick]` | operator | Give voice |
| `devoice [#channel] [nick]` | operator | Take voice |
| `invite [#channel] <nick>` | operator | Invite someone |
| `kick [#channel] <nick> [reason]` | operator | Kick someone |
| `topic [#channel] <topic>` | operator | Set the topic |
| `op [#channel] [nick]` | admin | Give op |
| `deop [#channel] [nick]` | admin | Take op |
| `ban [#channel] <nick\|mask>` | admin | Ban by account where the server allows, else by host |
| `kickban [#channel] <nick> [reason]` (kb) | admin | Ban, then kick |
| `unban [#channel] <mask>` | admin | Remove a ban |
| `say <#channel> <text>` | admin, in private | Say something as the bot |
| `act <#channel> <text>` | admin, in private | Do an action (/me) as the bot |
| `jump [server]` | admin | Reconnect to another of the bot's servers |
| `reconnect` | admin | Reconnect to the same server |
| `user add <nick\|account> <role> <seerr user> \| del <handle> \| role <handle> <role> \| list \| info <handle> \| find <pattern>` | admin | Manage the bot's users (roles below your own) |
| `seerr <handle> <seerr user>` | admin | Link a user to another Seerr user |

- **Long lists are short in IRC.** A channel reply is at most 5 lines and a private one 15; the rest waits for `more` for 5 minutes. `downloads` shows a summary; `downloads list` groups episodes by series and season.
- **Searching:** `downloads find` and `requests find` take `*` and `?` wildcards; a plain word matches anywhere in the name. `downloads` also takes `key:value` filters: `state:` (downloading, stalled, queued, paused, checking, processing, seeding, done, failed or active), `app:` (sonarr, radarr, none), `client:` (qbit, sab), `cat:` (tv, movies, other) and `sort:` (eta, size, speed, added, progress, name). For example, `downloads find *severance* state:stalled`.
- **Seasons:** `s1`, `1-3`, `s1,3,5`, `all` or `latest`. Seasons already available or requested are left out and named. A request for more than 5 seasons, `restart` and `user del` wait for you to say `yes` within 30 seconds.
- **Limits:** 3 commands at once and then one every 2 seconds per person, 20 a minute per bot. Commands that change something are kept in the bot's log.
- **Channel rules:** each channel allows all commands, read-only ones, or none. `say` and `act` work only in a private message.

### Alerts

Each channel picks the alerts it gets; **Ops** and **Media** are presets.

| Category | What | Ops | Media |
|---|---|---|---|
| apps | An app stopped working, or works again | ✓ | |
| vpn | The VPN dropped, moved server or came back | ✓ | |
| storage | The share, scratch disk or NAS | ✓ | |
| backups | A backup failed | ✓ | |
| repairs | Self-heal fixed something by itself | ✓ | |
| updates | New versions of apps | ✓ | |
| downloads | A download needs a manual import | ✓ | |
| imports | Episodes and films imported, grouped per show | | ✓ |
| requests | New requests waiting for approval | ✓ | |
| available | A request is ready to watch; whoever asked also gets a private message | | ✓ |

Alerts are NOTICEs. Ones within 5 seconds of each other go out together (at most 4 lines, then a count), a problem that's over says how long it lasted, and the nicks you choose are mentioned on problems when they're in the channel. Repairs reach IRC whether or not Discord and Pushover get them. A bot's own problems (it can't connect, it's banned, it can't join a channel) go to Discord and Pushover instead.

### Output

Bold and colour turn off in channels that block them (+c), or always; emoji can be off per channel. Lines are split at word boundaries to fit IRC's 512 bytes, sends are paced (5 lines at once, then one every 2 seconds, adjustable), and alerts are dropped before replies when the queue is long. Text from the apps is cleaned so it can't add IRC commands. The bot marks itself as a bot (+B) where the network supports it, and ignores other bots and replayed history.

## Updates

- Every app is pinned to an exact version. Every 12 hours (or **Check for updates**) dockarr finds the newest of the same kind (`4.0.20.3014-ls8` → `4.0.21.3020-ls9`, never `latest`, `develop` or a beta) and tells you once (notifications, the Overview's banner and the event log). A registry that's limiting requests (HTTP 429) is asked again after a pause; an app that still can't be checked keeps what an earlier check found, and shows as a warning on the Apps page and in Events until a check works. LinuxServer's weekly `-ls` rebuilds count.
- **Nothing updates by itself.** **Update to …** backs up the app and recreates it on the new version, flagging a new major version; **Roll back** undoes it. New versions are downloaded in the background after each check, one at a time, while the Docker disk keeps 5 GB free and stays under 85% full; **Update all** marks those *Downloaded*. **Update all** (`U`, on Apps and Stack, admins) first checks the system disk has room for the backups and any versions not downloaded yet (removing old app images if that makes room), downloads what's missing while the apps keep running, then updates them one at a time, the VPN first and the apps on its network next, waiting for each to run again; its progress says which images are still downloading, which backup is still running and how each app is starting, every 10 seconds, and how long each backup and each app took. It stops at the first that fails and lists what it left. After an update dockarr removes the app's older images, keeping the running version, the one **Roll back** goes back to and a downloaded update; for itself, the release it runs and the one before. A later dockarr that pins a newer version wins.
- **dockarr itself:** on a Linux install from release images, **Update dockarr…** restarts only dockarr; if the new version doesn't keep running, dockarr goes back to the one it had (the last update's log is on the Apps page). Your apps keep running, and stack changes wait for you to apply them. Elsewhere, run the installer again.

## App pages

| Tab | Contents |
|---|---|
| **Logs** | The last 500 lines, then live: filter, levels, follow, wrap, full width, download |
| **Info** | Networks, ports, restart policy and mounts |
| **Settings** | The app's settings, with **Apply** for just this app and **Connect apps**; its names; and its setup step's actions and checks (e.g. gluetun's VPN status and **Test kill switch**, Prowlarr's indexers, Traefik's and cloudflared's DNS records), also on its Stack row |

| Action | What it does | Role |
|---|---|---|
| **Start**, **Stop**, **Restart** | Any of dockarr's containers (itself, the stack's apps, a Plex server on this machine); dockarr won't stop itself. Starting or restarting gluetun recreates the apps in its network with it | Operator |
| **Update to …** / **Pull image** | Stack apps only: back up, switch version, recreate; or pull the pinned image again | Admin |
| **Roll back** | Restores the data from just before the update (backing up the current data first) and the old version | Admin |

**Open ↗** opens the app's web UI on its host port over `http://` (with a domain, its HTTPS name too). A stack app you stop stays stopped, even across reboots, until you start it or apply. See [roles](management.md#users-and-roles).

## Stack

**Stack** (`g t`) chooses the apps and their settings. The result is a normal compose project, `dockarr-stack`, in `/opt/dockarr/stack/`; plain `docker compose ps` or `logs` work there, but dockarr overwrites it on the next apply, so make lasting changes in dockarr. Secrets are in `stack/secrets/<app>.env`, readable only by root.

- Each row shows whether the app is deployed, its version and any pending change. SABnzbd, Plex, Traefik, the Cloudflare tunnel and the Live TV apps are off by default.
- **Settings** on a row opens its settings, ports and **Container name**. A container is named after its app (`sonarr`, `plex`…); rename it only when another container on this machine already has that name. It changes when the app is next applied. *Required* fields must be filled before applying; fields that don't apply are hidden. Shared settings (folders, app login, domain…) live on [Settings](management.md#settings).
- **Secrets are never shown again** after saving: type a new value or **Clear**. Some are generated for you.
- **Changes are saved at once, but nothing happens to running containers until you apply.**

### Review and apply

- **Review & apply** shows each change, anything to fix first, and the exact `compose.yaml` diff. Secrets never appear in it.
- **Apply all**, or an app's **Apply** for just it plus any undeployed app it needs (qBittorrent brings gluetun).
- Compose recreates only changed apps, except that apps in gluetun's network follow gluetun. Turning an app off removes its container but keeps `/opt/dockarr/appdata/<app>`.
- Output streams live; closing the dialog doesn't stop it. Afterwards dockarr [wires the apps](#app-wiring) it touched.
- Only one apply runs at a time. A failed apply restores the previous files and the change stays pending.
- **Connect apps** sends settings with no compose change; **Sync DNS** updates Cloudflare ([below](#names-and-dns)).

### Names and DNS

Each app's names need Cloudflare records. Setup steps that deploy a named app add them, as does **Review & apply**; otherwise the Stack page and app pages offer **Sync DNS** when Cloudflare is out of step. Syncing adds new names, updates dockarr's own records (after a LAN IP change, or a move to or from the tunnel), points the tunnel at Seerr's names, and removes dockarr's records for names no app uses that still point at this server or its tunnel. It restarts nothing: apply Traefik too when it shows a pending change. Records dockarr didn't create are never touched unless you **Replace** them ([Domain](#domain)).
