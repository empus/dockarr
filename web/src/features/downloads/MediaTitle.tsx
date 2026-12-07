import type { Arr } from '../../api/downloads'
import { MediaButton, MediaEye } from '../media/MediaButton'

/** A title that opens its details when Sonarr or Radarr knows it (itemId). */
export function MediaTitle({
  app,
  itemId,
  episodeId,
  title,
  detail,
  strong = false,
  className,
}: {
  app?: Arr
  itemId?: number
  episodeId?: number
  title: string
  detail?: string
  strong?: boolean
  className?: string
}) {
  const text = strong ? <strong className={className}>{title}</strong> : <span className={className}>{title}</span>
  if (!app || !itemId) return text
  const item = { app, id: itemId, ...(app === 'sonarr' && episodeId ? { episode: episodeId } : {}) }
  return (
    <MediaButton item={item} preview={{ title, subtitle: detail }}>
      {text}
      <MediaEye />
    </MediaButton>
  )
}
