import type { ReactNode } from 'react'
import styles from './PageHeader.module.css'

/** Page title row: small eyebrow label, heading, and right-aligned actions. */
export function PageHeader({
  eyebrow,
  title,
  actions,
}: {
  eyebrow?: ReactNode
  title: ReactNode
  actions?: ReactNode
}) {
  return (
    <header className={styles.header}>
      <div>
        {eyebrow && <div className="label">{eyebrow}</div>}
        <h1 className={styles.title}>{title}</h1>
      </div>
      {actions && <div className={styles.actions}>{actions}</div>}
    </header>
  )
}
