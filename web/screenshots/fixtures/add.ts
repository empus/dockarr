import type { Schemas } from './types.ts'

type Found = Schemas['Found']

const poster = (app: string, id: number) => `/api/media/poster?app=${app}&id=${id}&size=small`

const shows: Found[] = [
  {
    app: 'sonarr',
    remoteId: 900101,
    title: 'Harbour Lights',
    year: 2023,
    network: 'Northwind',
    seasons: 3,
    status: 'continuing',
    overview: 'A coastguard station on a stormy island and the families who keep its lamp lit through three winters.',
    poster: poster('sonarr', 4),
    id: 4,
  },
  {
    app: 'sonarr',
    remoteId: 900202,
    title: 'Harbour Masters',
    year: 2026,
    network: 'Tidewater',
    seasons: 1,
    status: 'upcoming',
    overview: 'Rival pilots race to guide the biggest ships into a busy port, one tide at a time.',
    poster: poster('sonarr', 21),
  },
  {
    app: 'sonarr',
    remoteId: 900303,
    title: 'The Harbour',
    year: 2019,
    network: 'Coastline TV',
    seasons: 2,
    status: 'ended',
    overview: 'A documentary series following a working fishing harbour through the seasons.',
    poster: poster('sonarr', 33),
  },
]

const films: Found[] = [
  {
    app: 'radarr',
    remoteId: 45745,
    title: 'Sintel',
    year: 2010,
    network: 'Blender Foundation',
    status: 'released',
    overview: 'A young woman searches the land for the baby dragon she once rescued.',
    poster: poster('radarr', 12),
  },
]

/** Sonarr's or Radarr's lookup, whatever the search. */
export const lookup = (q: URLSearchParams): Found[] => (q.get('app') === 'radarr' ? films : shows)

export const profiles = {
  profiles: [
    { id: 4, name: 'WEB-1080p' },
    { id: 7, name: 'Remux + WEB 2160p' },
  ],
  default: 4,
}
