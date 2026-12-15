# Management

A tour of dockarr's pages and what you can do on each. [Reference](reference.md) has the full detail: each Settings step, how the apps are wired together, the quality profiles, self-heal and the Stack page.

Every action has a button, and most have a keyboard shortcut shown on the button or in its tooltip. Press `?` on any page to list them.

## Signing in

- **First visit:** create the admin account with the one-time **setup code** the installer printed, and dockarr opens the setup wizard. The code is also in `setup-code` in the data folder (`sudo cat /opt/dockarr/setup-code`) until the account exists.
- **Sessions** last 30 days per browser.
- **Passkeys** (Touch ID, Face ID, Windows Hello, a phone or a security key) work at dockarr's address on your domain, or another HTTPS address ([setup](installation.md#https-and-passkeys)). Add them on the [Account](#account) page.
- **Lockout:** 5 failed sign-ins from one address lock it out for 15 minutes.

## Overview

![The Overview](images/overview.png)

The landing page (`g o`) shows at a glance:

- **Updates available:** a banner when the last check found newer versions of the apps or of dockarr, with **Update all** and **Update dockarr…** for admins.
- **Headline numbers:** apps running, the apps' and the machine's CPU and memory, and network traffic. Cards turn amber or red when they stay busy.
- **Status cards:** the VPN (exit IP, location, forwarded port), the media share (how full, and when it'll be full), the NAS's health, downloads, and public access to Seerr.
- **Needs attention:** the problems and warnings open now (see [Events](#events)); hidden when there are none.
- **Playing now:** what Plex is streaming, and how (direct play or transcode).
- **Self-heal:** what dockarr fixed by itself, and anything it couldn't.
- **Services:** a tile per app with live CPU and memory. Click one for its page; the corner icons open the app's own web UI.

The header on every page has search (`⌘K`), the running count, CPU, memory, traffic, the share's fill level, the Plex streams playing, and a bell with the number of new problems since you last opened [Events](#events).

## Settings

![Settings → VPN: the step's settings in stages, the live connection and its checks](images/settings.png)

**Settings** (`g s`) sets up the whole stack, one step per part. Until setup is finished, **guided setup** walks through the steps in order; after that they're sections you can open any time. Pages that show an app's data (Downloads, Statistics, Requests) say when that app isn't running yet, with the way to start it, instead of an error.

Each step explains what it does, asks for its settings in small stages, then runs its action (such as **Connect** or **Deploy and connect**) and **checks** it against the real host: green is OK, amber a warning, red a failure. A problem one of the step's buttons can fix shows that button under it. **Run checks** (`c`) works at any time, so Settings doubles as a health check.

| Section | Steps |
|---|---|
| **This machine** | Services (pick the apps), Host (time zone, the app login), Scratch disk, Media share (an NFS or SMB share on a NAS, or a local disk; its folders; NAS monitoring) |
| **Downloads** | VPN, qBittorrent, Usenet (SABnzbd), Indexers (private and public trackers and Usenet indexers, through Prowlarr) |
| **Library** | Apps (Sonarr, Radarr, Bazarr and the helpers; the quality profile, with optional 4K and anime profiles; seeding limits, with optional per-tracker overrides; subtitle languages), Plex, Live TV, Requests (Seerr) |
| **Access & alerts** | Domain (HTTPS names and the Cloudflare tunnel), Notifications (Discord, Pushover), Backups |

Steps for apps you turned off are skipped. dockarr connects the apps to each other itself; the one thing left to you is adding indexers. [Reference](reference.md#settings-steps) explains every step.

**Your existing files are safe.** dockarr uses the folders you already have, matching names in any case, and only creates what's missing. It never moves, deletes or changes the owner of files it didn't create, and never touches DNS records it didn't make.

## Downloads

![Downloads: one waiting for a manual import, a failed one, and those in progress](images/downloads.png)

**Downloads** (`g q`) shows qBittorrent and SABnzbd live, with what Sonarr and Radarr make of each download.

- **Active:** downloads in progress, and finished ones not imported yet, with why they're stuck. **Pause**, **Resume** and **Remove** act on them.
- **Seeding:** finished torrents, with ratio and seed time.
- **Wanted:** missing episodes and films, or ones below their quality target. **Search** looks for one, **Search all** for the lot.
- **Recent:** the last imports and failures. **Search again** retries a failed one.

**Needs a look** on the Active tab shows only the downloads that are stalled, failed or held for an import; the Overview's "need a look" count links there. **Find** (`/`) narrows Active and Seeding to a title or release name. **List** or **Cards** (`v`) and **Posters** change how every tab looks, and are remembered in this browser. Long lists show 50 at a time and add more as you scroll.

When SABnzbd's whole queue is paused, the page says so, and why when SABnzbd paused itself because its download folder ran low on space; [self-heal](reference.md#self-heal) resumes it once there's room.

**Needs import:** Sonarr and Radarr hold a release for you to confirm when they matched it only by its IMDb or TMDb ID, because its name doesn't match the title. dockarr shows the release next to what the app matched it to. **Import…** imports it as that title; **Wrong release…** blocklists it and searches for another. You get a [notification](#self-heal-and-notifications) for each.

**Retry…** on a failed download removes it, blocklists the release and searches for another.

**Files missing** means qBittorrent can't find a torrent's files any more: they were moved or deleted outside it, for example after Sonarr or Radarr upgraded the episode or film. **Recheck** has qBittorrent check its files on disk again, so it seeds again once they're back. **Remove…** (×) takes the torrent off qBittorrent's list without deleting anything, since its files are already gone.

**Clear…** is on a finished download Sonarr or Radarr finds nothing to import from, usually a season pack with fewer episodes than the season: it imported what was there, emptied the folder, and keeps waiting for the rest. The card says how many episodes it imported. Clear takes it off the app's queue; nothing is deleted, blocklisted or searched for. Unmonitor the missing episodes in Sonarr unless you want it to search for them. Self-heal clears such a download by itself once every episode it was for is in the library.

Click any title to see its details: poster, ratings, its file, plays, and buttons to open it in Plex, Sonarr, Radarr or Seerr.

## Calendar

![The Calendar's week: episodes and films due, marked Downloaded or Missing](images/calendar.png)

**Calendar** (`g k`) shows what Sonarr and Radarr expect: monitored episodes with their air time, and films on each of their release dates, in cinemas, digital and physical. **Week** (`w`) shows a week, a column a day; **Month** (`m`) shows the whole month from Monday, each title on a line with a green mark once downloaded and an amber one when missing. On a narrow screen both become a list of days, and the month lists only days with something on. The calendar remembers which view you last used in this browser. In the week view each title is marked **Downloaded** once it's in the library, or **Missing** when its date has passed without it. **Previous** (`p`), **This week** or **This month** (`t`) and **Next** (`n`) move a week or a month at a time, and **TV** or **Films** shows only one app. Times are in your browser's time zone. Click a title to see its details.

## Add

![Add: search results for a show, and the shows Sonarr monitors](images/add.png)

**Add** (`g n`) finds a show or film and puts it in Sonarr or Radarr, which search your indexers for it at once and send what they find to qBittorrent or SABnzbd. Pick **TV** (`t`) or **Films** (`f`), type a title (`/` jumps to the box) and press **Enter**. Shows come from TheTVDB through Sonarr, films from TMDB through Radarr; `tvdb:ID`, `tmdb:ID` and `imdb:ID` find one exactly. **Quality** is the profile to download in, dockarr's own by default, and for a show **Get** says which episodes: all, only new ones, the first season or the latest. **Add to Sonarr** or **Add to Radarr** adds it, monitored, in the app's first library folder. What's already in your library says so; click its title to see its details. Below, **Monitored shows** or **Monitored films** lists what Sonarr or Radarr is watching for, by title: a show's episodes on disk out of those aired and its next one, a film **Downloaded**, **Missing** or not out yet. Type in its filter to narrow it, and click a title for its details. **Stop** (operators) asks first, then tells Sonarr or Radarr to stop watching for that title: it stays in the library with its files, and you can monitor it again in the app. Adding needs an operator or admin. It's on the phone's bottom bar, so you can add something from the sofa.

## Requests

![Requests waiting for approval](images/requests.png)

**Requests** (`g r`, with Seerr on) lists what your Plex users asked for. **Approve** sends a request to Sonarr or Radarr; **Decline** asks first. A failed request has **Retry**, which sends it again, and **Remove**, which deletes the request from Seerr (anything already downloaded stays). An approved request shows **Downloading** while Seerr sees it downloading, and **Not in Plex yet** while it waits for Plex, for example when Radarr found the film already on the share and so never told Plex; [self-heal](reference.md#self-heal) asks Plex to scan that folder. It's on the phone's bottom bar, so you can approve from anywhere on your network.

## Statistics

![Statistics over 7 days](images/statistics.png)

**Statistics** (`g c`, with Tautulli on) shows what's been watched on Plex: plays and watch time over time, how they were streamed, when people watch, top users and titles, and the full history. Pick a range, or a user or library to narrow it. Every chart has a **Table** view.

## Storage

**Storage** (`g d`) shows how full the media share is, its history, and when it'll be full at the current rate. With NAS monitoring on, it also shows the NAS's pools and disks: health, RAID state, temperatures and bad sectors. The scratch disk's level is there too, and the **system disk**: the disk holding dockarr's data and Docker's images, with what the apps' images and backups use. **Free up space** (admins) removes old versions of the apps' images; self-heal does that by itself past 85% full.

## Backups

![Backups](images/backups.png)

**Backups** (`g b`) backs up every app's data and dockarr's own database, every day at 4am by default.

- **Where:** `/opt/dockarr/backups/<app>/`, with a copy on the media share (optionally encrypted). The newest 7 of each are kept.
- **Back up now** (`b`) backs up everything, and **Back up** on a row backs up one app. **Backup settings** opens the schedule, how many to keep and the copy on the share.
- **When one fails**, it stays open in [Events](#events) until a backup works, as well as being [sent](reference.md#notifications). An app the backup stopped is started again, and the backup fails, saying so, if it won't start. The copy to the share gives up after 2 hours if the share stops answering.
- **Restore…** puts an app's data back from a backup, after backing up what it has now.
- **dockarr's own database** is restored by hand: stop dockarr, copy `dockarr-<time>.db` over `/opt/dockarr/dockarr.db`, and start it. Keep your own copy of `/opt/dockarr/secret.key`, which isn't backed up.
- **Encrypted copies:** to use one on a new install, decrypt it with `age -d -o <file> <file>.age` (it asks for the passphrase), put it in `/opt/dockarr/backups/<app>/` and restore it from the page.

## Apps

![The Apps page: dockarr's containers, and a new dockarr release to install](images/apps.png)

**Apps** (`g a`) lists dockarr's containers (dockarr itself, the stack's apps, and a Plex server on this machine) with their status, CPU, memory, image and ports, as a table or cards (`v`). Filter with `/`. Other containers on the machine aren't shown, counted in the top bar's totals, or touched.

**Updates:** every app is pinned to an exact version. Every 12 hours dockarr looks for newer ones and tells you: once on Discord, Pushover and IRC, in a banner on the Overview, and in [Events](#events). Nothing updates by itself: **Update to …** on an app's page backs up its data first, and **Roll back** undoes it. **Update all** (`U`, admins) updates every app with a newer version in one go, with its progress live: new versions download in the background after each check (or first, if they haven't yet) while everything keeps running, then the apps update one at a time, the VPN first, and it stops at the first that fails.

**Updating dockarr:** when a new release is out, **Update dockarr…** (here or on the Overview) installs it (on Linux, installed from the release image). Only dockarr restarts; your apps keep running. Otherwise, run the installer again.

![Sonarr's page: live logs, resources and an update waiting](images/app.png)

An app's page has its live **Logs** (filter, levels, follow, download), its container **Info**, and its **Settings**, with the setup actions and checks for that app. **Start**, **Stop**, **Restart** and **Open** are in the header. See [App pages](reference.md#app-pages).

## Logs

![Every app's log in one place](images/logs.png)

**Logs** (`g l`, operators and admins) shows every app's log in one place, live and in time order: the stack's containers and dockarr's own, the last 200 lines of each to start. Filter by text (`/`), level, or app (pick one, or click an app's name on a line), pause with **Following** (`f`), wrap long lines (`w`), or download what's shown.

## Events

![The event log](images/events.png)

**Events** (`g e`, or the bell) is dockarr's event log, kept for 90 days:

- **Open:** what's wrong now. An app that stays unhealthy or keeps restarting, what self-heal couldn't fix, and the errors and warnings Sonarr, Radarr and Prowlarr show on their own health page and SABnzbd's warnings from the last hour (read every 5 minutes), and the failed checks of a finished Settings step (dockarr re-runs them every day, the hour after the backup, and after every upgrade), such as a certificate that didn't renew. Each closes by itself once it's over, and links to where it's fixed: the Settings step whose check failed, the app's page, Storage, Backups or Downloads. Operators can **Dismiss** one, which hides it until it's reported again. When dockarr can put a failed app check right on its own, admins get **Fix**. It changes only that setting in only that app (for now an app's download category or recycle bin folder): it lists the change first (for example `qBittorrent category movies-radarr → movies`), makes it once you confirm, and checks the app again, failing if the problem is still there. Nothing else in that app or any other changes. Nothing is fixed automatically: if you changed a setting in an app on purpose, change it in dockarr instead. Other problems link to their Settings step.
- **All:** everything reported, open or over, with what self-heal repaired and the new versions found.
- **Changes** (admins): what each person changed in dockarr (an action, its address, and whether it worked), never what they typed.

Pick an app, or click its name on a line, to see only its events. Opening the page clears the bell. Apps with open problems or warnings get a badge on the Overview, Apps and Stack pages.

## Stack

![Review changes: an update to Bazarr and its compose.yaml diff](images/stack.png)

**Stack** (`g t`) is where you turn apps on or off and change their settings. Nothing changes on the running containers until you **Review & apply** (`a`), which shows each change and the exact `compose.yaml` diff (secrets are never shown) before applying it. Applying one app doesn't restart the others. Settings that reach the apps without a compose change (folders, seeding limits…) show **Connect apps** (`w`) instead, with the change to qbit_manage's `config.yml` as a diff.

The result is a normal compose project, `dockarr-stack`, in `/opt/dockarr/stack/`, so `sudo docker compose ps` and `logs` work there. dockarr overwrites it on the next apply, so make lasting changes in dockarr. See [Stack](reference.md#stack).

## Self-heal and notifications

Every minute, dockarr repairs what commonly breaks a running stack: the VPN on a failing server, qBittorrent's forwarded port, apps that lost the VPN's network, stalled trackers, Sonarr and Radarr giving up on a working download client or indexer, and SABnzbd pausing itself when its download folder ran low on space. It pauses downloads when the scratch disk is nearly full or the share stops taking writes, and resumes them afterwards. It never deletes anything or applies stack changes. The Overview lists what it did, and [Events](#events) keeps it. See [Self-heal](reference.md#self-heal).

dockarr tells you on **Discord**, **Pushover** or both (Settings → Notifications) about what it can't fix:

- an app that stays unhealthy;
- the VPN going down;
- the share getting full;
- NAS problems;
- downloads that need an import;
- failed backups;
- new versions.

Each is sent once, and again when it's over. With Seerr on, new requests go to the same places. [IRC Bots](#irc-bots) can post them to IRC channels too.

## IRC Bots

**IRC Bots** (`g i`, in the sidebar, and linked from Settings → Notifications) runs optional bots that post dockarr's alerts to IRC channels and answer commands there. Set up Seerr first: every bot user is linked to a Seerr user. Until Seerr is on, running and answering, the page says what to do instead of showing the setup.

- **Add bot** walks through six steps: the network (Undernet to start with, and presets for the other big networks), the bot's name and nick, its login (SASL where the network has it, or NickServ, X or Q), how it connects (directly, through the VPN, or a SOCKS5 proxy), its channels with the alerts each one gets, and its commands. The steps along the top jump to any step, and a step with something missing is marked, with what to fix. Less common settings (certificates, on-connect commands, sending speed, channel keys) are folded away under **More**. **Test connection** (`t`) connects with what you've entered, logs in and reports what the server offers, without joining anything.
- **Through the VPN** shows Gluetun's **Proxy for IRC Bots** switch, so you can turn it on from the bot's settings. Turning it on is a stack change: **Apply Gluetun** applies just Gluetun, which recreates its container, so downloads through the VPN pause for a moment. Then the page says whether the proxy is ready, or why not.
- **Users:** add yourself as owner first, then anyone else, each with their account on that network, a role, and the Seerr user their requests are made as. Each user is a card with their role, accounts, Seerr user and channel modes, and buttons to edit or remove them. Owners are only added here; admins can add users below them from IRC.
- **Status** shows the connection live: server, nick, login, lag, each channel (and why the bot isn't in one), what the server's missing features mean, and when it retries. When it can't connect, the reason (the same one **Test connection** gives) is at the top, with when it tries again. **Enabled** connects or disconnects the bot (its note says whether it's connected, connecting or waiting to try again), and **Connect now** or **Reconnect to the next server** doesn't wait for the next try. **Log** has the commands that changed something and the raw IRC lines, with passwords hidden, and notes of what the connection did (connecting, a failure, the next try), without IRC's colours and formatting. **Follow live** keeps the newest line in view; scrolling up pauses it and scrolling back to the end resumes it. It's read only.
- **Changes apply at once:** most in place (channels, alerts, flood limits, nick), and the rest by reconnecting; the page says which. **Copy** makes a turned-off copy without its passwords or users, for another network.

Commands, roles and alert categories are in the [reference](reference.md#irc-bots).

## Account

![The Account page's Appearance section](images/account.png)

**Account** (`g u`) has a section at a time, picked from the list at its side (or from a list at the top on a phone):

- **Profile:** your username and role, **Sign out**, and **Sign out other sessions** for every other browser and device.
- **Appearance:** light, dark or system mode (`L` switches), five themes (each in light and dark), a compact density and a collapsed sidebar. These are saved per browser.
- **Password:** change it with your current one. This signs you out everywhere else.
- **Passkeys:** add one per device, or remove one for a lost device.

Everyone, whatever their role, manages their own appearance, password, passkeys and sessions. Admins manage everyone's accounts on the **Users** page (`g p`), which only admins see: see [Users and roles](#users-and-roles).

### Users and roles

| Role | Can |
|---|---|
| **admin** | Everything, including Settings, the Stack, applying changes, updates, restores, DNS and domain, and users |
| **operator** | Day-to-day work: approve, decline, retry or remove requests, act on downloads (pause, resume, remove, import, wrong release, retry, search), add shows and films, start, stop and restart apps, read app logs, run checks, test indexers, check for updates and **Back up now** |
| **viewer** | See every page except app logs (they can contain keys and addresses), but change nothing |

Buttons and shortcuts a role can't use are hidden or greyed out, with a short note saying so. dockarr enforces the same rules on the server.

![The Users page](images/users.png)

On the **Users** page (`g p`, admins only) an admin can:

- **Add user:** a username and a role. dockarr shows a one-time password once: give it to them, and they change it under **Password** after signing in.
- **Change a role** or **Reset password** (a new one-time password). Either signs that user out everywhere.
- **Remove** a user, with their sessions and passkeys, after you confirm.

dockarr always keeps at least one admin, and an admin can't change their own role or remove themselves.

![The Overview in light mode](images/overview-light.png)

## Keyboard shortcuts

![The command palette over the Overview](images/palette.png)

| Keys | Action |
|---|---|
| `⌘K` / `Ctrl K` | Command palette: jump to any app or page, run a command, change preferences |
| `g` then `o` `a` `q` `k` `n` `c` `r` `d` `b` `t` `l` `e` `i` `s` `p` `u` | Go to Overview, Apps, Downloads, Calendar, Add, Statistics, Requests, Storage, Backups, Stack, Logs, Events, IRC Bots, Settings, Users (admins), Account |
| `1`–`9` | Focus a numbered panel |
| `[` | Collapse the sidebar |
| `L` | Light or dark mode |
| `?` | Every shortcut on this page |
| `Esc` | Close a dialog or clear a filter |

## On a phone

<p><img src="images/overview-phone.png" width="240" alt="Overview on a phone"> <img src="images/downloads-phone.png" width="240" alt="Downloads on a phone"> <img src="images/settings-phone.png" width="240" alt="Settings → VPN on a phone"></p>

On a phone, the sidebar becomes a bottom bar, and pages reflow so nothing scrolls sideways. Everything works as on a desktop; Storage, Backups and Stack are under **Search**.

**Add it to your home screen** to open it like an app. On an iPhone or iPad: Safari → Share → **Add to Home Screen**. On Android: Chrome's menu → **Install app**. Your phone still needs to reach dockarr on your network or VPN. Android installs it fully only over HTTPS (dockarr's name on your domain).

## Lost the admin password

If you have a passkey, sign in with it and change the password on the Account page. Another admin can reset it under **Account → Users**. Otherwise, set a new random one from the machine dockarr runs on (this works for any account):

```sh
sudo docker exec dockarr /dockarr passwd admin
```

On a Mac, run `DOCKARR_CONFIG_DIR=~/dockarr-data ~/dockarr/bin/dockarr passwd admin`. Either command prints the new password and signs the account out everywhere.

## Reporting problems

- **dockarr's log:** `sudo docker logs --tail 200 dockarr` (on a Mac, `tail -200 ~/dockarr-data/dockarr.log`). The first line after a start shows the version.
- **An app's log:** its page in dockarr → **Logs**, which you can download.
- **A setup step:** its output panel shows what dockarr did and any error.
- **The stack:** `cd /opt/dockarr/stack && sudo docker compose ps`.

Open an issue at <https://github.com/empus/dockarr/issues> with what you did, what you expected and the logs. Remove API keys, passwords and addresses first.
