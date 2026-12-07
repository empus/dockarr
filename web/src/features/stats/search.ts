import type { StatsRange } from '../../api/plexStats'
import type { Metric } from './metric'

export type StatsTab = 'overview' | 'users' | 'media' | 'history'

/** The Statistics page's place, kept in the URL so it survives reloads and
 *  can be shared. Defaults are left out. */
export type StatsSearch = {
  tab?: Exclude<StatsTab, 'overview'>
  /** Last N days; 0 is all time. Default 30. */
  days?: number
  start?: string
  end?: string
  /** A user's ID: their own statistics. */
  user?: string
  metric?: Exclude<Metric, 'plays'>
}

const date = (v: unknown) => (typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : undefined)

export function validateStatsSearch(s: Record<string, unknown>): StatsSearch {
  const out: StatsSearch = {}
  if (s.tab === 'users' || s.tab === 'media' || s.tab === 'history') out.tab = s.tab
  const days = Number(s.days)
  if (s.days !== undefined && Number.isInteger(days) && days >= 0 && days <= 36500 && days !== 30) out.days = days
  out.start = date(s.start)
  out.end = out.start && date(s.end)
  if (typeof s.user === 'string' && /^\d+$/.test(s.user)) out.user = s.user
  if (s.metric === 'time') out.metric = 'time'
  return Object.fromEntries(Object.entries(out).filter(([, v]) => v !== undefined)) as StatsSearch
}

export const rangeOf = (s: StatsSearch): StatsRange =>
  s.start ? { days: 0, start: s.start, end: s.end } : { days: s.days ?? 30 }
