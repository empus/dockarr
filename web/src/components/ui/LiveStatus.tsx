import type { ReactNode } from 'react'
import { Led, type Tone } from './Led'
import styles from './LiveStatus.module.css'

/** A status that updates on its own: a light, a label, details, and a "live" tag. As a card, the details go
 *  below the label instead of beside it. */
export function LiveStatus({
  tone,
  label,
  card,
  children,
}: {
  tone: Tone
  label: string
  card?: boolean
  children?: ReactNode
}) {
  if (card)
    return (
      <div className={`${styles.status} ${styles.card}`} role="status" aria-live="polite">
        <div className={styles.cardHead}>
          <Led tone={tone} label={label} />
          <strong>{label}</strong>
          <span className={styles.live}>live</span>
        </div>
        {children && <div className={styles.cardBody}>{children}</div>}
      </div>
    )
  return (
    <div className={styles.status} role="status" aria-live="polite">
      <Led tone={tone} label={label} />
      <strong>{label}</strong>
      {children}
      <span className={styles.live}>live</span>
    </div>
  )
}

/** Monospace text inside a LiveStatus, e.g. an address. */
export function Mono({ children }: { children: ReactNode }) {
  return <span className={styles.mono}>{children}</span>
}
