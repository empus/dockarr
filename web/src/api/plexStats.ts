import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'
import { useStack } from './stack'

export type Summary = components['schemas']['Summary']
export type Tally = components['schemas']['Tally']
export type Chart = components['schemas']['Chart']
export type Card = components['schemas']['Card']
export type CardRow = components['schemas']['CardRow']
export type UserTally = components['schemas']['UserTally']
export type PlexUser = components['schemas']['User']
export type Library = components['schemas']['Library']
export type Play = components['schemas']['Play']
export type Activity = components['schemas']['Activity']
export type Session = components['schemas']['Session']

/** A statistics range: the last days days (0 for all time), or start..end. */
export type StatsRange = { days: number; start?: string; end?: string }

const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
const query = (r: StatsRange) => ({ days: r.days, start: r.start ?? '', end: r.end ?? '', tz })
const key = ['plex-stats'] as const
// Charts change only when a play ends, so keep them a minute and show the
// last range's while the next loads.
const charts = { staleTime: 60_000, placeholderData: keepPreviousData, retry: 1 }

/** Whether Tautulli, which the statistics come from, is turned on. */
export function useTautulliOn() {
  return !!useStack().data?.services.find((s) => s.id === 'tautulli')?.enabled
}

/** Plays and watch time over a range, of everyone or one user. */
export function usePlexSummary(range: StatsRange, user = '', enabled = true) {
  return useQuery({
    queryKey: [...key, 'summary', range, user],
    enabled,
    queryFn: () => unwrap(api.GET('/api/stats/summary', { params: { query: { ...query(range), user } } })),
    ...charts,
  })
}

/** Every Plex user Tautulli knows, with all-time totals. */
export function usePlexUsers() {
  return useQuery({
    queryKey: [...key, 'users'],
    queryFn: () => unwrap(api.GET('/api/stats/users')),
    staleTime: 60_000,
  })
}

/** The libraries and a range's top titles, in one library or all. */
export function usePlexMedia(range: StatsRange, section = '') {
  return useQuery({
    queryKey: [...key, 'media', range, section],
    queryFn: () => unwrap(api.GET('/api/stats/media', { params: { query: { ...query(range), section } } })),
    ...charts,
  })
}

export type HistoryFilter = {
  user: string
  type: '' | 'movie' | 'episode' | 'track' | 'live'
  search: string
  page: number
}

export const historyPageSize = 25

/** One page of a range's plays, newest first. */
export function usePlexHistory(range: StatsRange, f: HistoryFilter) {
  return useQuery({
    queryKey: [...key, 'history', range, f],
    queryFn: () =>
      unwrap(
        api.GET('/api/stats/history', {
          params: {
            query: {
              ...query(range),
              user: f.user,
              type: f.type,
              search: f.search,
              offset: f.page * historyPageSize,
              length: historyPageSize,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
    retry: 1,
  })
}

/** What Plex is streaming now, refreshed every ten seconds. */
export function usePlexActivity(enabled: boolean) {
  return useQuery({
    queryKey: [...key, 'activity'],
    queryFn: () => unwrap(api.GET('/api/stats/activity')),
    refetchInterval: 10_000,
    enabled,
    retry: 1,
  })
}

/** A Plex image (poster, cover, art), resized and served through dockarr. */
export function plexImage(path: string, w: number, h: number, fallback: 'poster' | 'cover' | 'art' = 'poster') {
  const ratio = Math.min(2, Math.ceil(window.devicePixelRatio || 1))
  const q = new URLSearchParams({ img: path, w: String(w * ratio), h: String(h * ratio), fallback })
  return `/api/stats/image?${q}`
}
