import { useState, type KeyboardEvent } from 'react'
import type { Chart } from '../../../api/plexStats'
import { useWidth } from '../../../lib/useWidth'
import { formatValue, niceTicks, periodLabel, seriesColor, value, type Metric } from '../metric'
import styles from './charts.module.css'

const margin = { top: 8, right: 4, bottom: 24, left: 52 }

/** A path for a bar with rounded top corners (radius r). */
function bar(x: number, y: number, w: number, h: number, r: number) {
  r = Math.min(r, w / 2, h)
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`
}

/**
 * Stacked columns over periods, one segment per series. Hovering, or the
 * arrow keys once focused, show a period's breakdown.
 */
export function StackedChart({
  chart,
  metric,
  granularity,
  label,
  height = 220,
}: {
  chart: Chart
  metric: Metric
  granularity: string
  /** What the chart shows, for screen readers. */
  label: string
  height?: number
}) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const [active, setActive] = useState<number | null>(null)
  const n = chart.categories.length
  const totals = chart.categories.map((_, i) => chart.series.reduce((sum, s) => sum + value(s.values[i], metric), 0))
  const ticks = niceTicks(Math.max(0, ...totals), metric)
  const top = ticks[ticks.length - 1] || 1
  const plotW = Math.max(0, width - margin.left - margin.right)
  const plotH = height - margin.top - margin.bottom
  const band = n ? plotW / n : 0
  const barW = Math.max(1, Math.min(28, band * (band > 6 ? 0.7 : 1)))
  const y = (v: number) => margin.top + plotH - (v / top) * plotH
  const every = Math.max(1, Math.ceil(64 / Math.max(band, 1))) // keep x labels apart

  const pick = (clientX: number, el: Element) => {
    const x = clientX - el.getBoundingClientRect().left - margin.left
    const i = Math.floor(x / band)
    setActive(i >= 0 && i < n ? i : null)
  }
  const keys = (e: KeyboardEvent) => {
    const step = { ArrowRight: 1, ArrowLeft: -1, Home: -n, End: n }[e.key]
    if (!step || !n) return
    e.preventDefault()
    setActive((i) => Math.min(n - 1, Math.max(0, (i ?? (step > 0 ? -1 : n)) + step)))
  }

  const tipLeft = active === null ? 0 : margin.left + band * (active + 0.5)
  const total = totals.reduce((a, b) => a + b, 0)

  return (
    <div
      ref={ref}
      className={styles.chart}
      tabIndex={0}
      role="group"
      aria-label={`${label}: ${formatValue(total, metric)} in all. Use the arrow keys to read each period.`}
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
                {formatValue(t, metric)}
              </text>
            </g>
          ))}
          {active !== null && (
            <rect x={margin.left + band * active} y={margin.top} width={band} height={plotH} className={styles.hover} />
          )}
          {chart.categories.map((c, i) => {
            let base = 0
            const x = margin.left + band * i + (band - barW) / 2
            const parts = chart.series
              .map((s) => ({ key: s.key, v: value(s.values[i], metric) }))
              .filter((p) => p.v > 0)
            return (
              <g key={c}>
                {parts.map((p, j) => {
                  const y0 = y(base)
                  base += p.v
                  const h = y0 - y(base)
                  return (
                    <path
                      key={p.key}
                      d={bar(x, y(base), barW, h, j === parts.length - 1 ? 4 : 0)}
                      fill={seriesColor(p.key)}
                      className={styles.segment}
                    />
                  )
                })}
                {i % every === 0 && (
                  <text x={x + barW / 2} y={height - 6} textAnchor="middle" className={styles.tick}>
                    {periodLabel(c, granularity)}
                  </text>
                )}
              </g>
            )
          })}
          <line x1={margin.left} x2={width - margin.right} y1={y(0)} y2={y(0)} className={styles.axis} />
        </svg>
      )}
      {active !== null && (
        <div
          className={styles.tip}
          style={{ left: Math.min(Math.max(tipLeft, 90), width - 90), top: margin.top }}
          role="status"
        >
          <strong>{periodLabel(chart.categories[active], granularity, true)}</strong>
          {chart.series.map((s) => (
            <div key={s.key} className={styles.tipRow}>
              <span className={styles.swatch} style={{ background: seriesColor(s.key) }} />
              <span>{s.label}</span>
              <span className={styles.tipValue}>{formatValue(value(s.values[active], metric), metric)}</span>
            </div>
          ))}
          {chart.series.length > 1 && (
            <div className={`${styles.tipRow} ${styles.tipTotal}`}>
              <span />
              <span>Total</span>
              <span className={styles.tipValue}>{formatValue(totals[active], metric)}</span>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
