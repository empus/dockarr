import { type Schemas, GB, MB, ago, day, hour, minute, now, unixAgo } from './types.ts'

type Download = Schemas['Download']
type Media = Schemas['MediaInfo']

const base = {
  live: true,
  peers: 0,
  seeds: 0,
  ratio: 0,
  seedTime: 0,
  uploaded: 0,
  up: 0,
  down: 0,
  eta: -1,
  tracker: '',
}

const media = (m: Partial<Media> & Pick<Media, 'app' | 'title' | 'itemId'>): Media => ({
  detail: '',
  health: 'ok',
  clearable: false,
  indexer: 'Example Tracker (Prowlarr)',
  messages: [],
  quality: 'WEBDL-1080p',
  state: 'downloading',
  ...m,
})

const torrent = (d: Partial<Download> & Pick<Download, 'id' | 'name' | 'size' | 'progress' | 'state'>): Download => ({
  ...base,
  client: 'qbittorrent',
  category: d.media?.app === 'radarr' ? 'movies' : 'tv',
  added: unixAgo(2 * hour),
  done: Math.round(d.size * d.progress),
  status: d.state === 'downloading' ? 'downloading' : d.state === 'seeding' ? 'uploading' : d.state,
  tracker: 'tracker.example.com',
  ...d,
})

export const items: Download[] = [
  torrent({
    id: 'd4e5f6a7b8c9d4e5f6a7b8c9d4e5f6a7b8c9d4e5',
    name: 'Orbital.Gardeners.S01E06.Greenhouse.Effect.1080p.WEB.h264-DEMO',
    size: 1.2 * GB,
    progress: 1,
    state: 'seeding',
    added: unixAgo(5 * hour),
    up: 18_000,
    ratio: 0.42,
    seedTime: 4 * hour,
    uploaded: 0.5 * GB,
    media: media({
      app: 'sonarr',
      title: 'Orbital Gardeners',
      itemId: 9,
      episodeId: 906,
      detail: 'S01E06 · Greenhouse Effect',
      state: 'importBlocked',
      health: 'warning',
      messages: [
        'Found matching series via grab history, but release was matched to series by ID. Automatic import is not possible.',
      ],
    }),
  }),
  {
    ...base,
    client: 'sabnzbd',
    id: '3f9c2a71-5b8e-4d0f-9a63-1c7e2b4d8f05',
    name: 'Night.of.the.Living.Dead.1968.1080p.BluRay.x264-DEMO',
    category: 'movies',
    added: unixAgo(3 * hour),
    size: 6.3 * GB,
    done: 6.3 * GB,
    progress: 1,
    state: 'failed',
    status: 'Failed',
    message: 'Repair failed, not enough repair blocks (412 short)',
    media: {
      ...media({
        app: 'radarr',
        title: 'Night of the Living Dead (1968)',
        itemId: 30,
        quality: 'Bluray-1080p',
        state: 'failedPending',
        health: 'error',
        messages: ['Repair failed, not enough repair blocks (412 short)'],
      }),
      indexer: 'Example Usenet (Prowlarr)',
    },
  },
  torrent({
    id: 'e8d2b6f0a4c8e8d2b6f0a4c8e8d2b6f0a4c8e8d2',
    name: 'Caminandes.S01E02.Gran.Dillama.1080p.WEB-DL-DEMO',
    size: 880 * MB,
    progress: 0,
    state: 'failed',
    status: 'missingFiles',
    message: "qBittorrent can't find its files: they were moved or deleted outside it",
  }),
  torrent({
    id: 'a3f1c9e2b7d4a3f1c9e2b7d4a3f1c9e2b7d4a3f1',
    name: 'Sprite.Fright.2021.1080p.BluRay.x264-DEMO',
    size: 3.4 * GB,
    progress: 0.62,
    state: 'downloading',
    down: 4.6 * MB,
    up: 210_000,
    eta: 9 * minute,
    seeds: 38,
    peers: 6,
    media: media({ app: 'radarr', title: 'Sprite Fright (2021)', itemId: 12, quality: 'Bluray-1080p' }),
  }),
  torrent({
    id: 'b81e4f0c2d9a5b81e4f0c2d9a5b81e4f0c2d9a5b',
    name: 'The.Lighthouse.Keepers.S02E04.1080p.WEB.h264-DEMO',
    size: 1.6 * GB,
    progress: 0.34,
    state: 'downloading',
    down: 1.4 * MB,
    up: 64_000,
    eta: 13 * minute,
    seeds: 21,
    peers: 4,
    media: media({
      app: 'sonarr',
      title: 'The Lighthouse Keepers',
      itemId: 4,
      episodeId: 412,
      detail: 'S02E04 · The Night Watch',
    }),
  }),
  {
    ...base,
    client: 'sabnzbd',
    id: 'b2e47d19-0c3a-4f6e-8d15-7a9b3c2e6f41',
    name: 'Midnight.Bakery.S03E01.1080p.WEB.h264-DEMO',
    category: 'tv',
    added: unixAgo(25 * minute),
    size: 2.1 * GB,
    done: 1.7 * GB,
    progress: 0.81,
    state: 'downloading',
    status: 'Downloading',
    down: 11.8 * MB,
    eta: 40,
    media: {
      ...media({ app: 'sonarr', title: 'Midnight Bakery', itemId: 7, episodeId: 701, detail: 'S03E01 · Proofing' }),
      indexer: 'Example Usenet (Prowlarr)',
    },
  },
  torrent({
    id: 'c02d7e6f1a3bc02d7e6f1a3bc02d7e6f1a3bc02d',
    name: 'Charade.1963.1080p.BluRay.x264-DEMO',
    size: 7.9 * GB,
    progress: 0,
    state: 'queued',
    status: 'queuedDL',
    added: unixAgo(10 * minute),
    media: media({ app: 'radarr', title: 'Charade (1963)', itemId: 21, quality: 'Bluray-1080p', state: 'queued' }),
  }),
  torrent({
    id: 'e1f2a3b4c5d6e1f2a3b4c5d6e1f2a3b4c5d6e1f2',
    name: 'Big.Buck.Bunny.2008.1080p.BluRay.x264-DEMO',
    size: 0.9 * GB,
    progress: 1,
    state: 'seeding',
    added: unixAgo(4 * day),
    up: 320_000,
    ratio: 2.4,
    seedTime: 4 * day,
    uploaded: 2.2 * GB,
    seeds: 0,
    peers: 3,
    media: media({
      app: 'radarr',
      title: 'Big Buck Bunny (2008)',
      itemId: 1,
      quality: 'Bluray-1080p',
      state: 'imported',
    }),
  }),
  torrent({
    id: 'f9e8d7c6b5a4f9e8d7c6b5a4f9e8d7c6b5a4f9e8',
    name: 'Elephants.Dream.2006.1080p.BluRay.x264-DEMO',
    size: 0.8 * GB,
    progress: 1,
    state: 'seeding',
    added: unixAgo(9 * day),
    up: 45_000,
    ratio: 1.1,
    seedTime: 9 * day,
    uploaded: 0.9 * GB,
    media: media({
      app: 'radarr',
      title: 'Elephants Dream (2006)',
      itemId: 2,
      quality: 'Bluray-1080p',
      state: 'imported',
    }),
  }),
]

