import type { ReactNode } from 'react'
import styles from './Badge.module.css'

export type BadgeTone = 'default' | 'ok' | 'warn' | 'err' | 'info' | 'accent'

/** Small uppercase status tag. */
export function Badge({ tone = 'default', children }: { tone?: BadgeTone; children: ReactNode }) {
  return <span className={`${styles.badge} ${styles[tone]}`}>{children}</span>
}
