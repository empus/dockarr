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

type Watched = Schemas['Watched']

const watchedShows: Watched[] = [
  {
    app: 'sonarr',
    id: 4,
    title: 'Harbour Lights',
    year: 2023,
    network: 'Northwind',
    status: 'continuing',
    have: 22,
    total: 24,
    next: '2026-11-22T01:00:00Z',
    size: 61e9,
  },
  {
    app: 'sonarr',
    id: 6,
    title: 'Midnight Bakery',
    year: 2024,
    network: 'Tidewater',
    status: 'continuing',
    have: 19,
    total: 20,
    next: '2026-11-18T03:00:00Z',
    size: 38e9,
  },
  {
    app: 'sonarr',
    id: 1,
    title: 'The Lighthouse Keepers',
    year: 2025,
    network: 'Coastline TV',
    status: 'continuing',
    have: 14,
    total: 14,
    next: '2026-11-20T02:00:00Z',
    size: 29e9,
  },
  {
    app: 'sonarr',
    id: 9,
    title: 'Allotment Wars',
    year: 2026,
    network: 'Northwind',
    status: 'upcoming',
    have: 0,
    total: 0,
    next: '2026-11-20T20:00:00Z',
    size: 0,
  },
]

const watchedFilms: Watched[] = [
  {
    app: 'radarr',
    id: 8,
    title: 'Big Buck Bunny',
    year: 2008,
    network: 'Blender Foundation',
    status: 'released',
    have: 0,
    total: 1,
    size: 0,
  },
  {
    app: 'radarr',
    id: 10,
    title: 'Cosmos Laundromat',
    year: 2015,
    network: 'Blender Foundation',
    status: 'inCinemas',
    have: 0,
    total: 1,
    size: 0,
  },
  {
    app: 'radarr',
    id: 2,
    title: 'Tears of Steel',
    year: 2012,
    network: 'Blender Foundation',
    status: 'released',
    have: 1,
    total: 1,
    size: 7e9,
  },
]

/** What Sonarr or Radarr monitors. */
export const monitored = (q: URLSearchParams): Watched[] => (q.get('app') === 'radarr' ? watchedFilms : watchedShows)
