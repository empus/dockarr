import type { Tally } from '../../api/plexStats'
import { formatCount, formatDay, formatDuration } from '../../lib/format'

/** What the charts measure: plays, or time watched. */
export type Metric = 'plays' | 'time'

export const value = (t: Tally, m: Metric) => (m === 'plays' ? t.plays : t.seconds)

export const formatValue = (v: number, m: Metric) => (m === 'plays' ? formatCount(v) : formatDuration(v))

/** Each series' colour slot, fixed by what it is so it never changes with
 *  what else is shown. */
const slots: Record<string, number> = {
  movie: 1,
  episode: 2,
  track: 3,
  live: 4,
  other: 5,
  'direct play': 1,
  copy: 2,
  transcode: 3,
}

export const seriesColor = (key: string) => `var(--series-${slots[key] ?? 5})`

/** A chart period's label: its first day, or its month. */
export function periodLabel(ymd: string, granularity: string, long = false): string {
  if (granularity === 'month') {
    const [y, m] = ymd.split('-').map(Number)
    return new Date(y, m - 1, 1).toLocaleDateString(undefined, { month: 'short', year: 'numeric' })
  }
  const d = formatDay(ymd, long)
  return granularity === 'week' && long ? `Week of ${d}` : d
}

/** Round axis steps: plays in 1-2-5 steps, time in whole minutes, hours or days. */
export function niceTicks(max: number, m: Metric, count = 4): number[] {
  if (max <= 0) return [0]
  const raw = max / count
  let step: number
  if (m === 'time') {
    const units = [60, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400]
    step = units.find((u) => u >= raw) ?? Math.ceil(raw / 86400) * 86400
  } else {
    const p = 10 ** Math.floor(Math.log10(raw))
    step = [1, 2, 5, 10].map((k) => k * p).find((s) => s >= raw) ?? 10 * p
    step = Math.max(1, step)
  }
  const ticks = []
  for (let v = 0; v <= max + step * 0.001 || ticks.length < 2; v += step) ticks.push(v)
  if (ticks[ticks.length - 1] < max) ticks.push(ticks[ticks.length - 1] + step)
  return ticks
}
