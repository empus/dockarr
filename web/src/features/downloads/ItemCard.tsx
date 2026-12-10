import type { ReactNode } from 'react'
import type { Arr } from '../../api/downloads'
import { Thumb } from './Thumb'
import styles from './DownloadsPage.module.css'

/** One item as a card, with its poster when posters are on. */
export function ItemCard({
  app,
  id,
  posters,
  children,
}: {
  app?: Arr
  id?: number
  posters: boolean
  children: ReactNode
}) {
  return (
    <li className={styles.row}>
      {posters && <Thumb app={app} id={id} size="md" />}
      <div className={styles.rowMain}>{children}</div>
    </li>
  )
}

/** A table cell's title, after a small poster when posters are on. */
export function Titled({
  app,
  id,
  posters,
  children,
}: {
  app?: Arr
  id?: number
  posters: boolean
  children: ReactNode
}) {
  if (!posters) return children
  return (
    <span className={styles.titled}>
      <Thumb app={app} id={id} />
      <span className={styles.ellipsis}>{children}</span>
    </span>
  )
}
