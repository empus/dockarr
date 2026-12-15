import type { Schemas } from './types.ts'

type Item = Schemas['CalendarItem']

const episode = (id: number, title: string, code: string, name: string, date: string, hasFile: boolean): Item => ({
  app: 'sonarr',
  id,
  title,
  code,
  episode: name,
  episodeId: id * 100 + Number(code.slice(-2)),
  release: 'air',
  date,
  hasFile,
})

const film = (id: number, title: string, release: Item['release'], date: string, hasFile: boolean): Item => ({
  app: 'radarr',
  id,
  title,
  release,
  date,
  hasFile,
})

/** The week of 16 November 2026 around the demo's now, in date order. */
export const calendar: Item[] = [
  episode(1, 'The Lighthouse Keepers', 'S02E04', 'Northern Light', '2026-11-16T02:00:00Z', true),
  episode(4, 'Harbour Lights', 'S03E08', 'Neap Tide', '2026-11-17T01:00:00Z', true),
  film(2, 'Tears of Steel (2012)', 'physical', '2026-11-17T00:00:00Z', true),
  episode(6, 'Midnight Bakery', 'S02E10', 'Rye', '2026-11-18T03:00:00Z', false),
  film(8, 'Big Buck Bunny (2008)', 'digital', '2026-11-19T00:00:00Z', false),
  episode(1, 'The Lighthouse Keepers', 'S02E05', 'Gale Warning', '2026-11-20T02:00:00Z', false),
  episode(9, 'Allotment Wars', 'S01E01', 'First Dig', '2026-11-20T20:00:00Z', false),
  film(10, 'Cosmos Laundromat (2015)', 'cinemas', '2026-11-21T00:00:00Z', false),
  episode(4, 'Harbour Lights', 'S03E09', 'Slack Water', '2026-11-22T01:00:00Z', false),
]
