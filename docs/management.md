# Management

How to use dockarr day to day. Features land phase by phase; this page covers what exists today.

## Signing in

- The first visit asks you to create the admin account, with the one-time **setup code** the installer printed. It's also in dockarr's log and in `setup-code` in its data folder (`sudo cat /opt/dockarr/setup-code`), until the account exists. After that you sign in with it.
- Sessions last 30 days per browser. **Sign out** is on the [Account](#account) page, in the account menu and in the command palette.
- After 5 sign-in attempts (password, passkey, or the current password when changing it) from the same address without one succeeding, that address is locked out for 15 minutes. Through dockarr's HTTPS name (Traefik), that's each browser's own address, so one person's failures don't lock out the rest.
- With passkeys set up, choose **Sign in with a passkey**. No username is needed.

## Passkeys

Passkeys let you sign in with Touch ID, Face ID, Windows Hello, your phone or a security key instead of typing a password. They need dockarr on an HTTPS address ([setup](installation.md#https-and-passkeys)).

- **Add:** Account → Passkeys, give it a name (for example "MacBook" or "iPhone"), then choose **Add passkey** and confirm on your device. Add one for each device you use. Passkeys stored in iCloud Keychain or Google Password Manager sync to your other devices automatically.
- **View:** each passkey shows when it was added and when it was last used.
- **Remove:** choose **Remove** and confirm. Do this for a lost or retired device. Your password and other passkeys keep working.

## Settings

**Settings** (`g s`) holds every setting dockarr has, as one step per part of the stack. It works in two ways:

- **Guided setup**, until every step is done: it walks through the steps in order, preparing the host, the VPN download path and the apps, with **Back** and **Continue**. The Overview shows a reminder until it's finished. **Guided setup** in the header walks through it again later; **Leave guided setup** goes back to the sections.
- **Sections**, once setup is complete: the same steps listed under *This machine*, *Downloads*, *Library* and *Access & alerts*, each with its status light (a step whose services are off shows *off*). It opens on the first section that needs you (not done, or a failed check), or else Media share. A section has the same settings, actions and checks as its step, and links to the page that shows what it sets up (Storage, Backups, Stack).

![Settings → Media share, with its live checks: a warning and the fixes on offer](images/settings.png)

Each step:

1. explains what it does,
2. lays out what to do as numbered stages: the settings it needs, in small groups with their own **Save** (saving re-runs the checks), anything step-specific (choosing services, adding trackers, signing in to Plex), and finally its actions and checks,
3. marks finished stages with a tick and highlights the first unfinished one. What to do next is orange: **Save** while a form has changes, the link that opens Cloudflare, the step's main action until the step is done, the action that fixes a failed check or a warning, and otherwise **Continue** once it's enabled (a warning doesn't stop you continuing),
4. runs its checks against the real host and lists each result (green ok, amber warning, red failure). A warning or failure that one of the step's actions fixes has that button under it too (e.g. **Register in Plex** under *0 of 1 channel on*).

**Continue** (`n`) is enabled once a step has no failed checks. Warnings don't block it. **Run checks** (`c`) works on any step, at any time, so Settings also works as a health check later.

| Step | What you do | What dockarr checks or does |
|---|---|---|
| **1 Services** | Turn on the services you want; each has a short description. You can change this later on the Stack page | That you picked Sonarr or Radarr, and a download client (qBittorrent or SABnzbd) |
| **2 Host** | The time zone, **the app login** (a username, default `admin`, and password for the web UIs of qBittorrent, Sonarr, Radarr, Prowlarr and Bazarr; dockarr sets it in each), and the **busy warnings**: when CPU and memory show amber (80% by default) and red (95%) on the Overview and the apps' tiles | Docker and Compose versions, CPU, memory, free space where Docker keeps images, whether another program already uses a port the stack needs, and the clock |
| **3 Scratch disk** | Mount a fast disk on the host (see [installation](installation.md#scratch-disk)) and enter its path. Set when downloads pause and resume | That the folder exists and is a separate disk, its size, and a write test as the stack user. **Prepare folder** (`p`) creates `incomplete/` if it doesn't exist, or hands the one it made to a new PUID/PGID |
| **4 Media share** | Choose where your media lives (a NAS or this machine), mount the NAS share or name the local folder, name its folders, and optionally set up NAS monitoring and alerts. See [Media share](#media-share) | That the share is mounted (or the local folder exists, and which disk it's on), which folders exist and whether the stack can write to them, and tests writing, reading, **hardlinks**, ownership and free space. **Create folders** (`p`) adds only the missing ones |
| **5 VPN** | Choose your provider (ProtonVPN by default, Private Internet Access, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe, IVPN, or **Custom** for your own WireGuard server) and the connection (WireGuard by default, or OpenVPN), then fill in what it asks for: only the fields that provider needs are shown, with a note on where to get them and how it forwards ports. Optionally choose server locations (countries, or regions for PIA and Windscribe), and for AirVPN, Windscribe or a custom server the port you reserved for incoming connections. **Which apps use it** has a switch for qBittorrent and SABnzbd (below) | **Connect** (`d`) deploys gluetun and waits for the tunnel, and for a forwarded port with ProtonVPN and PIA. A live status line shows the tunnel, exit IP, location and forwarded port, refreshed every 5 seconds; when it changes, the checks run again by themselves. Checks: tunnel up (and which provider), exit IP and country, no leak of your own IP, forwarded port (skipped for providers without port forwarding). dockarr pins the server the VPN connects to (shown as *Pinned server*), so your exit IP stays the same across restarts, and moves to another only when it keeps failing; **Switch server** (`s`) moves now. **Test kill switch** (`k`) briefly stops the tunnel and confirms nothing gets out |
| **6 qBittorrent** | How many downloads run at once, and whether it goes through the VPN | **Deploy and configure** (`d`) starts qBittorrent inside the VPN (or not, if you turned that off) and sets its folders, queue, login and listen port, and creates the TV and movie categories, each saving into its folder. **Sync port** (`y`) sets the forwarded port again, on the VPN's interface. It's offered when they differ, or when qBittorrent is bound to `lo`, which gluetun does while its tunnel is down and leaves qBittorrent unable to reach peers or trackers. dockarr also syncs it by itself after anything it does that restarts gluetun or qBittorrent. The check fails if qBittorrent's login isn't the current app login, e.g. after you change the password; **Deploy and configure** sets it again |
| **7 Usenet** | Only with SABnzbd on. Your provider's news server, port (563 for SSL), username, password and connections | **Deploy and connect** (`d`) starts SABnzbd, adds your server over SSL, sets downloads in progress to `/scratch/usenet` and finished ones to the share's usenet folder with a folder per category, and adds SABnzbd to Sonarr and Radarr |
| **8 Apps** | Optionally an OpenSubtitles.com login for Bazarr; run **Deploy and connect** again after adding it. The [quality profile](#quality-profile) and file sizes (Recyclarr's settings). [Seeding limits](#seeding-limits) (qbit_manage) and whether to replace stalled downloads (Cleanuparr) | **Deploy and connect** (`d`) deploys Sonarr, Radarr, Prowlarr, Bazarr, FlareSolverr, Unpackerr, Recyclarr, qbit_manage and Cleanuparr (applying pending changes, starting stopped ones), then connects them; see [App wiring](#app-wiring). Its checks try each app's login and its own connection tests, and pass on the app's health warnings, one per line; FlareSolverr, Unpackerr, Recyclarr, qbit_manage and Cleanuparr must be running. With Recyclarr on, a check per app says how many shows or movies use another profile, and offers **Move shows to the profile** (`m`) or **Move movies to the profile** (`v`) |
| **9 Indexers** | Add the private trackers and Usenet indexers you have accounts with: **Add indexer** (`a`), choose *Torrent trackers* or *Usenet indexers (NZB)* (arrow keys switch between them), search Prowlarr's list, fill in what it asks for (usually a username and password, an API key, or a cookie), then **Add and test**. Usenet indexers are Prowlarr's Newznab sites (NZBgeek, DrunkenSlug…), with their address filled in. Not in the list? **Add your own** takes a name, the site's address and API key, for any Newznab (Usenet) or Torznab (torrent) site. You can rename any indexer; the name is what Sonarr and Radarr show. **Priority** (1 to 25, 1 highest) decides which indexer Sonarr and Radarr prefer when releases are otherwise equal: Usenet indexers start at 1 and torrent trackers at 10, so Usenet wins ties. Each indexer in the list shows its priority. **Edit** changes an indexer's settings (saved passwords and keys aren't shown: leave them empty to keep them), and **Remove** deletes it after you confirm | Prowlarr signs in to the tracker to test it before adding it, then syncs it to Sonarr and Radarr straight away, so the checks go green without a manual sync; a wrong login shows the site's own reply, e.g. *Invalid passkey/username!*. A pass key or API key isn't your password: copy it from your account on the site. Check the values before adding: every try signs in to the site, and trackers lock you out after a few failed logins (FileList for an hour). A tracker behind Cloudflare is sent through FlareSolverr and tried again. **Test** on each indexer has Prowlarr test it now. Every add, edit and removal syncs to Sonarr and Radarr (a removed indexer disappears from them too). The checks list the indexers and any Prowlarr has seen failing, warn about a Usenet indexer while SABnzbd is off (or a tracker while qBittorrent is off), and whether Sonarr and Radarr have received them; if one hasn't, **Sync now** (`s`) is offered as its fix |
| **10 Plex** | **Your Plex server**: its address, port, token and subdomain, which signing in fills in; change them only if the apps reach Plex at another address. Then three parts: **Sign in with Plex** (`i`) in the plex.tv window that opens; choose one of your Plex servers or *A new Plex Media Server in the stack* (chosen already if you turned Plex on in the Services step); then **Set up Plex** (`d`) | dockarr keeps the Plex token encrypted. For your own server it uses the address on your network that Plex reports. For a new one, **Set up Plex** starts Plex on the host's network (with port 32400 published instead on a Mac), signs it in to your account with a claim token, tells it its LAN address, and adds *TV Shows* and *Movies* libraries for your library folders (read-only). Then it starts Tautulli, connected to the server with the app login, and adds a Plex connection to Sonarr and Radarr so Plex rescans what they import. When your own Plex sees the share at another path, dockarr maps the paths by matching the library folder's name. Checks: the account, the server (claimed, reachable), its TV and Movies libraries, and Tautulli (running, and answering dockarr's API key) |
| **11 Live TV** | Only with Tunarr, Dispatcharr or MediaMTX on. With MediaMTX, a **streaming password** for OBS and your cameras, and the names of your **live streams**. Optionally, whether Dispatcharr goes **through the VPN** | **Deploy and connect** (`d`) finds this server's LAN address, deploys the Live TV apps, sets each up (see [Live TV](#live-tv)) and adds them to Plex. **Register in Plex** (`r`) adds them to Plex again, or turns on new channels. Below the checks, **Your channels** lists Dispatcharr's IPTV sources (**Add source**, `i`) and MediaMTX's streams with what to enter in OBS. Checks: each app (running, connected to Plex's libraries, signed in, limited to your network, its sources and channels, which streams are live), and for Tunarr and Dispatcharr, that Plex has the tuner, reaches it, and has its channels on |
| **12 Domain** | Only with Traefik or the Cloudflare tunnel on. Your domain on Cloudflare, an API token, and the apps' names. See [Domain](#domain) | Creates DNS records for the apps' names, serves them over HTTPS through Traefik, and optionally publishes Seerr through the Cloudflare tunnel |
| **13 Requests** | Only with Seerr on. Nothing to enter | **Set up Seerr** (`d`) starts Seerr and signs it in with your Plex account, which becomes its admin. It connects your Plex server and turns on its TV and Movies libraries, adds Sonarr and Radarr with the [quality profile](#quality-profile) and your library folders, and sets its public address. Your Plex users sign in with their own Plex accounts |
| **14 Notifications** | Optional: a Discord webhook URL, Pushover's user key and application token, or both. Whether to hear about repairs too | Checks the webhook and the keys without sending anything (the webhook's name, Pushover's devices); warns if neither is set up. **Send a test** (`t`) sends one to each. With Seerr on, it also checks that Seerr sends new requests to the same places; **Send Seerr’s requests here** (`s`) sets that up when it doesn't (the wiring keeps it so). See [Notifications](#notifications). |
| **15 Backups** | Whether to back up every day, at what hour, how many of each to keep, and whether to copy them to a folder on the share | **Back up now** (`b`) backs up every app's data and dockarr's database (see [Backups](#backups)). Checks: the schedule, the latest backup (a warning when there's none, or the daily one hasn't run for 2 days), and the copy on the share. Restoring is on the Backups page. **Finish setup** marks setup done and opens the Overview with a *Setup complete* message |

**Steps for services you turned off are skipped.** They show *skipped* in the list, and **Continue** and **Back** pass over them. Turning a service on in step 1 brings its step back.

**Which apps go through the VPN.** qBittorrent and SABnzbd each have a **Route through the VPN** switch: on the VPN step (*Which apps use it*), in their own Settings section, on their page's Settings tab, and in their settings on the Stack page. qBittorrent goes through the VPN by default; SABnzbd doesn't, since Usenet over SSL doesn't show your IP address to other users. An app routed through the VPN shares gluetun's network, so the kill switch covers it, and it can't be applied while gluetun is off. Turning qBittorrent's switch off asks first, because peers then see your real IP address. While it's off, its settings, the VPN step and the Overview show a warning, and its Stack row is marked *no VPN*. Inside the VPN, SABnzbd's web UI moves to port 8085 (qBittorrent has 8080 there); its host port doesn't change. A change takes effect when you apply the app, which restarts it, and gluetun when its published ports change (which restarts qBittorrent too).

**One setup task at a time.** While one runs (checks, mounting, connecting, the kill switch test), a banner at the top of the setup page says what it's doing and for how long; **Show output** opens its live output. Other setup actions wait until it finishes. Connecting and the kill switch test show gluetun's own log as they wait.

Steps link to each app's own web UI. Sign in to any of them with the app login.

### Media share

- **Where your media lives** comes first: **On a NAS** or **On this machine**. On this machine, dockarr uses the data folder as it is and never mounts anything: the step says which disk it's on (warning when that's the system disk), **Create folders** (`p`) makes the folder if it's missing (its parent must exist), and the NAS form and NAS monitoring stay out of the way. With media on a NAS:
- **The share** comes first. Once it's mounted, the step says where from (e.g. `172.16.4.8:/var/nfs/shared/media` at `/Volumes/media`). Until then, enter the NAS address and use **Find exports** to pick the export (it shows the IPs each one allows; NFS has no password). **Mount and add to fstab** (on a Mac, **Mount**, into `/Volumes`) installs the NFS client if needed, test-mounts, backs up `/etc/fstab`, adds the share and mounts it. On a Mac, **Mount** also makes macOS mount the share at startup, and **Mount at startup** (`u`) does that for a share you mounted yourself. On a UniFi UNAS, choose *Collaborative / All Squash* as the share's NFS squash mode; with NFS v4 on, its path is `/var/nfs/shared/<drive name>`.
- **To use another share,** stop the stack, unmount the current one and remove its lines (`# Media share, added by dockarr` and the entry below it) from `/etc/fstab` yourself. dockarr never unmounts a share or edits an existing entry. The step then offers to mount the new one.
- **Folders:** the names for torrents, TV, movies and usenet, and the TV and movie download categories (inside the torrents folder), if yours differ from the defaults (`torrents`, `tv`, `movies`, `usenet`; categories `tv` and `movies`). Also the recycle bin folder (`recycle`) and how many days deleted media stays in it (30).
- **A NAS (or disk) that stores every new file as its own user** (one that squashes users, like a UniFi UNAS, or an exFAT disk): **Run as that owner** (`o`) runs the stack as that user, so the apps own what they write, and hands `incomplete/` on the scratch disk to it too.
- **NAS monitoring** (optional) connects to the NAS's own API. Choose your NAS (UniFi UNAS, TrueNAS, Unraid or Synology) and enter its address (filled in with the share's NAS when dockarr mounts it) and an [API key](#nas-monitoring) (on TrueNAS, also the key's user; on Synology, a username and password). Turn on **Skip certificate verification** for the NAS's own HTTPS certificate. Its checks read the NAS once and show its model, versions, pools and disks, and anything wrong with them.
- **Alerts** set when you're told the share is getting full (at 85% and again at 95% by default, see [Storage](#storage)) and when a disk is too hot. On TrueNAS and Unraid, **Pass on the NAS's own alerts** sends its critical alerts (or its warnings too) like dockarr's own; on Unraid those are its unread notifications.

**Your existing files are safe.** If the share already has a library, dockarr uses its folders as they are, including different capitalisation (`Movies/` for `movies`). Folders it doesn't use, like `downloads/` or `music/`, are never touched. It only creates folders that are missing, and never changes the owner or permissions of, moves, or deletes anything it didn't create. If an existing folder isn't writable by the stack's user, the check says so: set PUID/PGID to match the folder's owner, or change permissions on the NAS.

**On a Mac**, **Mount** mounts an NFS share in `/Volumes/<share>` and adds a launch daemon (`/Library/LaunchDaemons/io.dockarr.media-share.plist`) that mounts it again at startup. macOS asks for your password once: NAS NFS servers usually accept only privileged ports, which need administrator rights on a Mac (and why Finder's *Connect to Server* fails on them with error -5014). You can also mount the share in Finder yourself, including over SMB with your NAS login (`smb://<nas>/media`), and set the data share to its `/Volumes/…` folder; whether hardlinks work over SMB depends on the NAS, and the step tests it. Share tests run on the Mac itself: Docker Desktop keeps deleted files open, so on NFS they can linger as `.nfs.*` until Docker Desktop restarts.

#### NAS monitoring

dockarr only reads the NAS's pools, disks and system data. It can't see the shares' contents or the users. How to get its key:

- **UniFi UNAS:** UniFi OS (the UNAS's own address) → Settings → Control Plane → Integrations → **Create API key**. Turn on **Skip certificate verification**, as UniFi OS uses its own certificate. Ubiquiti doesn't publish this API, so if an update changes it, dockarr says it can't read the NAS rather than reporting a false problem.
- **TrueNAS** (25.04 or later): create a user for dockarr with the **Read-Only Administrator** role, sign in as it, and create an API key (user menu → **API Keys**). Enter the user's name and the key, with an `https://` address: TrueNAS revokes a key sent without HTTPS.
- **Unraid** (7.2 or later, or earlier with the Unraid Connect plugin): Settings → Management Access → **API Keys**, a key with the **Viewer** role.
- **Synology** (DSM 7) has no API keys. Create a user for dockarr (Control Panel → User & Group) in the **administrators** group (DSM shows storage only to them), deny it every application but DSM, and leave two-step verification off for it. Enter its username and password, and the address with DSM's HTTPS port, like `https://192.168.1.20:5001`. dockarr reads it every 15 minutes so the disks can sleep, and doesn't retry a wrong password until you change it, since DSM's Auto Block would block the IP.

### Domain

Enter your domain (on Cloudflare) first, then a Cloudflare API token. **Create the token in Cloudflare** opens Cloudflare's token page with its name and permissions filled in, and the step lists what to add there. Choose your domain as the zone yourself: Cloudflare can't pre-select one from a link. Without Super Administrator, **User token (names on your network only)** makes a token that sets up the names but can't publish Seerr. The token needs Zone → DNS → Edit and Zone → Zone → Read for your domain. To publish Seerr it also needs Argo Tunnel (Legacy) → Edit (Cloudflare's name for the tunnel permission, under *Cloudflare One / Zero Trust*), which Cloudflare offers only on account-owned tokens. The token is stored encrypted; Traefik uses it for the certificate. Under **Options** are this server's LAN IP and dockarr's own subdomain, and for public access, Seerr's subdomain and **Other names** (`request` by default). The step has two stages:

- **Names on your network:** **Set up names** (`d`) finds this server's LAN address, creates a DNS record pointing to it for each app's name (its *Subdomain* setting, e.g. `sonarr.example.com`), and starts Traefik, which serves them over HTTPS with one wildcard Let's Encrypt certificate.
- **Public access to Seerr (optional):** the **Publish Seerr on the internet** switch turns the Cloudflare tunnel on. **Set up public access** (`p`) creates the tunnel named by **Tunnel name** (`dockarr` by default), or reuses it, points Seerr's names at it (e.g. `seerr.example.com` and `request.example.com`), starts cloudflared and waits for it to connect. A second dockarr in the same Cloudflare account needs a tunnel name of its own, or Cloudflare would send visitors to either. A live status line shows the tunnel's connection, and the checks re-run when it changes. Turning the switch off leaves Seerr published until **Stop public access** (`p`) removes cloudflared and points its names back at the server.

Each stage has a folded **DNS records** table (open when a record is in the way): each name's record now, what dockarr sets, and its status. Both actions also remove dockarr's own records for names no app uses any more (see [Names and DNS](#names-and-dns)). Checks: the token, the records, the certificate, whether your network resolves the names, and with public access on, the tunnel's connection and Seerr's public records.

**DNS records you made yourself are safe.** dockarr marks the records it creates (*managed by dockarr*) and only changes those on its own. If a name already has a record it didn't create, it's marked *in the way* and left alone. To use the name for dockarr anyway, tick it in the DNS records table and choose **Replace records** (`r` for the names on your network). A confirmation lists every change (old → new) first. dockarr changes the first record in the way and deletes any other `A`, `AAAA` or `CNAME` records on that name (they'd send some clients elsewhere); other types, like `TXT` and `MX`, stay. The task's output keeps the old values, so you can put them back.

**The names only work on your network,** because they point to the server's private address. Many routers drop public DNS answers that point to private addresses (DNS rebinding protection), and then the names don't resolve at home. The *Names on your network* check spots this: allow your domain in the router's DNS settings (`rebind-domain-ok=/example.com/` in dnsmasq or OpenWrt, a *private-domain* in pfSense), or add local DNS records. Only Seerr is reachable from the internet, through the tunnel, which answers 404 for any other name.

**Reaching dockarr by name.** With a domain, dockarr is at `https://dockarr.example.com` too (set its subdomain empty to turn this off). For passkeys there, set `DOCKARR_URL` to that address ([installation](installation.md#https-and-passkeys)).

### App wiring

dockarr sets up the apps so they work together without configuring them by hand. It does this in step 8 (and the Usenet, Plex and Live TV steps) and again after every **Apply** that touches an app, so a changed setting (a new password, a renamed folder) reaches every app.

Some settings only reach the apps this way and change nothing in `compose.yaml`: the library folders, categories and recycle bin, SABnzbd's Usenet server and the names it answers to on your domain, Bazarr's OpenSubtitles login, qBittorrent's download limit, and Sonarr's and Radarr's **Rename** settings. After you change one, the Stack page (and the app's Settings tab) says so and offers **Connect apps** (`w`), which sends them to the running apps without restarting anything. dockarr notes what it last sent, so it knows. qBittorrent's login and folders are written to its config file while it's stopped, so they change only with **Deploy and configure** in Settings → qBittorrent.

| App | What dockarr sets |
|---|---|
| **Sonarr, Radarr** | The app login. The library folder (`tv`, `movies`) as root folder. qBittorrent as download client, with the TV or movie category. A recycle bin (`/data/recycle`, emptied after 30 days), so deleted or replaced files can be recovered. Hardlinks instead of copies. Permission changes and empty-folder clean-up off, so existing files keep their owner and permissions. Renaming of imported files (*Rename Episodes*, *Rename Movies*) on, so new files get the apps' standard names; turn it off with the app's **Rename** setting. Files already in the library keep their names. SABnzbd as a second download client, when it's on. A Plex connection that has Plex rescan what they import, rename or delete, once Plex is set up |
| **Prowlarr** | The app login. Sonarr and Radarr as apps, with full sync: indexers you add in Prowlarr appear in both. FlareSolverr as a proxy for indexers you tag `flaresolverr` |
| **Bazarr** | The app login. Connections to Sonarr and Radarr. English subtitles: English turned on, an *English* language profile, used by default for new series and movies, and subtitle sources that need no account (subtitles inside the media file, Gestdown and TVsubtitles for TV, YIFY Subtitles for movies), plus OpenSubtitles.com when you give it a login. Languages, profiles and sources you add yourself are kept, and so are your own default profiles |
| **SABnzbd** | Your Usenet server over SSL. Downloads in progress in `/scratch/usenet`, finished ones in the share's usenet folder, in `tv` and `movies` folders (your categories) |
| **Unpackerr** | Sonarr's and Radarr's addresses, keys and download folder, through its environment. It keeps the downloaded archives (they may still be seeding) |
| **Recyclarr** | The [quality profile](#quality-profile) and its file sizes in Sonarr and Radarr, and the optional [4K and anime profiles](#4k-and-anime-profiles), synced on every wiring pass and every night. It never deletes custom formats or profiles |
| **qbit_manage** | A `config.yml` that tags torrents (by tracker, private, tracker errors, no hardlinks) and applies your [seeding limits](#seeding-limits). Orphan and unregistered clean-up, the recycle bin, share-limit clean-up and category moves are all off, so it never deletes or moves anything. Its web UI uses the app login |
| **Cleanuparr** | Its login (the app login), created on its first start, and Sonarr, Radarr and qBittorrent. Its cleaners keep their defaults, off: they remove downloads, so turn on only what you want in Cleanuparr itself. The one exception is its **Replace stalled downloads** setting (see [Seeding limits](#seeding-limits)) |
| **Tautulli** | Your Plex server and token, the app login, and an API key dockarr generates for the [Statistics](#statistics) page, through its environment |
| **Seerr** | Set up in step 13: your Plex account as admin, the Plex server and libraries, Sonarr and Radarr with the quality profile (anime series with the anime profile while it's on), its public address. Until Recyclarr has added the profile, Seerr keeps the one it has. Once it's set up, every wiring pass keeps its Plex server, Sonarr, Radarr and public address current. It never turns libraries back on that you turned off in Seerr |

- **The one thing left to you is choosing indexers,** in step 9. Your tracker logins go straight to Prowlarr; dockarr doesn't store them. Trackers that sign in with a captcha must be added in Prowlarr itself.
- Each app gets an API key that dockarr generates (in its settings on the [Stack](#stack) page). It's fixed in the app's environment, so the apps and dockarr always agree on it.
- dockarr adds or updates only the things in the table, and leaves the rest of each app's settings alone. It never deletes anything in an app. Changing one of these settings inside the app works until the next wiring pass sets it back; change it in dockarr instead.
- Adding a root folder doesn't touch the files in it. Bringing an existing library into Sonarr or Radarr (*Library Import*) is up to you.
- Wiring skips apps that aren't running. A failure (for example the media share not mounted) is shown in the task output and in step 8's checks, and the apply itself still counts as done.

### Seeding limits

qbit_manage's **Seeding limits** setting (in step 8, and on qbit_manage's page and the Stack page) decides how long Sonarr's and Radarr's torrents seed. Torrents in other categories, such as ones you add yourself, are never touched.

| Preset | Private torrents | Public torrents |
|---|---|---|
| **Seed until you remove them** (default) | No limit | No limit |
| **Balanced** | At least 14 days, then stop at ratio 2 or 30 days | Stop at ratio 1 or 7 days |
| **Light** | Stop at 14 days | Stop at ratio 1 or 2 days |

Fourteen days meets the hit-and-run rules of most private trackers; check yours if it asks for longer. qbit_manage tags private torrents `private` and sets each torrent's limits in qBittorrent, which stops it when it reaches them. A stopped torrent stays in qBittorrent with its files, and nothing is deleted: since Sonarr and Radarr import with hardlinks, a finished torrent takes no extra space while its files are in your library. Remove torrents yourself in qBittorrent when you want.

Cleanuparr's **Replace stalled downloads** (off by default) adds a stall rule to Cleanuparr and turns its queue cleaner on: a download that makes no progress for an hour (12 checks, 5 minutes apart) is removed through Sonarr or Radarr, which blocklist that release and search for another. Private torrents stay in qBittorrent, so they still count as seeding. Turning it off turns only that rule off.

A changed setting reaches the apps with **Connect apps** (the Stack page offers it) or **Deploy and connect**; it's sent in the output, e.g. *writing config.yml: balanced seeding limits*.

### Quality profile

Recyclarr's **Quality profile** setting (in step 8, and on Recyclarr's page and the Stack page) picks the 1080p profile Sonarr and Radarr download with. Seerr requests with it too. Neither profile allows CAMs, telesyncs, screeners, Remux, 4K or disc images. [4K and anime profiles](#4k-and-anime-profiles) are optional, for the titles you put on them.

| Profile | What it gets |
|---|---|
| **Compact 1080p** (default) | Small files: movies about 2–6 GB, episodes about 1 GB. 1080p WEB and Bluray, or 720p when that's all there is. x265 scores higher, so the smaller encodes win. TRaSH's unwanted formats (LQ groups, BR-DISK, upscaled, AV1, 3D, extras…) are blocked. Movies upgrade once, from a WEB release to a Bluray encode; TV doesn't upgrade within 1080p. Upgrades stop there, so the library doesn't keep growing |
| **TRaSH Guides 1080p** | The TRaSH Guides profiles *WEB-1080p* (Sonarr) and *HD Bluray + WEB* (Radarr), with the guide's sizes. Bigger, best-quality x264 encodes, often 10–20 GB a movie. x265 at 1080p is blocked |

- **File sizes** (Compact 1080p): **Largest movie** is in GB for a 2-hour film (6 by default) and **Largest episode** in GB per hour (2). Radarr and Sonarr store sizes per minute of running time, so a 3-hour film may be half as big again. They skip bigger releases, prefer ones about half the size, and skip ones under a sixth of it. These sizes apply to every profile in the app, so they also cap the built-in ones.
- **Changing the profile or sizes** changes `recyclarr.yml`, so it's a pending change on the Stack page. Applying it (or **Deploy and connect**) syncs it to the apps, and Seerr switches to it. The other profile stays in Sonarr and Radarr, no longer updated. Recyclarr never deletes profiles or custom formats.
- **Your existing shows and movies** keep their profile (often *Any*, which allows everything, from Library Import). Step 8's checks, and Sonarr's and Radarr's pages, say how many use another profile and offer to move them. Moving changes no files: the app replaces those below the profile's cutoff (CAMs, 720p, blocked formats, WEB releases for movies) when it finds a better release, and lists them under **Wanted → Cutoff Unmet**. Replaced files go to the recycle bin. Titles on the 4K or anime profile stay there while that profile is on (see below).

#### 4K and anime profiles

Two more Recyclarr settings, **4K profile** and **Anime profiles** (both off by default, next to the quality profile in step 8), add TRaSH Guides profiles to the same Sonarr and Radarr, alongside whichever 1080p profile you chose. New titles still get the 1080p profile; you put a title on one of these yourself.

| Setting | Sonarr | Radarr |
|---|---|---|
| **4K profile** | *WEB-2160p* | *UHD Bluray + WEB* (no Remux) |
| **Anime profiles** | *[Anime] Remux-1080p* | *[Anime] Remux-1080p* |

Recyclarr adds each with the guide's custom formats and scores, and the format groups the guide turns on for it (HDR formats, unwanted formats and streaming services; for 4K, the guide's UHD x265 rule).

- **One file per title.** There's no second 4K Sonarr or Radarr, so a show or movie is either 1080p or 4K, not both. Putting a title on the 4K profile replaces its 1080p file once a 4K release arrives (the old file goes to the recycle bin). Moving it back changes no files.
- **Making a title 4K in Seerr:** when requesting, open the request's advanced options and pick the *WEB-2160p* or *UHD Bluray + WEB* quality profile. Admins, and users with Seerr's *Advanced Requests* permission, see these options. dockarr doesn't add Sonarr or Radarr to Seerr a second time as a 4K server: Seerr counts a title as available in 4K whenever that server has a file for it, so every 1080p title would show as available in 4K. Seerr's own **Request 4K** button therefore stays off.
- **Making a title 4K in Sonarr or Radarr:** open it, **Edit**, choose the 4K profile and search; the mass editor (Sonarr's *Series* → *Select Series*, Radarr's *Movies* → *Select Movies*) changes several at once. dockarr doesn't do this per title.
- **Anime series:** Seerr recognises them by TMDB's *anime* keyword and adds them to Sonarr as the *Anime* series type (absolute episode numbering), in the TV folder like other shows. With **Anime profiles** on, they get *[Anime] Remux-1080p*; otherwise the 1080p profile. Seerr has no anime choice for movies: pick the anime profile in a movie request's advanced options, or on the movie in Radarr.
- **Sizes:** Sonarr and Radarr keep one size per quality for all their profiles. The 2160p sizes are always the guide's. Compact 1080p sets only the 1080p and 720p ones, so with it, **Largest episode** caps anime episodes too; raise it if anime Bluray releases are skipped as too big.
- **Turning one off** leaves its profile in Sonarr and Radarr, no longer updated, and its titles on it; Recyclarr never deletes profiles. Seerr goes back to requesting anime with the 1080p profile. Step 8's checks then count those titles as on another profile, and moving the library moves them too.

### Live TV

Live TV is optional: Tunarr, Dispatcharr and MediaMTX are off by default. In the Services step and on the Stack page, **All of Live TV** turns the three on (or off) together; each also has its own switch. Plex shows their channels under Live TV, with a guide, whether Plex runs in the stack or on another machine. **Live TV in Plex needs Plex Pass** on the server's account.

- **Tunarr** makes 24/7 channels from your own shows and movies. dockarr adds your Plex server as its media source and has it play files straight from the share, which it mounts read-only (when your Plex sees the share at another path, dockarr maps the paths as for Sonarr and Radarr). Tunarr adds a media server's libraries turned off; dockarr turns on the ones in the share's TV and Movies folders, which Tunarr then scans (Plex supplies titles, artwork and episode details; the files themselves come from the share). Once any library is on, which ones are on is up to you in Tunarr. It adds a transcode profile a CPU without a GPU keeps up with, *720p for CPUs (dockarr)* (H.264, 3 Mbit/s, *veryfast*), as the default for new channels; channels that already exist keep theirs. You make the channels in Tunarr itself, then **Register in Plex** to add them.
- **Dispatcharr** brings in your IPTV provider's channels and guide. dockarr creates its admin with the app login, through Dispatcharr's own first-run setup, and limits its web UI, streams, Xtream Codes API and playlist output to your network (lists you narrowed yourself are kept). Add sources under **Your channels**: an **M3U playlist** (its link, and a login if it needs one), an **Xtream Codes** login (the server, username and password your provider gave you), or a **Guide (XMLTV)** for channels whose playlist has none. *Channels at once* is how many your plan lets you watch together; Dispatcharr plays no more than that from it. Logins go straight to Dispatcharr: dockarr never stores or shows them, and removes them from Dispatcharr's error messages. Then open Dispatcharr to choose which of the playlist's channels to show, and **Register in Plex**. Removing a playlist removes the channels Dispatcharr made from it. **Route through the VPN** (off by default) fetches the streams and guide through Gluetun; some providers block VPN addresses.
- **MediaMTX** receives live video. Each name under **Live streams** (e.g. `Studio, Camera`) becomes a Dispatcharr channel, numbered from 900, and so a Plex channel. OBS sends to it with the settings shown under **Your channels**: *Service* Custom, *Server* `rtmp://<this server>:1935`, and *Stream key* `studio?user=stream&pass=` followed by your streaming password (each value has a **Copy** button). Set OBS's keyframe interval to 2 seconds so Plex starts the channel quickly. Cameras and encoders publish over RTSP to `rtsp://stream:<password>@<this server>:8554/<stream>`. Anyone on your network can watch without a password, e.g. at `https://mediamtx.example.com/studio`, or its port 8888. The password is a secret you choose: dockarr keeps it encrypted and never shows it, so it can't be copied from dockarr. A stream from a paid streaming service, or anything else you may not share, doesn't belong here.

dockarr adds each tuner to Plex at this server's LAN address (Tunarr's port 8000; Dispatcharr's 9191, under `/hdhr`), with its XMLTV guide, reloads the guide and turns on every channel the guide has. Running it again doesn't add a second tuner. After that, new channels turn on by themselves: within a minute of a channel appearing in Tunarr or Dispatcharr with guide data, the [self-heal](#self-heal) job turns it on in Plex. **Register in Plex** does it at once, and turns on every channel, including ones turned off in Plex. **dockarr never removes a tuner from Plex**: removing one while it's running can hang Plex's Live TV until Plex restarts. If this server's LAN address changes, Plex keeps the old tuner, which you can remove in Plex (Settings → Live TV & DVR).

## Overview

Every page has a header with search (`⌘K`), how many apps are running (it links to Apps), the apps' CPU and memory, their network traffic down and up (live, every 3 seconds), how full the media share is (with a light that turns amber and red at the share's warning levels; it links to Storage), and, with Tautulli on, how many Plex streams are playing (it links to Statistics). Its right side is your avatar, which opens the account menu: **Account** (`g u`), switching light or dark mode (`L`), keyboard shortcuts and sign out. **Account** is also at the bottom of the sidebar, above **Collapse** (see [Account](#account)). The header slides away while you scroll down and comes back when you scroll up. **Collapse** at the bottom of the sidebar, or `[`, folds the sidebar to icons.

The landing page shows:

![The Overview](images/overview.png)

- **Headline:** "All systems nominal", or how many apps need attention (unhealthy, restarting, or dead), or "Docker is unreachable".
- **Headline numbers:** running containers; the apps' CPU and memory, as a share of what Docker has (on a Mac, Docker Desktop's VM, which has only part of the machine); the whole machine's CPU and memory, everything running on it included; and the apps' network-in rate. CPU is always a percentage of all cores, so it never goes above 100%. `docker stats` counts each core as 100%, so its numbers are higher by the number of cores. A thin bar along each card's bottom shows how full it is. When CPU or memory stays at or above the busy level for 30 seconds, the card turns amber (80% by default) or red (95%); hover over it to see why. Short spikes don't change it. The levels are in Settings → Host, and Stack → Shared settings → General.
- **Status cards**, two to a row on wide screens:
  - **VPN:** with gluetun on, whether the tunnel is up, its provider, exit IP and location, and the forwarded port, with a link to gluetun's page (or Settings, before it's deployed) when something's wrong.
  - **Public access:** with the Cloudflare tunnel on, whether it's connected, Seerr's public addresses, and a link to fix it in Settings when it isn't.
  - **Storage:** how full the data share is, with a bar, its free space and size, and when it's full at the last month's rate. The light turns amber at the warning level and red at the full level (or with the NAS's state, whichever is worse). It links to the [Storage](#storage) page. With NAS monitoring on, another line shows the NAS's health (or what's wrong, or a pool's scrub or rebuild with its progress), how many disks it has and the hottest one's temperature.
  - **Downloads:** with qBittorrent or SABnzbd on: how many downloads are going and how fast, how many need a look (stalled, or downloaded but not imported), or which client dockarr can't read. It links to the [Downloads](#downloads) page.
- **Playing now:** with Tautulli on, what Plex is streaming: each stream's poster, user, player, progress, and whether it's direct play, direct stream or transcoding, plus the total bandwidth. It refreshes every 10 seconds. Click a stream's poster or title to see its [details](#media-details). The panel's title links to the [Statistics](#statistics) page.
- **Self-heal:** what dockarr repaired by itself in the last while, and anything it couldn't fix (red), with how often each happened. See [Self-heal](#self-heal).
- **Services:** a tile per container with a status light and live CPU and memory graphs. The tiles grow to fill wide screens. Click a tile, or select it with `j`/`k` and press `↵`, to open its detail page. The icons in a tile's corner open the app's own web UI in a new tab: ↗ at its port on the server, the padlock at its HTTPS name on your domain (with Traefik on), and the globe at its public address (Seerr, with the tunnel on). When an app's CPU (as a share of all cores) or memory (as a share of its limit, or of what Docker has) stays at the busy level for 30 seconds, its border and graph turn amber or red, with a tag saying which, e.g. *CPU 84%*. The same goes for the tiles on the Apps page.

Stats refresh every 3 seconds over a live stream. The container list refreshes every 5 seconds.

## Downloads

The **Downloads** page (`g q`, *Queue* on a phone) shows what qBittorrent and SABnzbd are doing, live, with what Sonarr and Radarr say each download is. It appears while any of the four is on, and shows only what's turned on. The header has the total download and upload speed.

![Downloads: active downloads, one waiting for a manual import, and a failed one](images/downloads.png)

- **Active** (`a`): every download in progress, newest first, and finished ones Sonarr or Radarr hasn't imported yet. Each has the show and episode (or season pack) or the film, its quality, the release name, which app sent it and which client has it; a progress bar; the percentage, size, speed and time left; and where it comes from: the indexer (from Sonarr or Radarr), the torrent's tracker, its seeds and peers, and whether it goes through the VPN. Why it's stuck shows under it: a stalled torrent, or Sonarr's or Radarr's reason for not importing (e.g. *Not an upgrade*). Downloads no app sent are marked *Manual*. With both clients on, **All**, **Torrents** or **Usenet** narrows the list.
- **Seeding** (`s`): finished torrents still in qBittorrent, with size, ratio, uploaded, upload speed, how long they've seeded and the tracker. A torrent Sonarr or Radarr grabbed shows the show and episode or the film it is, from their last 1,000 grabs each.
- **Wanted** (`w`): what Sonarr or Radarr still wants: **Missing** episodes (newest first) and films, or ones **Below target** (below their quality profile's cutoff). Unreleased films are marked *Not released yet*. **Search** asks the app to search your indexers for one; **Search all** (`S`) for the whole list, after asking, because many searches at once can hit private trackers' limits. `n` and `p` page through it.
- **Recent** (`r`): the last 50 imports and failed downloads from Sonarr and Radarr. **Search again** on a failed one asks the app to search for that episode or film again (not for a season pack: search for its episodes on the Wanted tab).

Click the title of a download, seeding torrent, wanted item or recent import that Sonarr or Radarr knows to see its [details](#media-details).

**Needs import:** Sonarr and Radarr hold some finished downloads for you to confirm instead of importing them, most often a release they matched only by its IMDb or TMDb ID because its name doesn't match the title (an original-language or alternative title, a different spelling, or a mislabelled release). The reason shows under it, e.g. *Found matching movie via grab history, but release was matched to movie by ID*. There's no setting to turn this off in the apps; it guards against importing the wrong film or episode. Two actions show the release name next to what the app matched it to, so you can judge:

- **Import…** imports it as that title, the same as the app's own Manual Import (files the app rejects, such as samples, are left out and listed). A torrent keeps seeding.
- **Wrong release…** blocklists the release and has the app search for another. The downloaded files stay in the client; remove them there when you no longer want to seed them.

dockarr also sends a [notification](#notifications) once for each download that starts waiting like this.

**Pause** and **resume** act on the download in its client. **Remove** asks first. It's offered only for downloads still in progress, or failed ones: it deletes what they've downloaded and never touches finished files or your library. A failed download Sonarr or Radarr sent shows **Retry…** instead, which removes it through the app, blocklists the release and searches for another. One Sonarr or Radarr sent is removed through that app, so it knows; *Don't grab this release again, and search for another* (on by default) blocklists the release. A download no app sent is removed in its client.

Times left are the clients' own estimates: a stalled torrent has none, and SABnzbd's is worked out in queue order. SABnzbd reports one speed for its queue, shown on the job it's downloading. dockarr signs in to qBittorrent with the app login. qBittorrent blocks an address after a few failed sign-ins, so after one failure dockarr says why and tries again only after ten minutes or once the login changes; **Settings → qBittorrent** sets it again. If a client can't be read, its downloads show Sonarr's or Radarr's numbers, which update about once a minute.

## Statistics

With Tautulli turned on, the **Statistics** page (`g c`) shows what's been watched on Plex. Everything comes from Tautulli's history, read with the API key dockarr gives Tautulli through its environment (`TAUTULLI_API_KEY`), so there's nothing to set up. Tautulli records plays from the moment it starts watching Plex, so the page says since when it has been collecting.

![Statistics over 7 days](images/statistics.png)

- **Range:** 7, 30 or 90 days, a year, all time, or **Custom** (`d`): pick a first and last day on the calendar (arrow keys move by day and week, Page Up and Page Down by month). Days and hours are in your browser's time zone. Long ranges chart weeks (over three months) or months (over two years) instead of days.
- **Plays or watch time** (`t`): what every chart measures. Watch time leaves out pauses.
- **Overview** (`o`): what's playing now; headline numbers (plays, watch time, users, titles, the share transcoded, the most streams at once); plays over time by media type (movies, TV, music, live TV); how they were streamed (direct play, direct stream, transcode); a weekday × hour heatmap; platforms; top users; the most watched and most popular movies, shows and artists with posters; and what was watched last.
- **Users** (`u`): everyone who watched in the range, sortable by any column (plays, watch time, titles, share transcoded, main platform, last played). Pick a user (or a bar in *Top users*) to see the Overview's charts for them alone, with their all-time totals. `b` goes back.
- **Media** (`m`): your libraries with what they hold and how much they're played, and the range's 25 most watched and most popular titles. Pick a library to see its own.
- **History** (`h`): every play, newest first, with poster, user, player, when, time watched, how far they got and how it was streamed. Filter by media type, user or text (`/`); `n` and `p` page through it.

Click a poster on the top lists, or a title in History (or in a top list's table), to see its [details](#media-details).

Every chart has a **Table** button that shows its numbers as a table. Hover a chart, or focus it and use the arrow keys, to read a period's breakdown. Posters are fetched from Plex through Tautulli, so the Plex token never reaches the browser.

The charts are built from up to 100,000 plays per range; a longer history shows a note and leaves the oldest out. Tautulli's top lists and the History tab filter by date in Tautulli's own time zone, so with the browser in another one their edges can differ from the charts' by a few hours.

## Media details

Clicking a film, show, episode or track on the Overview's *Playing now*, the Downloads, Statistics or Requests page opens its details. A request no other app has yet is described by Seerr. An eye appears beside a title, or over a poster, when you hover it or tab to it; `↵` opens it from the keyboard and `esc` closes it. Nothing opens a new tab until you choose an app.

- **The item:** poster, title (and episode, season or album), year, running time, content rating, genres, studio or network, ratings (IMDb, TMDB, Rotten Tomatoes, Metacritic, as each app has them), director and cast, and the summary (**More** shows all of it).
- **Open in:** buttons to open it in **Plex** (`p`), **Sonarr** (`s`) or **Radarr** (`r`), and **Seerr** (`e`) when someone requested it, each in a new tab. Only the apps that have it show: a film gets Plex and Radarr, an episode Plex and Sonarr (its series' page, as Sonarr has none per episode), music only Plex. Plex opens in its own web app at its address on your network; the others at their HTTPS name with Traefik on, else their port.
- **This episode:** when it aired, its file (quality, resolution, codecs, size), release group, and when it was grabbed and from which indexer.
- **In your library:** the Plex library it's in, its file, when it was added, and with Tautulli on, its plays, watch time and who watched it.
- **Sonarr:** whether the show is continuing or ended, whether it's monitored, its quality profile, the next episode, its size on disk, and each season's downloaded episodes against those aired.
- **Radarr:** whether the film is released and downloaded, whether it's monitored, its file, release group, quality profile, release date, and when it was grabbed.
- **Request:** who asked for it in Seerr, when, and its status.

Each section shows only when its app is on and has the item. An app that can't be read is named at the bottom. Live TV and downloads no app sent have no details. Answers are kept for two minutes.

## Requests

**Requests** (`g r`, shown while Seerr is on) lists what your Plex users asked for in Seerr, newest first, with each title's poster, who asked and when, and for a series which seasons. It opens on the ones **Waiting** for approval; **All**, **Downloading**, **Available** and **Failed** show the rest. **Approve** sends one to Sonarr or Radarr as Seerr does; **Decline** asks first. Made for a phone: it's on the bottom bar.

![Requests waiting for approval](images/requests.png)

Click a poster or title to see its [details](#media-details), even before it's approved.

New requests are also sent to your Discord and Pushover by Seerr itself, with Seerr's links (Settings → Notifications), along with when one is approved automatically, becomes available or fails.

## Storage

The Storage page (`g d`) shows:

- **Media share:** how much of the data share is used, how much is free, its size, and when it's full at the last month's rate. The size is what the apps see; with a quota on the NAS (as UniFi Drive sets one per share), it's the quota. The forecast is a straight line through the last 30 days, shown once there's a week of history and usage is growing.
- **The NAS** (with NAS monitoring on): its model and name, health, OS and storage app versions, CPU, memory and network, and each pool with its RAID level, state (healthy, scrubbing, syncing, repairing…, with progress), and how full it is. A pool the NAS never scrubs gets a note, since scrubbing finds silent errors; dockarr doesn't change it. Below that, a table of the disks: slot, model, pool, size, state, temperature, hours powered on, bad sectors and the NAS's health score. It's read once a minute (a Synology every 15 minutes, so its disks can sleep) and shows the last good reading when the NAS can't be read.
- **Share history:** the share's usage each day, with its size as a dashed line. Hover over it, or focus it and use the arrow keys, to read a day.
- **Not accepting writes:** a warning, from when the share stopped taking writes, while it doesn't (see [Self-heal](#self-heal)).
- **Scratch disk:** how full it is, against the levels at which downloads pause and resume.
- **Media share settings**, in the header, opens Settings → Media share: where the share is mounted, its folders, NAS monitoring and the alerts (the two levels at which you're [told](#notifications) the share or a NAS pool is getting full, the disk temperature to warn above, 55 °C by default, and for a NAS that has its own alerts, which of them to pass on). The scratch disk's levels are in Settings → Scratch disk.

With a NAS that has its own alerts (TrueNAS, Unraid), the NAS panel lists them, without the ones dismissed or read on the NAS. On Unraid the array is one pool (its parity check shows as its progress) and the cache another set of disks; a spun-down disk shows no temperature, and dockarr's readings don't wake it. On a Synology each volume is a pool, with its storage pool's RAID type; a disk not in use yet isn't a problem.

dockarr reads the share's usage once a minute inside an app that uses it (Sonarr, Radarr, qBittorrent…), so the share shows once one of them runs. On a Mac it reads the folder directly. It stores one reading per day, and only reads: nothing on the share is changed.

## Backups

**Backups** (`g b`; on a phone, through Search) keeps a copy of every app's data and dockarr's own database.

![Backups](images/backups.png)

- **Daily**, at 4am by default: each app is stopped for the moment its folder is read, so its databases are consistent, then started again. An app other apps share the network of (gluetun) is read while it runs. dockarr's database is copied while it runs.
- **What's left out:** caches, logs and artwork the apps download again (Plex's *Metadata* and *Media*, Sonarr's and Radarr's *MediaCover*, the apps' own *Backups* folders).
- **Where:** on this server in `/opt/dockarr/backups/<app>/`, and a copy in `backups/dockarr/` on the data share (change or turn off the copy in *Schedule*). The newest 7 of each app's are kept in both places; older ones are removed. dockarr never touches other files in those folders.
- **Encrypted copies (optional):** turn on **Encrypt the copies** and set a **passphrase** (at least 12 characters) in Settings → Backups, and the copies on the share are encrypted with it in [age](https://age-encryption.org)'s format, named `<backup>.age`. The backups on this server aren't, so restoring from the page doesn't need the passphrase. To use a copy after losing this server, decrypt it with `age -d -o sonarr-20261208-040000.tar.gz sonarr-20261208-040000.tar.gz.age` (it asks for the passphrase), put it in `/opt/dockarr/backups/<app>/` on the new install, and restore it from the page. Keep the passphrase somewhere other than this server; without it the copies can't be read. A new passphrase applies to new copies only.
- **Back up now** (`b`) backs up everything; **Back up** on a row backs up that app only.
- **Restore…** lists an app's backups. Restoring one backs up the app's current data first (so you can go back), stops it, puts its folder back as it was, keeps what backups leave out, and starts it again. Anything the app did since that backup is undone.
- A backup that fails is sent as a [notification](#notifications).

**dockarr's own database** isn't restored from the page, since dockarr is using it. To restore it, stop dockarr, copy `dockarr-<time>.db` over `/opt/dockarr/dockarr.db`, and start it. Its secrets are sealed with `/opt/dockarr/secret.key`, which isn't backed up (a copy next to the database would unseal them): keep your own copy of it somewhere safe.

## Self-heal

Every minute dockarr repairs what commonly breaks a running stack after a VPN blip or a restart. It only acts once it has confirmed the cause is gone, and the Overview lists what it did.

| What | When | What dockarr does |
|---|---|---|
| VPN server | The VPN connects and no server is pinned | Pins that server, so the exit IP stays the same across restarts |
| | The pinned server has had no tunnel (or, with ProtonVPN and PIA, no forwarded port) for 5 minutes, left gluetun's list, or isn't in your locations any more | Moves to another server (with port forwarding, where the provider gives it): in your locations, or else the same country or region, the same city first. At most once every 15 minutes, never while this machine itself is offline, and never back to a server that failed in the last day |
| Apps' network | qBittorrent or SABnzbd, routed through the VPN, is attached to a gluetun that was replaced or restarted | Recreates it on gluetun's network |
| qBittorrent's port | It's on `lo` or a port other than the forwarded one | Sets the VPN's interface and port |
| Stalled torrents | A torrent has no working tracker | Asks its trackers again: at once after the VPN recovers, otherwise at most every 30 minutes |
| Sonarr and Radarr | qBittorrent is on backoff ("unavailable due to failures") but answers | Tests it, which clears the backoff (at most every 10 minutes) |
| | A Prowlarr indexer is on backoff, but Prowlarr has it working | Tests it (at most hourly) |
| Prowlarr | A tracker is on backoff | Tests it at most every 6 hours. If it fails to sign in, dockarr stops testing it, because more failed logins could lock the account, and shows it in red: check its login in Settings → Indexers |
| Live TV channels | Tunarr or Dispatcharr has a channel Plex hasn't seen before, and its guide has it | Turns it on in Plex and reloads the guide. Channels you turned off in Plex stay off. A new channel the guide lacks is looked at again within the hour, or as soon as the channels change |
| Scratch disk | The scratch disk is at the *pause* level (85% by default) | Pauses every unfinished download in qBittorrent and SABnzbd (downloading, stalled or queued), and any that arrive while it stays that full, and [tells you](#notifications). Seeding isn't touched. Below the *resume* level (70%) it resumes exactly the ones it paused; ones you paused stay paused. It remembers them across restarts, and never deletes anything. Settings → Scratch disk shows how many are paused |
| Share writes | The share doesn't take an empty test file within 30 seconds (checked every 5 minutes): the NAS answers reads but its writes hang, and every app writing to it hangs too | Pauses every unfinished download in qBittorrent and SABnzbd, and any that arrive while it stays stuck, and [tells you](#notifications) what to check. The Overview, the top bar and the Storage page show the share as not accepting writes. Once a test file goes through, it tells you and resumes exactly the ones it paused, except any the scratch guard still holds |
| Media share | The share is at the warning level (85% by default), and again at the full level (95%) | Nothing: it [tells you](#notifications), with the free space and how long it lasts at the last month's rate, and again once it's back below the warning level |
| The NAS | With NAS monitoring on: a pool degraded, repairing or failed; a disk not healthy, scored under 5 of 5, with bad or uncorrectable sectors or risks, or hotter than the limit; a pool over the share's levels; a scrub that found errors; the NAS's own alerts at the level you chose; the NAS refusing the API key or password, or unreadable for 5 minutes | Nothing: it [tells you](#notifications) once per pool or disk (again if what's wrong changes), and when it's OK again. A refused key isn't tried again until you change it |
| Apps' health | An app that's on has been unhealthy (its health check fails) or kept restarting for 2 minutes. An app you stopped isn't counted | Nothing: it [tells you](#notifications), and again when the app works again. If it's Gluetun, the VPN is down |

A test that fails makes Sonarr, Radarr and Prowlarr wait longer before trying again, which is why dockarr tests only when the dependency works. Self-heal never applies stack changes. When it moves the VPN, gluetun switches live and the new server is written into `compose.yaml`, so a restart keeps it. While dockarr is stopped the stack keeps running; it just isn't repaired. It pauses while a setup task runs. How each repair works is in [architecture](architecture.md#self-heal).

### Notifications

dockarr sends what it can't fix to Discord, Pushover or both (Settings → Notifications):

- a problem the self-heal job can't fix (red on the Overview),
- an app that stays unhealthy or keeps restarting, and the VPN going down,
- the media share getting too full, and problems with the NAS's pools and disks,
- a download Sonarr or Radarr holds for you to [import or reject](#downloads), once each,
- and, once something of that app works again, that it's over.

With Seerr on, Seerr sends new requests (and when they're approved automatically, available or failed) to the same Discord webhook and Pushover keys; dockarr sets up its Discord and Pushover agents. Request types you change in Seerr are kept.

Each problem is sent once while it lasts, not every minute. Turn on **Also tell me what dockarr fixes by itself** to hear about each repair too; on Pushover those are quiet. A message that can't be delivered is logged, and the event is on the Overview anyway. The webhook and keys are secrets: encrypted, never shown again, and the webhook must be one of Discord's.

## Apps

![The Apps page: every container, and a new dockarr release to install](images/apps.png)

- **Apps** lists every container with status, CPU, memory, image and published ports. The icons in the **Open** column, at the right of the table, open the app's web UI in a new tab: ↗ at its port, the padlock at its HTTPS name, and the globe at its public address, when it has them.
- **Table** or **Cards** (`v`, remembered per browser): on narrower screens the table leaves out image and ports, and on a phone the status text and memory too (the light still shows the status). Cards show everything, with live CPU and memory graphs, and never need sideways scrolling.
- Press `/` to filter by name or image, and `Esc` to clear the filter.
- **Check for updates** (`c`) looks for newer versions now; apps with one are marked *update*.

### Updates

dockarr pins every app to an exact version. Every 12 hours (and with **Check for updates**) it reads each app's versions from its image registry and finds the newest of the same kind: `4.0.20.3014-ls8` can become `4.0.21.3020-ls9`, never `latest`, `develop` or a beta. A [notification](#notifications) lists new ones, once each. LinuxServer's images also get weekly rebuilds of the same app version (the `-ls` number), which count as updates.

**dockarr itself:** the same check looks for a newer dockarr release, and the notification includes it. On a Linux install from the release images (the installer's default), the Apps page shows **Update dockarr…**: dockarr downloads the new release and restarts in a minute or two, while your apps keep running. Nothing in the stack changes until you apply it on the Stack page, if the new release changes it. *The last dockarr update* under it shows how the last one went. On a Mac, or an install built from source, it says to run the installer again instead.

Nothing updates by itself. On the app's page, **Update to …** (`u`) backs up its data, moves it to the new version and recreates it; a version whose first number changes is flagged, since that usually means bigger changes. **Roll back** (`b`) undoes the last update. When a later dockarr pins a newer version than the one you updated to, dockarr's wins.

Selecting an app opens its detail page:

![Sonarr's page: live logs, resources and an update waiting](images/app.png)

| Tab | Contents |
|---|---|
| **Logs** (`1`) | The last 500 lines, then new lines as they arrive. Filter text with highlighted matches, level chips (info, warn, error, debug), follow (`f`), wrap (`w`), full width (`x`, the arrows button), and download. Scrolling up pauses follow. While a filter or a level hides lines, the filter box turns orange with a match count and a clear button, and the chosen level's chip takes its colour; switched-on toggles are orange too. |
| **Info** (`2`) | Networks, published ports, restart policy, and mounts |
| **Settings** (`3`) | The app's own settings, the same as on the Stack page. A pending change shows with **Apply** (`a`) for just this app, and settings not yet sent to the apps with **Connect apps** (`w`). When a changed name waits on Traefik, **Apply Traefik** applies it. Below the settings: the app's **Setup** panel and its **names** (see [Settings tools on the app pages](#settings-tools-on-the-app-pages)) |

- The **Resources** panel shows live CPU and memory graphs, with memory against its limit. On a phone, it and the container details come above the logs.
- **Wide** (`x`) on the logs gives them the full window width and moves the side panels below them. Press it again, or **Narrow**, to go back. The choice is remembered in this browser.
- **Open ↗** (`o`) opens the app's own web UI in a new tab, on the host port set for it on the Stack page (qBittorrent's is published by gluetun). The link always uses `http://`, since the apps don't serve HTTPS.
- With your domain set up, the app's HTTPS name (`h`) and, for Seerr with public access on, its **Public address** (`p`) open the same way.

### App actions

| Button | Key | What it does |
|---|---|---|
| **Start** / **Stop** | `s` | Starts a stopped container, or stops a running one (after you confirm). dockarr won't stop itself. |
| **Restart** | `r` | Restarts the container after you confirm. |
| **Update to …** / **Pull image** | `u` | Stack apps only. With a newer version found (see [Updates](#updates)), updates to it: dockarr backs up the app's data, switches it to the new version and recreates it, showing the output live. Otherwise pulls the pinned image again and recreates the container. |
| **Roll back** | `b` | After an update: puts the app's data back as it was just before (backing up the current data first) and returns it to the version it had. |

Start, stop and restart work on any container. qBittorrent (and SABnzbd, when you route it through the VPN) runs inside gluetun's network, which Docker ties to one gluetun container. So restarting or starting gluetun recreates gluetun and qBittorrent together, and if qBittorrent won't start because gluetun was replaced, dockarr recreates it so it joins the current gluetun. Update is only shown for apps in the `dockarr-stack` project, because dockarr owns their definition. A stack app you stop stays stopped, even across reboots (`restart: unless-stopped`), until you start it or apply the stack.

## Stack

**Stack** (`g t`) is where you choose which apps make up your media stack and how they are set up. dockarr writes the result as a normal compose project, `dockarr-stack`, in `/opt/dockarr/stack/` on the host.

### Choosing and configuring apps

- A menu on the left groups the apps by role (VPN, download clients, indexers, library, media server, Live TV, subtitles, requests, domain and remote access, monitoring, automation), with how many of each are on, and a mark where changes are pending or something needs fixing. `.` and `,` move to the next and previous group. On a phone the menu is a row of tabs.
- Each row shows whether the app is deployed, its image and version, and any pending change.
- The switch on each row turns an app on or off. SABnzbd, Plex, Traefik, the Cloudflare tunnel and the Live TV apps are off by default; everything else is on. The Live TV group also has **All of Live TV**, which turns its three apps on or off together.
- **Settings** on a row opens that app's settings, including its published ports. Fields marked *required* must be filled before the app can be applied (for example gluetun's WireGuard private key). Fields that don't apply to what you chose are hidden, e.g. gluetun shows only the login fields its provider and connection need.
- Secret fields (keys, tokens, passwords) are never shown again after saving. They show *saved*; type a new value to replace one, or **Clear** to remove it. Some secrets, such as Recyclarr's API key, are generated for you.
- Settings every app shares (folders, the app login, the domain, Plex, notifications, backups…) are on the [Settings](#settings) page, not here; the page links to it.
- Every app with a web UI has a **Subdomain** setting, its name on your domain (default: its ID, e.g. `sonarr`). After changing one, apply Traefik, which serves the names, and sync DNS (see [Names and DNS](#names-and-dns)).

Changes are saved as you make them, but **nothing happens to running containers until you apply**.

### Review and apply

![Review changes: an update to Bazarr and its compose.yaml diff](images/stack.png)

- The header shows how many changes are pending. **Review & apply** (`a`) shows each change (add, update, remove, or secrets only), anything that needs fixing first, and the exact `compose.yaml` diff. Secret values are never shown in the diff.
- **Connect apps** (`w`) appears when settings changed that make no compose change (see [App wiring](#app-wiring)); the header then says *settings to send*.
- **Sync DNS** (`y`) appears when Cloudflare is out of step with the apps' names; the header then says *DNS to sync*. **Review & apply** lists the same DNS changes under *Cloudflare DNS* and applies them after the stack.
- **Apply all** applies every pending change. An app's own **Apply** button applies just that app, plus any app it depends on that isn't deployed yet (applying qBittorrent also deploys gluetun).
- The output of `docker compose` streams into a dialog. You can close it; the apply carries on. When the apply touches an app dockarr connects (Sonarr, Radarr, Prowlarr, Bazarr, qBittorrent, SABnzbd, FlareSolverr, qbit_manage, Cleanuparr, Recyclarr, Seerr, Tunarr, Dispatcharr, MediaMTX), dockarr then [wires the apps](#app-wiring) again, in the same output.
- Turning an app on or off, or changing a subdomain, also changes Traefik's routes (a config file in its app data), so Traefik shows a pending change too.
- Compose only recreates containers whose definition changed, so applying one app doesn't restart the others. The exception is qBittorrent: applying or updating gluetun includes it, because it must follow gluetun's network.
- Turning an app off and applying stops and removes its container. Its app data in `/opt/dockarr/appdata/<app>` is kept.
- If an apply fails, the previous files are restored and the change stays pending, so you can fix it and try again.
- Only one apply runs at a time.

### Names and DNS

Each app's name on your domain (its **Subdomain** and **Other names**, dockarr's and Plex's names in Settings → Domain and Settings → Plex) needs a record in Cloudflare. Once a domain is set up, a setup step that deploys an app with a name (e.g. **Deploy and connect** on the Live TV step) adds its records itself, as **Review & apply** does. dockarr compares them whenever the Stack page or an app's page is open, and offers **Sync DNS** where they differ: on the Stack page (`y`), in **Review & apply**, on Traefik's and cloudflared's pages (every name), and on each app's page (its own names). Syncing:

- adds a record for each new name and updates dockarr's own records that point somewhere else (after the server's LAN address changes, or a name moves to or from the tunnel);
- points the Cloudflare tunnel at Seerr's current public names, once public access is set up (cloudflared's page offers **Set up public access** until it's connected);
- removes dockarr's own records for names no app uses any more (a renamed subdomain, a removed alias, an app turned off), but only those still pointing at this server or its tunnel;
- restarts nothing. Traefik serves the names, so apply it too when it shows a pending change; an app's page offers **Apply Traefik** for that.

It never touches records dockarr didn't create: a name with someone else's record shows *in the way*, and you can tick it and **Replace** it from the same DNS records table, after a confirmation, as in [Settings → Domain](#domain).

### Settings tools on the app pages

Everything the Settings sections do for an app is also on its **Settings** tab and on its row on the Stack page. The **Settings** panel shows the section that sets up the app, with its actions and checks (the app's own checks, when the step has them), and a link to the whole step:

| App | What its page offers |
|---|---|
| gluetun | The VPN's live status, **Connect**, **Test kill switch**, **Switch server** |
| qBittorrent | **Deploy and configure** (its login and folders), **Sync port** |
| SABnzbd | **Deploy and connect** |
| Sonarr, Radarr, Bazarr, the helpers | **Deploy and connect** for the apps |
| Prowlarr | The indexers: add, edit, test, remove, with **Sync now** when one hasn't reached Sonarr or Radarr |
| Plex, Tautulli | Sign in with Plex, choose the server, **Set up Plex** |
| Seerr | **Set up Seerr**, its names and the tunnel's status |
| Traefik, cloudflared | Every name's DNS records, **Sync DNS**, and for cloudflared the tunnel's status and **Set up public access** |

Checks run when you press **Run checks**, and after each action. One setup task runs at a time, wherever it was started; the others wait. The panels don't take keyboard shortcuts, so the page's own keys keep working; Tab reaches every button.

### Editing the stack by hand

`/opt/dockarr/stack/compose.yaml` is readable and works with plain `docker compose` from that folder (for example `docker compose ps` or `docker compose logs sonarr`). dockarr overwrites it on the next apply, so make lasting changes through dockarr. Secrets are in `stack/secrets/<app>.env`, readable only by root.

## Keyboard shortcuts

Press `?` anywhere to see the shortcuts active on the current screen. Every shortcut has a clickable equivalent. These work on every page:

![The command palette over the Overview](images/palette.png)

| Keys | Action |
|---|---|
| `⌘K` / `Ctrl K` | Command palette: jump to any app or page, change preferences, sign out |
| `g o` / `g a` / `g q` / `g c` / `g r` / `g d` / `g b` / `g t` / `g s` / `g u` | Go to Overview / Apps / Downloads / Statistics / Requests / Storage / Backups / Stack / Settings / Account |
| `1`–`9` | Focus a numbered panel |
| `[` | Collapse or expand the sidebar |
| `L` (`⇧L`) | Switch light or dark mode |
| `?` | Show all shortcuts |
| `Esc` | Close a dialog or clear a filter |

Page-specific keys (lists, tabs, actions) are shown on their buttons and in tooltips, and listed in the `?` overlay.

## Account

**Account** (`g u`, or the account menu) has four panels:

- **Appearance**, saved per browser:
  - **Mode:** *System*, *Light* or *Dark* (the default; [light](images/overview-light.png)). *System* follows your device's setting. `L` or the account menu switches between light and dark.
  - **Theme:** dockarr (graphite and orange, the default), Nord, Solarized, Dracula or Gruvbox. Each card previews the theme in the current mode, and each theme has a light and a dark version. The command palette can switch themes too.
  - **Density:** *Comfortable* or *Compact*. Compact tightens spacing and type so more fits on screen.
  - **Sidebar:** expanded, or icons only.
- **Account:** who is signed in, with **Sign out**, and **Sign out other sessions**, which signs you out of every other browser and device (this one stays signed in).
- **Password:** change it by entering the current one and the new one twice (at least 8 characters). Wrong current passwords count towards the sign-in lockout. Changing it signs you out everywhere else.
- **Passkeys:** see [Passkeys](#passkeys).

## On a phone

On narrow screens, the sidebar becomes a bottom tab bar (Overview, Apps, Queue, Stats, Requests, Settings, Search; the pages whose services are off are left out, and Storage, Backups and Stack are reached through Search), the header keeps only the app count and the account menu, and tiles and tables reflow to fit, so pages don't scroll sideways. Everything available on desktop works on mobile. Buttons, tabs and switches are at least 40 pixels tall on touch screens, so they're easy to tap.

<p><img src="images/overview-phone.png" width="240" alt="Overview on a phone"> <img src="images/downloads-phone.png" width="240" alt="Downloads on a phone"> <img src="images/settings-phone.png" width="240" alt="Settings → VPN on a phone"></p>

**Add it to your home screen** to open dockarr like an app, full screen with its own icon: on an iPhone or iPad, Safari → Share → **Add to Home Screen**; on Android, Chrome's menu → **Install app** (or **Add to Home screen**). It's the same web page, not an App Store app, and it needs your phone to reach dockarr as usual (your network or VPN). Android installs it properly only over HTTPS (dockarr's name on your [domain](#domain)); at `http://<ip>:8484` it adds a bookmark instead.

- **Settings:** a menu at the top picks the step or section (with its status light), and DNS records show as stacked blocks instead of a table.
- **Statistics:** the range buttons share the full width evenly; **Custom** and *Plays*/*Watch time* share the row below.
- **Apps:** see *Table* or *Cards* above; on an app's page, resources and container details come first.
- **Backups:** each app's row stacks its name, latest backup, size and buttons instead of a table.
- **Downloads → Wanted:** the table scrolls sideways inside its box when it doesn't fit.
- **Key hints:** on touch-only devices (phones and tablets with no mouse) the keyboard shortcut hints are hidden.

## Lost the admin password

If you have a passkey, sign in with it and change the password on the [Account](#account) page. Otherwise, give the account a new random password from the machine dockarr runs on:

```sh
sudo docker exec dockarr /dockarr passwd admin
```

On a Mac: `DOCKARR_CONFIG_DIR=~/dockarr-data ~/dockarr/bin/dockarr passwd admin`.

It prints the new password and signs the account out everywhere. Sign in with it, then change it on the Account page.

## Reporting problems

When something doesn't work, these help:

- **dockarr's log:** `sudo docker logs --tail 200 dockarr` on Linux, `tail -200 ~/dockarr-data/dockarr.log` on a Mac. The first line after a start (`dockarr listening`) shows the version.
- **An app's log:** its page in dockarr, then **Logs**. Download it from there.
- **What a setup step did:** its output panel shows what dockarr did and any error.
- **Is the stack healthy?** `cd /opt/dockarr/stack && sudo docker compose ps`.

Open an issue at <https://github.com/empus/dockarr/issues> with what you did, what you expected and the logs. Remove API keys, passwords and addresses you'd rather not share first.
