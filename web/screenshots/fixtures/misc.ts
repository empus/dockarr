import { stack } from './stack.ts'
import { type Schemas, GB, ago, day, hour, minute, now } from './types.ts'

export const signedIn: Schemas['StatusOutputBody'] = {
  setupRequired: false,
  passkeys: true,
  user: { username: 'alex', role: 'admin' },
}

export const signedOut: Schemas['StatusOutputBody'] = { setupRequired: false, passkeys: true }

export const firstRun: Schemas['StatusOutputBody'] = { setupRequired: true, passkeys: true }

export const system: Schemas['SystemOutputBody'] = {
  os: 'linux',
  machine: { cores: 8, cpu: 14.2, memTotal: 32 * GB, memUsed: 11.4 * GB },
  docker: { cores: 8, memTotal: 32 * GB, name: 'Ubuntu 24.04' },
}

export const routes: Schemas['AppRoute'][] = [
  ...['qbittorrent', 'sabnzbd', 'prowlarr', 'radarr', 'sonarr', 'plex', 'bazarr', 'seerr', 'tautulli'].map((id) => ({
    id,
    url: `https://${id}.example.com`,
    public: false,
  })),
  { id: 'cleanuparr', url: 'https://cleanuparr.example.com', public: false },
  { id: 'qbit_manage', url: 'https://qbitmanage.example.com', public: false },
  { id: 'unpackerr', url: 'https://unpackerr.example.com', public: false },
  { id: 'dockarr', url: 'https://dockarr.example.com', public: false },
]

const bazarr = stack.services.find((s) => s.id === 'bazarr')!.image
const bazarrNext = bazarr.replace(/:.*/, ':v1.6.3-ls380')

/** One pending change: a dockarr upgrade moved Bazarr's pinned tag. */
export const plan: Schemas['PlanView'] = {
  changes: [{ service: 'bazarr', action: 'update', secrets: false }],
  deployed: stack.services.filter((s) => s.enabled).map((s) => s.id),
  issues: [],
  unsent: false,
  diff: [
    '--- applied/compose.yaml',
    '+++ pending/compose.yaml',
    '@@ -3,7 +3,7 @@',
    ' name: dockarr-stack',
    ' services:',
    '   bazarr:',
    `-    image: ${bazarr}`,
    `+    image: ${bazarrNext}`,
    '     container_name: bazarr',
    '     restart: unless-stopped',
    '     environment:',
    '',
  ].join('\n'),
}

export const updates: Schemas['Updates'] = {
  checkedAt: ago(5 * hour),
  dockarr: { current: 'v0.1.0', latest: 'v0.2.0', auto: true },
  errors: [],
  rollbacks: [],
  updates: [{ app: 'sonarr', current: '4.0.20.3014-ls8', latest: '4.0.21.3102-ls12', major: false, ready: true }],
}

export const heal: Schemas['HealOutputBody'] = {
  lastRun: ago(40),
  events: [
    {
      app: 'qbittorrent',
      message: 'Asked the trackers again for 2 stalled torrents',
      ok: true,
      count: 3,
      time: ago(47 * minute),
    },
    {
      app: 'prowlarr',
      message: 'Cleared the backoff on Example Tracker once it answered again',
      ok: true,
      count: 1,
      time: ago(3 * hour),
    },
    {
      app: 'gluetun',
      message: 'Reconnected the VPN to its pinned server NL#212',
      ok: true,
      count: 1,
      time: ago(26 * hour),
    },
  ],
}

const stamp = (t: number) => new Date(t).toISOString().slice(0, 19).replace(/[-:]/g, '').replace('T', '-')

/** The last three nightly backups (4:00 local) of dockarr and each app with data. */
export const backups: Schemas['BackupsOutputBody'] = {
  backups: [0, 1, 2].flatMap((n) => {
    const t = Date.parse('2026-11-18T09:00:00Z') - n * day * 1000
    const sizes: Record<string, number> = {
      dockarr: 0.4,
      sonarr: 38,
      radarr: 31,
      prowlarr: 6,
      bazarr: 12,
      seerr: 4,
      tautulli: 22,
      plex: 410,
      qbittorrent: 1.2,
      sabnzbd: 2.5,
    }
    return Object.entries(sizes).map(([app, mb]) => ({
      app,
      file: `${app}-${stamp(t)}.${app === 'dockarr' ? 'db' : 'tar.gz'}`,
      size: Math.round(mb * (1 - n * 0.01) * 1024 * 1024),
      time: new Date(t).toISOString(),
    }))
  }),
}

const TB = 1024 * GB

