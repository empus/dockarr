import { useState } from 'react'
import type { Tally } from '../../../api/plexStats'
import { formatValue, value, type Metric } from '../metric'
import styles from './charts.module.css'

/** Weekdays, Monday first, as indexes into Sunday-first data. */
export const weekdays = [1, 2, 3, 4, 5, 6, 0].map((d) => ({
  index: d,
  short: new Date(2024, 0, 7 + d).toLocaleDateString(undefined, { weekday: 'short' }),
  long: new Date(2024, 0, 7 + d).toLocaleDateString(undefined, { weekday: 'long' }),
}))

export const hourLabel = (h: number) => `${String(h).padStart(2, '0')}:00`

/** When people watch: a weekday × hour grid, darker to brighter with use. */
export function Heatmap({ data, metric }: { data: Tally[][]; metric: Metric }) {
  const [hover, setHover] = useState<{ d: number; h: number } | null>(null)
  const max = Math.max(1, ...data.flat().map((t) => value(t, metric)))
  const fill = (v: number) =>
    v === 0 ? undefined : `color-mix(in oklab, var(--series-1) ${Math.round(18 + (v / max) * 82)}%, var(--inset))`
  const shown = hover && data[hover.d]?.[hover.h]

  return (
    <div className={styles.heatmap}>
      <div className={styles.heatGrid} aria-hidden="true" onMouseLeave={() => setHover(null)}>
        <span />
        {Array.from({ length: 24 }, (_, h) => (
          <span key={h} className={styles.heatHour}>
            {h % 3 === 0 ? h : ''}
          </span>
        ))}
        {weekdays.map((w) => (
          <div key={w.index} className={styles.heatRow}>
            <span className={styles.heatDay}>{w.short}</span>
            {data[w.index].map((t, h) => (
              <span
                key={h}
                className={styles.cell}
                style={{ background: fill(value(t, metric)) }}
                onMouseEnter={() => setHover({ d: w.index, h })}
              />
            ))}
          </div>
        ))}
      </div>
      <p className={styles.heatCaption} role="status">
        {shown && hover ? (
          <>
            <strong>
              {weekdays.find((w) => w.index === hover.d)?.long} {hourLabel(hover.h)}–{hourLabel((hover.h + 1) % 24)}
            </strong>{' '}
            · {formatValue(shown.plays, 'plays')} plays · {formatValue(shown.seconds, 'time')}
          </>
        ) : (
          <span className={styles.scale}>
            Less <span className={styles.ramp} /> More · hover a square for its numbers
          </span>
        )}
      </p>
    </div>
  )
}
