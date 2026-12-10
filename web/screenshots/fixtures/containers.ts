import { stack } from './stack.ts'
import { type Schemas, day, hour, MB, ago, unixAgo } from './types.ts'

type Spec = { ports?: string[]; health?: string; cpu: number; mem: number; limit?: number; rx?: number }

// Every service the demo runs, with its published ports and a typical load.
const specs: Record<string, Spec> = {
  gluetun: { ports: ['8080:8080/tcp', '8000:8000/tcp'], health: 'healthy', cpu: 1.4, mem: 38 * MB, rx: 6_200_000 },
  qbittorrent: { cpu: 6.5, mem: 610 * MB, rx: 6_000_000 },
  sabnzbd: { ports: ['8085:8080/tcp'], cpu: 3.1, mem: 290 * MB, rx: 2_400_000 },
  flaresolverr: { ports: ['8191:8191/tcp'], cpu: 0.2, mem: 180 * MB },
  prowlarr: { ports: ['9696:9696/tcp'], cpu: 0.4, mem: 165 * MB, rx: 4_000 },
  radarr: { ports: ['7878:7878/tcp'], cpu: 0.9, mem: 340 * MB, rx: 9_000 },
  sonarr: { ports: ['8989:8989/tcp'], cpu: 1.2, mem: 390 * MB, rx: 12_000 },
  plex: { ports: ['32400:32400/tcp'], health: 'healthy', cpu: 4.8, mem: 820 * MB, rx: 60_000 },
  bazarr: { ports: ['6767:6767/tcp'], cpu: 0.3, mem: 210 * MB, rx: 2_000 },
  seerr: { ports: ['5055:5055/tcp'], health: 'healthy', cpu: 0.2, mem: 240 * MB, rx: 1_500 },
  traefik: { ports: ['80:80/tcp', '443:443/tcp'], health: 'healthy', cpu: 0.1, mem: 52 * MB, rx: 30_000 },
  tautulli: { ports: ['8181:8181/tcp'], cpu: 0.3, mem: 140 * MB, rx: 3_000 },
  cleanuparr: { ports: ['11011:11011/tcp'], cpu: 0.1, mem: 120 * MB },
  qbit_manage: { ports: ['8182:8080/tcp'], cpu: 0.1, mem: 70 * MB },
  recyclarr: { cpu: 0, mem: 24 * MB },
  unpackerr: { ports: ['5656:5656/tcp'], cpu: 0.1, mem: 30 * MB },
}

const image = (id: string) => stack.services.find((s) => s.id === id)!.image
const idOf = (name: string) => Array.from(name.padEnd(12, name)).map((c) => (c.charCodeAt(0) % 16).toString(16)).join('').slice(0, 12).padEnd(64, '0')

export const containers: Schemas['Container'][] = Object.entries(specs).map(([name, s], i) => ({
  id: idOf(name),
  name,
  image: image(name),
  created: unixAgo(9 * day + i * 60),
  state: 'running',
  status: `Up 6 days${s.health ? ` (${s.health})` : ''}`,
  ...(s.health ? { health: s.health } : {}),
  ports: s.ports ?? [],
  project: 'dockarr-stack',
  service: name,
}))

/** One container's details, for its page. */
export function containerDetail(id: string): Schemas['ContainerDetail'] {
  const c = containers.find((x) => x.name === id || x.id === id) ?? containers[0]
  return {
    ...c,
    startedAt: ago(6 * day + 2 * hour),
    restartPolicy: 'unless-stopped',
    networks: c.name === 'qbittorrent' ? [] : ['dockarr-stack_default'],
    mounts: [
      { source: `/opt/dockarr/appdata/${c.name}`, destination: '/config', readWrite: true },
      { source: '/data', destination: '/data', readWrite: true },
    ],
  }
}

/** Samples for the live stats stream, oldest first: enough for the sparklines. */
export function statsSamples(count = 40): Schemas['Stats'][][] {
  return Array.from({ length: count }, (_, t) =>
    containers.map((c, i) => {
      const s = specs[c.name]
      const wave = 1 + 0.35 * Math.sin(t / 3 + i) + 0.15 * Math.sin(t / 1.3 + i * 2)
      return {
        id: c.id,
        cpu: +(s.cpu * wave).toFixed(2),
        memUsed: Math.round(s.mem * (1 + 0.04 * Math.sin(t / 5 + i))),
        memLimit: s.limit ?? 16 * 1024 * MB,
        netRx: Math.round((s.rx ?? 500) * 3 * t * wave + 1e9),
        netTx: Math.round((s.rx ?? 500) * t + 5e8),
      }
    }),
  )
}

/** Recent log lines for an app's page. */
export function logLines(name: string): { t: string; l: string }[] {
  const lines = [
    '[Info] Bootstrap: Starting Sonarr - /app/sonarr/bin/Sonarr - Version 4.0.20.3014',
    '[Info] AppFolderInfoProvider: Data directory is being overridden to [/config]',
    '[Info] Microsoft.Hosting.Lifetime: Now listening on: http://[::]:8989',
    '[Info] RssSyncService: Starting RSS Sync',
    '[Info] DownloadDecisionMaker: Processing 112 releases',
    '[Info] RssSyncService: RSS Sync Completed. Reports found: 112, Reports grabbed: 1',
    '[Info] Download: Report sent to qBittorrent. The Lighthouse Keepers S02E04 1080p WEB h264',
    '[Info] RefreshSeriesService: Updating Info for Harbour Lights',
    '[Info] DiskScanService: Scanning disk for Harbour Lights',
    '[Info] DiskScanService: Completed scanning disk for Harbour Lights',
    '[Warn] ImportListSyncService: No import lists configured',
    '[Info] EpisodeImportService: Importing The Lighthouse Keepers - S02E03 - Fog Signals',
    '[Info] EpisodeFileMovingService: Hardlinking episode file: /data/torrents/tv/The.Lighthouse.Keepers.S02E03.1080p.WEB.h264 to /data/tv/The Lighthouse Keepers/Season 02/S02E03 - Fog Signals.mkv',
    '[Info] RssSyncService: Starting RSS Sync',
    '[Info] RssSyncService: RSS Sync Completed. Reports found: 98, Reports grabbed: 0',
    '[Warn] TrackedDownloadService: Release was matched to series by ID; manual import required. Orbital Gardeners S01E06',
    '[Info] HousekeepingService: Running housekeeping tasks',
    '[Info] RssSyncService: Starting RSS Sync',
    '[Info] RssSyncService: RSS Sync Completed. Reports found: 104, Reports grabbed: 1',
    '[Info] Download: Report sent to qBittorrent. Midnight Bakery S03E01 1080p WEB h264',
  ]
  const start = Date.parse(ago(3 * hour))
  return Array.from({ length: 60 }, (_, i) => ({
    t: new Date(start + i * 3 * 60_000).toISOString(),
    l: name === 'sonarr' ? lines[i % lines.length] : `[Info] ${name}: ${lines[i % lines.length].split(': ').pop()}`,
  }))
}
