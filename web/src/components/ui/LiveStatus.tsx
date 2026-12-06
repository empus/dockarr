import type { ReactNode } from 'react'
import { Led, type Tone } from './Led'
import styles from './LiveStatus.module.css'

/** A status that updates on its own: a light, a label, details, and a "live" tag. */
export function LiveStatus({ tone, label, children }: { tone: Tone; label: string; children?: ReactNode }) {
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
