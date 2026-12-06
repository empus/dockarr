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
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}
