import type { CalendarItem } from '../../api/downloads'

export const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)
export const dayKey = (d: Date) => d.toDateString()

/** Local midnight on the Monday of d's week. */
export function monday(d: Date) {
  return addDays(d, -((d.getDay() + 6) % 7))
}

/** The Mondays-first grid that holds d's month: where it starts and how many weeks it has. */
export function monthGrid(d: Date) {
  const start = monday(new Date(d.getFullYear(), d.getMonth(), 1))
  const end = monday(new Date(d.getFullYear(), d.getMonth() + 1, 0))
  return { start, weeks: Math.round((end.getTime() - start.getTime()) / (7 * 864e5)) + 1 }
}

const releases: Record<CalendarItem['release'], string> = {
  air: '',
  cinemas: 'In cinemas',
  digital: 'Digital release',
  physical: 'Physical release',
}

/** An episode's code and name, or which of a film's releases this is. */
export function detailOf(item: CalendarItem) {
  return item.app === 'sonarr' ? [item.code, item.episode].filter(Boolean).join(' · ') : releases[item.release]
}