export const storage: Schemas['Storage'] = {
  checkedAt: ago(minute),
  warnPct: 85,
  fullPct: 95,
  daysToFull: 410,
  system: [{ mount: '/', holds: ["dockarr's data", 'Docker'], total: 56 * GB, used: 21 * GB, free: 32 * GB }],
  systemUse: { images: 9.2 * GB, oldImages: 1.4 * GB, backups: 3.1 * GB, warnPct: 85, fullPct: 95 },
  share: { total: 16 * TB, used: 10.1 * TB, free: 5.9 * TB },
  scratch: { total: 250 * GB, used: 92 * GB, free: 158 * GB },
  history: Array.from({ length: 60 }, (_, i) => {
    const d = new Date(now - (59 - i) * day * 1000)
    d.setUTCHours(0, 0, 0, 0)
    return { day: d.toISOString(), total: 16 * TB, used: Math.round((9.6 + i * 0.0085 + (i % 7) * 0.004) * TB) }
  }),
  nas: {
    kind: 'truenas',
    name: 'TrueNAS',
    readAt: ago(minute),
    reading: {
      alertsSupported: true,
      alerts: [],
      system: {
        name: 'nas',
        model: 'TrueNAS SCALE',
        version: 'TrueNAS SCALE 25.10.1',
        cpuPct: 9,
        cpuTemp: 46,
        memTotal: 64 * GB,
        memUsed: 21 * GB,
        netRx: 13_400_000,
        netTx: 3_100_000,
        started: ago(41 * day),
      },
      pools: [
        { name: 'tank', level: 'raidz1', state: 'healthy', status: 'Healthy', total: 21.8 * TB, used: 13.4 * TB },
      ],
      disks: [1, 2, 3, 4].map((n) => ({
        slot: String(n),
        model: 'WDC WD80EFPX',
        pool: 'tank',
        size: 8 * 1000 ** 4,
        ok: true,
        status: 'Healthy',
        health: 5,
        temp: 33 + n,
        powerOnHours: 14_200 + n * 31,
        risks: [],
      })),
    },
  },
}

const req = (
  id: number,
  title: string,
  year: string,
  type: 'movie' | 'tv',
  by: string,
  status: Schemas['Request']['status'],
  media: Schemas['Request']['media'],
  hoursAgo: number,
  seasons: number[] = [],
): Schemas['Request'] => ({
  id,
  title,
  year,
  type,
  requestedBy: by,
  status,
  media,
  downloading: media === 'processing',
  created: ago(hoursAgo * hour),
  is4k: false,
  seasons,
  tmdbId: 10_000 + id,
})

const allRequests: Schemas['Request'][] = [
  req(41, 'Cosmos Laundromat', '2015', 'movie', 'sam', 'pending', 'pending', 2),
  req(40, 'Paper Moon Detectives', '2021', 'tv', 'jordan', 'pending', 'pending', 5, [1, 2]),
  req(39, 'Agent 327: Operation Barbershop', '2017', 'movie', 'riley', 'pending', 'pending', 9),
  req(38, 'Charge', '2022', 'movie', 'casey', 'pending', 'pending', 20),
  req(37, 'Sprite Fright', '2021', 'movie', 'sam', 'approved', 'processing', 26),
  req(36, 'Charade', '1963', 'movie', 'alex', 'approved', 'processing', 30),
  req(35, 'The Lighthouse Keepers', '2024', 'tv', 'jordan', 'approved', 'partial', 50, [2]),
  req(34, 'Tears of Steel', '2012', 'movie', 'riley', 'completed', 'available', 70),
  req(33, 'His Girl Friday', '1940', 'movie', 'alex', 'completed', 'available', 96),
  req(32, 'Plan 9 from Outer Space', '1957', 'movie', 'casey', 'declined', 'unknown', 120),
]

export function requests(q: URLSearchParams): Schemas['Page'] {
  const filter = q.get('filter') ?? 'pending'
  const match: Record<string, (r: Schemas['Request']) => boolean> = {
    pending: (r) => r.status === 'pending',
    processing: (r) => r.media === 'processing' || r.media === 'partial',
    available: (r) => r.media === 'available',
    failed: (r) => r.status === 'failed',
  }
  const list = allRequests.filter(match[filter] ?? (() => true))
  return { requests: list, total: list.length, pages: 1, pending: allRequests.filter(match.pending).length }
}

export const users: Schemas['UsersOutputBody'] = {
  users: [
    { id: 1, username: 'alex', role: 'admin', self: true },
    { id: 2, username: 'sam', role: 'operator', self: false },
    { id: 3, username: 'robin', role: 'viewer', self: false },
  ],
}

export const passkeys: Schemas['PasskeyListOutputBody'] = {
  items: [
    { id: 'demo-passkey-1', name: 'MacBook Touch ID', createdAt: ago(40 * day), lastUsedAt: ago(2 * hour) },
    { id: 'demo-passkey-2', name: 'Phone', createdAt: ago(12 * day), lastUsedAt: ago(3 * day) },
  ],
}
