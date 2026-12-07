import { useId, type ReactNode } from 'react'
import styles from './ListPanel.module.css'

/** Item styles for a ListPanel's list: list, item, name, actions, and the
 *  result, ok and error notes. */
export const listStyles = styles

/** A framed list with a title and an action beside it, e.g. the indexers. */
export function ListPanel({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  const id = useId()
  return (
    <section className={styles.panel} aria-labelledby={id}>
      <div className={styles.head}>
        <h3 id={id} className={styles.title}>
          {title}
        </h3>
        {action}
      </div>
      {children}
    </section>
  )
}
