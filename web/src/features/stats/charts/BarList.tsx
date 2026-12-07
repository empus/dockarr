import type { ReactNode } from 'react'
import styles from './charts.module.css'

export type BarItem = {
  key: string
  label: ReactNode
  value: number
  /** The value as shown. */
  text: string
  /** Shown after the label, muted. */
  note?: string
  onSelect?: () => void
}

/** Ranked horizontal bars with their values written beside them. */
export function BarList({
  items,
  label,
  color = 'var(--series-1)',
}: {
  items: BarItem[]
  label: string
  color?: string
}) {
  const max = Math.max(1, ...items.map((i) => i.value))
  if (items.length === 0) return <p className="muted">Nothing played in this range.</p>
  return (
    <ol className={styles.bars} aria-label={label}>
      {items.map((i) => {
        const body = (
          <>
            <span className={styles.barLabel}>
              {i.label}
              {i.note && <span className="muted"> {i.note}</span>}
            </span>
            <span className={styles.barValue}>{i.text}</span>
            <span className={styles.barTrack} aria-hidden="true">
              <span className={styles.barFill} style={{ width: `${(i.value / max) * 100}%`, background: color }} />
            </span>
          </>
        )
        return (
          <li key={i.key}>
            {i.onSelect ? (
              <button type="button" className={styles.barRow} onClick={i.onSelect}>
                {body}
              </button>
            ) : (
              <div className={styles.barRow}>{body}</div>
            )}
          </li>
        )
      })}
    </ol>
  )
}