export const snapshot: Schemas['Snapshot'] = {
  time: new Date(now).toISOString(),
  errors: [],
  clients: [
    { id: 'qbittorrent', name: 'qBittorrent', down: 6.0 * MB, up: 657_000, paused: false, vpn: true },
    { id: 'sabnzbd', name: 'SABnzbd', down: 11.8 * MB, up: 0, paused: false, vpn: false },
  ],
  items,
}

const wanted = (
  i: number,
  app: 'sonarr' | 'radarr',
  title: string,
  detail: string,
  date: string,
): Schemas['Wanted'] => ({
  app,
  id: 900 + i,
  itemId: 50 + i,
  title,
  detail,
  date,
  available: true,
  searched: ago((i + 2) * hour),
})

export function wantedPage(q: URLSearchParams): Schemas['WantedPage'] {
  const items =
    q.get('app') === 'radarr'
      ? [
          wanted(1, 'radarr', 'Agent 327: Operation Barbershop (2017)', '', '2017-05-15T00:00:00Z'),
          wanted(2, 'radarr', 'Plan 9 from Outer Space (1957)', '', '1957-07-22T00:00:00Z'),
          wanted(3, 'radarr', 'The General (1926)', '', '1926-12-31T00:00:00Z'),
          wanted(4, 'radarr', 'Spring (2019)', '', '2019-04-04T00:00:00Z'),
        ]
      : [
          wanted(1, 'sonarr', 'Paper Moon Detectives', 'S01E03 · The Missing Map', ago(2 * day)),
          wanted(2, 'sonarr', 'Paper Moon Detectives', 'S01E04 · Lantern Street', ago(9 * day)),
          wanted(3, 'sonarr', 'Harbour Lights', 'S03E08 · Low Tide', ago(4 * day)),
          wanted(4, 'sonarr', 'Midnight Bakery', 'S02E10 · The Last Batch', ago(30 * day)),
          wanted(5, 'sonarr', 'The Lighthouse Keepers', 'S01E09 · Storm Season', ago(60 * day)),
        ]
  return { items, total: items.length }
}

const finished = (
  i: number,
  app: 'sonarr' | 'radarr',
  title: string,
  detail: string,
  release: string,
  hoursAgo: number,
  failed?: string,
): Schemas['Finished'] => ({
  app,
  kind: failed ? 'failed' : 'imported',
  itemId: 60 + i,
  title,
  detail,
  release,
  quality: app === 'radarr' ? 'Bluray-1080p' : 'WEBDL-1080p',
  size: (app === 'radarr' ? 4.2 : 1.4) * GB,
  client: i % 3 === 2 ? 'SABnzbd' : 'qBittorrent',
  date: ago(hoursAgo * hour),
  ...(failed ? { message: failed } : {}),
})

export const recent: Schemas['Finished'][] = [
  finished(
    1,
    'sonarr',
    'The Lighthouse Keepers',
    'S02E03 · Fog Signals',
    'The.Lighthouse.Keepers.S02E03.1080p.WEB.h264-DEMO',
    1,
  ),
  finished(2, 'radarr', 'Tears of Steel (2012)', '', 'Tears.of.Steel.2012.1080p.BluRay.x264-DEMO', 3),
  finished(
    3,
    'radarr',
    'Night of the Living Dead (1968)',
    '',
    'Night.of.the.Living.Dead.1968.1080p.BluRay.x264-DEMO',
    3.5,
    'Repair failed, not enough repair blocks',
  ),
  finished(4, 'sonarr', 'Harbour Lights', 'S03E07 · Spring Tide', 'Harbour.Lights.S03E07.1080p.WEB.h264-DEMO', 6),
  finished(5, 'radarr', 'Sintel (2010)', '', 'Sintel.2010.1080p.BluRay.x264-DEMO', 20),
  finished(6, 'sonarr', 'Midnight Bakery', 'S02E09 · Sourdough', 'Midnight.Bakery.S02E09.1080p.WEB.h264-DEMO', 26),
  finished(7, 'radarr', 'His Girl Friday (1940)', '', 'His.Girl.Friday.1940.1080p.BluRay.x264-DEMO', 30),
]
