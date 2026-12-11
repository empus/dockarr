import type { ReactNode } from 'react'
import styles from './Notice.module.css'

/** Something to act on, in the accent colour (a standing risk in the
 *  warning colour, something that failed in the error colour): a sentence
 *  and its action. Every banner at the top of a page or panel is one. */
export function Notice({
  action,
  tone = 'accent',
  children,
}: {
  action?: ReactNode
  tone?: 'accent' | 'warn' | 'err'
  children: ReactNode
}) {
  return (
    <div className={`${styles.notice} ${styles[tone]}`} role={tone === 'err' ? 'alert' : 'status'}>
      {children}
      {action}
    </div>
  )
}
