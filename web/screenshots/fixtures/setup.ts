import { type Schemas, ago, minute } from './types.ts'

type Check = Schemas['Check']

const ok = (id: string, label: string, detail = ''): Check => ({ id, label, status: 'ok', ...(detail ? { detail } : {}) })

const step = (id: string, title: string, checks: Check[], skipped = false): Schemas['Step'] => ({
  id,
  title,
  done: !skipped,
  skipped,
  checks,
  checkedAt: ago(12 * minute),
})

const appChecks = (apps: string[]) =>
  apps.flatMap((a) => [ok(`${a}.running`, `${a} running`, 'running'), ok(`${a}.api`, `${a} configured by dockarr`)])

/** Every Settings step done and checked, with one warning on the media share. */
export const setup: Schemas['SetupOutputBody'] = {
  complete: true,
  os: 'linux',
  steps: [
    step('services', 'Services', [
      ok('chosen', 'Services chosen', 'Gluetun, qBittorrent, SABnzbd, Prowlarr, Sonarr, Radarr, Plex, Bazarr, Seerr, Tautulli, Traefik and more'),
      ok('library', 'A library app', 'Sonarr for TV, Radarr for movies'),
      ok('client', 'A download client', 'qBittorrent and SABnzbd'),
    ]),
    step('host', 'Host', [
      ok('platform', 'Platform', 'Ubuntu 24.04, Docker 29.1, Compose 5.8'),
      ok('cpu', 'CPU cores', '8'),
      ok('memory', 'Memory', '32 GB'),
      ok('disk', 'Free space for images and app data', '182 GB free'),
      ok('ports', 'Stack ports free', 'all 14 free'),
      ok('clock', 'Clock', 'within 0.2 s of internet time'),
    ]),
    step('scratch', 'Scratch disk', [
      ok('path', 'Scratch folder', '/scratch'),
      ok('size', 'Scratch size', '158 GB free of 250 GB'),
      ok('write', 'Writable by the stack user (1000:1000)'),
      ok('guard', 'Download guard thresholds', 'pauses at 85% full, resumes at 70%'),
    ]),
    step('nas', 'Media share', [
      ok('mount', 'Share mounted at /data', '192.0.2.20:/mnt/tank/media (nfs4)'),
      {
        id: 'fstab',
        label: 'Mounted again after a reboot',
        status: 'warn',
        detail: "listed in /etc/fstab, but after a reboot Docker may start the apps before it's mounted",
        fix: 'startup',
      },
      ok('layout', 'Folders (torrents, usenet, tv, movies, recycle)', 'all present'),
      ok('access', 'Existing folders writable by the stack user (1000:1000)'),
      ok('write', 'Write test', '8 MB at 412 MB/s (temporary file, removed)'),
      ok('read', 'Read test', '8 MB at 1.1 GB/s'),
      ok('hardlink', 'Hardlinks from downloads to the library', 'work, so imports are instant and use no extra space'),
      ok('owner', 'Ownership of new files', 'new files are owned by 1000:1000'),
      ok('space', 'Free space', '6214 GB free of 16384 GB'),
      ok('alerts', 'Space alerts', "you're told at 85% full, and again at 95%"),
      ok('nasapi', 'NAS monitoring', 'TrueNAS SCALE at https://192.0.2.20'),
      ok('nashealth', 'NAS health', 'pool tank healthy, 4 disks'),
    ]),
    step('vpn', 'VPN', [
      ok('running', 'Gluetun running', 'running healthy'),
      ok('tunnel', 'VPN connected', 'WireGuard to ProtonVPN'),
      ok('exitip', 'Exit IP', '198.51.100.23 · Amsterdam, Netherlands'),
      ok('leak', 'No IP leak (exit IP differs from your own)', 'your own IP is 198.51.100.77'),
      ok('portforward', 'Port forwarded', 'port 51413'),
      ok(
        'server',
        'Pinned server',
        'NL#212 · Amsterdam, Netherlands; your exit IP stays the same across restarts. dockarr moves to another server only if this one keeps failing.',
      ),
      ok('killswitch', 'Kill switch', 'traffic stopped with the tunnel down, and came back when it reconnected'),
    ]),
    step('downloads', 'qBittorrent', [
      ok('running', 'qBittorrent running'),
      ok('network', 'All its traffic goes through the VPN'),
      ok('api', 'Configured by dockarr'),
      ok('paths', 'Download folders and queue', 'incomplete in /scratch, finished in /data/torrents'),
      ok('categories', 'Categories (tv, movies)'),
      ok('port', "Listens on the VPN's forwarded port", 'port 51413'),
    ]),
    step('usenet', 'Usenet', [
      ok('sabnzbd.running', 'SABnzbd running'),
      ok('sabnzbd.server', 'News server', 'news.example.com:563, 20 connections, SSL'),
      ok('sabnzbd.paths', 'Download folders', 'incomplete in /scratch, finished in /data/usenet'),
      { id: 'sabnzbd.vpn', label: 'All its traffic goes through the VPN', status: 'skip', detail: 'off: Usenet uses SSL' },
    ]),
    step('apps', 'Apps', [
      ok('login', 'App login', "admin, for every app's web UI"),
      ...appChecks(['Sonarr', 'Radarr', 'Prowlarr', 'Bazarr']),
      ok('recyclarr', 'Quality profiles', 'Compact 1080p, synced by Recyclarr'),
    ]),
    step('indexers', 'Indexers', [
      ok('prowlarr.indexers', 'Indexers in Prowlarr', '2, both working'),
      ok('prowlarr.sync', 'Synced to Sonarr and Radarr'),
      ok('flaresolverr', 'FlareSolverr', 'running, for sites behind Cloudflare'),
    ]),
    step('plex', 'Plex', [
      ok('account', 'Plex account', 'signed in as alex'),
      ok('server', 'Plex server', 'Plex in the stack, at 192.0.2.10:32400'),
      ok('libraries', 'Libraries', 'Movies (/data/movies), TV Shows (/data/tv)'),
      ok('tautulli', 'Tautulli', 'watching http://plex:32400'),
    ]),
    step('livetv', 'Live TV', [], true),
    step('domain', 'Domain', [
      ok('domain', 'Domain', 'example.com'),
      ok('cloudflare', 'Cloudflare', 'the token manages example.com'),
      ok('dns', 'DNS records', '13 names point at 192.0.2.10'),
      ok('https', 'HTTPS', "Let's Encrypt certificate for *.example.com, valid for 71 more days"),
      ok('resolve', 'Names on your network', 'sonarr.example.com resolves to 192.0.2.10'),
    ]),
    step('requests', 'Requests', [
      ok('seerr.running', 'Seerr running'),
      ok('seerr.plex', 'Signed in with Plex'),
      ok('seerr.apps', 'Sends requests to Sonarr and Radarr'),
    ]),
    step('notify', 'Notifications', [
      ok('discord', 'Discord', 'test message sent'),
      { id: 'pushover', label: 'Pushover', status: 'skip', detail: 'not set up' },
      ok('events', "What's sent", 'apps that stop, a full share, VPN trouble and failed backups'),
    ]),
    step('backups', 'Backups', [
      ok('schedule', 'Daily backup', 'at 4:00, keeping 7 of each'),
      ok('latest', 'Latest backup', 'today at 4:00, 15 apps'),
      ok('share', 'A copy on the share', 'backups/dockarr'),
    ]),
  ],
}

