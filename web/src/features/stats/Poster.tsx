import { useState } from 'react'
import { plexImage } from '../../api/plexStats'
import styles from './StatsPage.module.css'

/** A Plex poster (or album cover), or the title's initial when there's none. */
export function Poster({
  path,
  title,
  width = 72,
  square = false,
}: {
  path?: string
  title: string
  width?: number
  /** Album covers are square. */
  square?: boolean
}) {
  const [failed, setFailed] = useState(false)
  const height = square ? width : Math.round(width * 1.5)
  const style = { width, height }
  if (!path || failed)
    return (
      <span className={styles.poster} style={style} aria-hidden="true">
        {title.slice(0, 1)}
      </span>
    )
  return (
    <img
      className={styles.poster}
      style={style}
      src={plexImage(path, width, height, square ? 'cover' : 'poster')}
      alt=""
      loading="lazy"
      onError={() => setFailed(true)}
    />
  )
}

/** A Plex user's picture, or their initial. */
export function Avatar({ src, name, size = 28 }: { src?: string; name: string; size?: number }) {
  const [failed, setFailed] = useState(false)
  const style = { width: size, height: size, fontSize: size * 0.45 }
  return src?.startsWith('http') && !failed ? (
    <img className={styles.avatar} style={style} src={src} alt="" loading="lazy" onError={() => setFailed(true)} />
  ) : (
    <span className={styles.avatar} style={style} aria-hidden="true">
      {name.slice(0, 1).toUpperCase()}
    </span>
  )
}
