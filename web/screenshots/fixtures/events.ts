import { type Schemas, ago, hour, minute } from './types.ts'

type Event = Schemas['EventView']

const log: Event[] = [
  {
    id: 42,
    time: ago(2 * minute),
    app: 'Settings',
    kind: 'problem',
    message:
      'Apps: Radarr: login admin · library /data/movies · Plex connected\nqBittorrent category movies-radarr → movies',
    count: 1,
    open: true,
    fix: {
      page: 'settings',
      step: 'apps',
      app: 'radarr',
      repairs: ['qbit-category'],
      changes: ['qBittorrent category movies-radarr → movies'],
    },
  },
  {
    id: 41,
    time: ago(4 * minute),
    app: 'Prowlarr',
    kind: 'warning',
    message: 'Indexers unavailable due to failures for more than 6 hours: Example Tracker',
    count: 1,
    open: true,
  },
  {
    id: 40,
    time: ago(47 * minute),
    app: 'qBittorrent',
    kind: 'repair',
    message: 'Asked the trackers again for 2 stalled torrents',
    count: 3,
    open: false,
  },
  {
    id: 38,
    time: ago(2 * hour),
    app: 'Sonarr',
    kind: 'fixed',
    message: 'Working again.',
    count: 1,
    open: false,
  },
  {
    id: 37,
    time: ago(2 * hour + 6 * minute),
    app: 'Sonarr',
    kind: 'problem',
    message: 'Unhealthy: its health check keeps failing. Its logs on the Apps page say why.',
    count: 1,
    open: false,
  },
  {
    id: 35,
    time: ago(26 * hour),
    app: 'The VPN',
    kind: 'repair',
    message: 'Reconnected the VPN to its pinned server NL#212',
    count: 1,
    open: false,
  },
]

const actions: Event[] = [
  {
    id: 39,
    time: ago(90 * minute),
    app: 'Radarr',
    kind: 'action',
    message: 'Update an app to the newer version the last check found (POST /api/updates/radarr/update)',
    actor: 'admin',
    count: 1,
    open: false,
  },
  {
    id: 36,
    time: ago(5 * hour),
    app: '',
    kind: 'action',
    message: 'Approve or decline a pending request (POST /api/requests/112/approve)',
    actor: 'sam',
    count: 1,
    open: false,
  },
]

/** The event log, by view. */
export function events(q: URLSearchParams): Event[] {
  const view = q.get('view') ?? 'open'
  if (view === 'actions') return actions
  const list = view === 'open' ? log.filter((e) => e.open) : log
  const app = q.get('app')
  return app ? list.filter((e) => e.app === app) : list
}

export const eventStatus: Schemas['EventStatus'] = {
  unread: 0,
  lastId: 41,
  open: [{ app: 'Prowlarr', id: 'prowlarr', problems: 0, warnings: 1 }],
}
