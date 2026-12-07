import type { ReactNode } from 'react'
import styles from './Notice.module.css'

/** Something to act on, in the accent colour: a sentence and its action. */
export function Notice({ action, children }: { action?: ReactNode; children: ReactNode }) {
  return (
    <div className={styles.notice} role="status">
      {children}
      {action}
    </div>
  )
}