export const vpn: Schemas['VPNStatus'] = {
  container: 'running healthy',
  tunnel: 'running',
  provider: 'WireGuard to ProtonVPN',
  server: 'NL#212 · Amsterdam, Netherlands',
  exitIp: '198.51.100.23',
  location: 'Amsterdam, Netherlands',
  forwarding: 'native',
  port: 51413,
}

export const plex: Schemas['PlexState'] = {
  signedIn: true,
  user: 'alex',
  choice: 'stack',
  stackOn: true,
  servers: [{ id: 'stack', name: 'dockarr', address: '192.0.2.10', port: 32400, online: true, here: true }],
}

const apps = ['dockarr', 'qbittorrent', 'sabnzbd', 'prowlarr', 'radarr', 'sonarr', 'plex', 'bazarr', 'seerr', 'tautulli']

export const domain: Schemas['DomainState'] = {
  tunnelOutdated: false,
  records: apps.map((id) => ({
    app: id,
    id,
    host: `${id}.example.com`,
    state: 'ok',
    public: false,
    want: 'A 192.0.2.10',
    have: [],
  })),
}

export const tunnel: Schemas['TunnelState'] = { enabled: false, status: 'off', urls: [] }

export const indexers: Schemas['Indexer'][] = [
  { id: 1, name: 'Example Tracker', protocol: 'torrent', enabled: true, flaresolverr: false, priority: 25, host: 'tracker.example.org' },
  { id: 2, name: 'Example Usenet', protocol: 'usenet', enabled: true, flaresolverr: false, priority: 20 },
  { id: 3, name: 'Public Domain Archive', protocol: 'torrent', enabled: true, flaresolverr: true, priority: 30 },
]
