import type { ReactNode } from 'react'
import styles from './PageHeader.module.css'

/** Page title row: small eyebrow label, heading, and right-aligned actions.
 *  With wideActions, phones give the actions a full-width row of their own. */
export function PageHeader({
  eyebrow,
  title,
  actions,
  wideActions,
}: {
  eyebrow?: ReactNode
  title: ReactNode
  actions?: ReactNode
  wideActions?: boolean
}) {
  return (
    <header className={styles.header}>
      <div className={styles.heading}>
        {eyebrow && <div className="label">{eyebrow}</div>}
        <h1 className={styles.title}>{title}</h1>
      </div>
      {actions && <div className={wideActions ? `${styles.actions} ${styles.wide}` : styles.actions}>{actions}</div>}
    </header>
  )
}
