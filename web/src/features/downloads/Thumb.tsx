import { useState } from 'react'
import type { Arr } from '../../api/downloads'
import styles from './Thumb.module.css'

/** A series' or film's poster from Sonarr or Radarr, as a thumbnail; a
 *  blank tile when there's none, so rows stay lined up. */
export function Thumb({ app, id, size = 'sm' }: { app?: Arr; id?: number; size?: 'sm' | 'md' }) {
  const [failed, setFailed] = useState(false)
  const cls = `${styles.thumb} ${styles[size]}`
  if (!app || !id || failed) return <span className={cls} aria-hidden="true" />
  return (
    <img
      className={cls}
      src={`/api/media/poster?app=${app}&id=${id}&size=small`}
      alt=""
      loading="lazy"
      onError={() => setFailed(true)}
    />
  )
}
