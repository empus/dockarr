import type { ReactNode } from 'react'
import styles from './Locked.module.css'

/** Disables every control inside when locked (a read-only view of a form),
 *  without changing the layout. */
export function Locked({ locked, children }: { locked: boolean; children: ReactNode }) {
  return (
    <fieldset disabled={locked} className={styles.locked}>
      {children}
    </fieldset>
  )
}
