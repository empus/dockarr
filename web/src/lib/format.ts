const units = ['B', 'K', 'M', 'G', 'T']

/** Compact byte size, e.g. 286M or 1.4G. */
export function formatBytes(n: number): string {
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${n >= 10 || i === 0 ? Math.round(n) : n.toFixed(1)}${units[i]}`
}

/** A disk size in decimal units, as NAS boxes show it, e.g. 9.03 TB. */
export function formatSize(n: number): string {
  const units = ['B', 'kB', 'MB', 'GB', 'TB', 'PB']
  let i = 0
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000
    i++
  }
  return `${i === 0 ? n : n.toPrecision(3)} ${units[i]}`
}

/** Bytes per second, e.g. 18.4 MB/s. */
export function formatRate(bytesPerSec: number): string {
  const mb = bytesPerSec / 1_000_000
  return mb >= 1 ? `${mb.toFixed(1)} MB/s` : `${(bytesPerSec / 1000).toFixed(0)} kB/s`
}

export function formatPercent(n: number): string {
  return `${n.toFixed(n < 10 ? 1 : 0)}%`
}

/** Local HH:MM:SS from an RFC 3339 timestamp. */
export function formatClock(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleTimeString([], { hour12: false })
}

/** Local date such as "6 Dec 2026" from an RFC 3339 timestamp. */
export function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime())
    ? ''
    : d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

/** Watch time, e.g. 3d 4h, 5h 12m or 42m. */
export function formatDuration(seconds: number): string {
  const m = Math.round(seconds / 60)
  if (m < 1) return seconds > 0 ? '<1m' : '0m'
  const d = Math.floor(m / 1440)
  const h = Math.floor((m % 1440) / 60)
  if (d > 0) return h ? `${d}d ${h}h` : `${d}d`
  if (h > 0) return m % 60 ? `${h}h ${m % 60}m` : `${h}h`
  return `${m}m`
}

/** A count with thousands separators. */
export function formatCount(n: number): string {
  return n.toLocaleString()
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })

/** How long ago a Unix time was, e.g. "3 days ago". */
export function formatAgo(unix: number): string {
  if (!unix) return '—'
  const s = unix - Date.now() / 1000
  const steps: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 31_536_000],
    ['month', 2_592_000],
    ['week', 604_800],
    ['day', 86_400],
    ['hour', 3600],
    ['minute', 60],
  ]
  for (const [unit, size] of steps) if (Math.abs(s) >= size) return relative.format(Math.round(s / size), unit)
  return 'just now'
}

/** A YYYY-MM-DD day as e.g. "6 Dec", with the year when asked. */
export function formatDay(ymd: string, year = false): string {
  const [y, m, d] = ymd.split('-').map(Number)
  return new Date(y, m - 1, d).toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: year ? 'numeric' : undefined,
  })
}
