import type { ReactNode } from 'react'
import styles from './Notice.module.css'

/** Something to act on, in the accent colour (or a standing risk, in the
 *  warning colour): a sentence and its action. */
export function Notice({
  action,
  tone = 'accent',
  children,
}: {
  action?: ReactNode
  tone?: 'accent' | 'warn'
  children: ReactNode
}) {
  return (
    <div className={`${styles.notice} ${styles[tone]}`} role="status">
      {children}
      {action}
    </div>
  )
}
