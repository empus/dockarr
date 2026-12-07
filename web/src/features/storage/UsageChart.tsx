import { useState, type KeyboardEvent } from 'react'
import type { UsagePoint } from '../../api/storage'
import { formatDate, formatSize } from '../../lib/format'
import { useWidth } from '../../lib/useWidth'
import { niceTicks } from '../stats/metric'
import styles from '../stats/charts/charts.module.css'

const margin = { top: 8, right: 8, bottom: 24, left: 64 }

/**
 * The share's usage per day as an area, with its size as a dashed line.
 * Hovering, or the arrow keys once focused, show a day's numbers.
 */
export function UsageChart({ points, height = 200 }: { points: UsagePoint[]; height?: number }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [active, setActive] = useState<number | null>(null)
  const n = points.length
  const ticks = niceTicks(Math.max(0, ...points.map((p) => Math.max(p.used, p.total))), 'plays')
  const top = ticks[ticks.length - 1] || 1
  const plotW = Math.max(0, width - margin.left - margin.right)
  const plotH = height - margin.top - margin.bottom
  const x = (i: number) => margin.left + (n > 1 ? (i / (n - 1)) * plotW : plotW / 2)
  const y = (v: number) => margin.top + plotH - (v / top) * plotH
  const line = (v: (p: UsagePoint) => number) => points.map((p, i) => `${i ? 'L' : 'M'}${x(i)},${y(v(p))}`).join('')
  const area = n ? `${line((p) => p.used)}L${x(n - 1)},${y(0)}L${x(0)},${y(0)}Z` : ''
  const labels = n > 1 ? [0, Math.floor((n - 1) / 2), n - 1] : [0]

  const pick = (clientX: number, el: Element) => {
    if (!n) return
    const px = clientX - el.getBoundingClientRect().left - margin.left
    setActive(Math.min(n - 1, Math.max(0, Math.round(n > 1 ? (px / plotW) * (n - 1) : 0))))
  }
  const keys = (e: KeyboardEvent) => {
    const step = { ArrowRight: 1, ArrowLeft: -1, Home: -n, End: n }[e.key]
    if (!step || !n) return
    e.preventDefault()
    setActive((i) => Math.min(n - 1, Math.max(0, (i ?? (step > 0 ? -1 : n)) + step)))
  }
  const day = (p: UsagePoint) => formatDate(p.day)
  const a = active === null ? null : points[active]

  if (n < 2) return <p className="muted">The history starts today; it fills in a day at a time.</p>
  return (
    <div
      ref={ref}
      className={styles.chart}
      tabIndex={0}
      role="group"
      aria-label={`Share usage from ${day(points[0])} to ${day(points[n - 1])}. Use the arrow keys to read each day.`}
      onKeyDown={keys}
      onBlur={() => setActive(null)}
    >
      {width > 0 && (
        <svg
          width={width}
          height={height}
          aria-hidden="true"
          onMouseMove={(e) => pick(e.clientX, e.currentTarget)}
          onMouseLeave={() => setActive(null)}
        >
          {ticks.map((t) => (
            <g key={t}>
              <line x1={margin.left} x2={width - margin.right} y1={y(t)} y2={y(t)} className={styles.grid} />
              <text x={margin.left - 8} y={y(t)} dy="0.32em" textAnchor="end" className={styles.tick}>
                {formatSize(t)}
              </text>
            </g>
          ))}
          <path d={area} fill="var(--series-1)" fillOpacity={0.25} stroke="var(--series-1)" strokeWidth={1.5} />
          <path d={line((p) => p.total)} fill="none" stroke="var(--muted)" strokeWidth={1} strokeDasharray="4 4" />
          {active !== null && (
            <line x1={x(active)} x2={x(active)} y1={margin.top} y2={margin.top + plotH} className={styles.axis} />
          )}
          {labels.map((i) => (
            <text
              key={i}
              x={x(i)}
              y={height - 6}
              textAnchor={i === 0 ? 'start' : i === n - 1 ? 'end' : 'middle'}
              className={styles.tick}
            >
              {day(points[i])}
            </text>
          ))}
          <line x1={margin.left} x2={width - margin.right} y1={y(0)} y2={y(0)} className={styles.axis} />
        </svg>
      )}
      {a && active !== null && (
        <div
          className={styles.tip}
          style={{ left: Math.min(Math.max(x(active), 90), width - 90), top: margin.top }}
          role="status"
        >
          <strong>{day(a)}</strong>
          <div className={styles.tipRow}>
            <span className={styles.swatch} style={{ background: 'var(--series-1)' }} />
            <span>Used</span>
            <span className={styles.tipValue}>{formatSize(a.used)}</span>
          </div>
          <div className={styles.tipRow}>
            <span className={styles.swatch} style={{ background: 'var(--muted)' }} />
            <span>Size</span>
            <span className={styles.tipValue}>{formatSize(a.total)}</span>
          </div>
        </div>
      )}
    </div>
  )
}
