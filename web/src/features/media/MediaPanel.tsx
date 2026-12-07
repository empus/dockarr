import { useState } from 'react'
import { useMediaDetails, type MediaDetails, type MediaLink, type MediaPreview, type MediaRef } from '../../api/media'
import { useAppAddress } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Kbd } from '../../components/ui/Kbd'
import { useHotkeys } from '../../lib/hotkeys'
import { formatDuration } from '../../lib/format'
import { MediaSections } from './MediaSections'
import styles from './MediaPanel.module.css'

const apps: Record<MediaLink['app'], { name: string; key: string }> = {
  plex: { name: 'Plex', key: 'p' },
  sonarr: { name: 'Sonarr', key: 's' },
  radarr: { name: 'Radarr', key: 'r' },
  seerr: { name: 'Seerr', key: 'e' },
}

/** Each link's full address, for the apps this browser can reach. */
function useLinks(d?: MediaDetails) {
  const address = useAppAddress()
  return (d?.links ?? []).flatMap((l) => {
    const url = l.app === 'plex' ? l.url : address(l.app) && address(l.app) + l.url
    return url ? [{ ...l, url, ...apps[l.app] }] : []
  })
}

/** The details panel: what every app knows about an item, with links to
 *  open it in each. It shows what the page knew while the rest loads. */
export function MediaPanel({ item, preview, onClose }: { item: MediaRef; preview: MediaPreview; onClose: () => void }) {
  const { data: d, error } = useMediaDetails(item)
  const links = useLinks(d)
  useHotkeys(
    links.map((l) => ({
      keys: l.key,
      label: `Open in ${l.name}`,
      group: 'Details',
      run: () => window.open(l.url, '_blank', 'noopener,noreferrer'),
    })),
  )
  const title = d?.title || preview.title
  const subtitle = d ? d.subtitle : preview.subtitle
  const facts = d ? [d.year || '', d.minutes ? formatDuration(d.minutes * 60) : '', d.studio ?? ''].filter(Boolean) : []

  return (
    <div className={styles.panel}>
      <div className={styles.hero}>
        <Cover src={d?.poster || preview.poster} title={title} />
        <div className={styles.heading}>
          <h2 className={styles.title}>{title}</h2>
          {subtitle && <p className={styles.subtitle}>{subtitle}</p>}
          {d && (
            <>
              <p className={styles.facts}>
                {facts.join(' · ')}
                {d.rated && <Badge>{d.rated}</Badge>}
                {d.genres.map((g) => (
                  <span key={g} className={styles.tag}>
                    {g}
                  </span>
                ))}
              </p>
              {d.ratings.length > 0 && (
                <p className={styles.ratings}>
                  {d.ratings.map((r) => (
                    <span key={r.source}>
                      {r.source} <strong>{r.value}</strong>
                    </span>
                  ))}
                </p>
              )}
              {(d.directors.length > 0 || d.cast.length > 0) && (
                <p className={styles.people}>
                  {d.directors.length > 0 && `${d.directors.join(', ')}${d.cast.length ? ' · ' : ''}`}
                  {d.cast.join(', ')}
                </p>
              )}
            </>
          )}
          {links.length > 0 && (
            <div className={styles.links}>
              {links.map((l, i) => (
                <a
                  key={l.app}
                  className={`${styles.open} ${i === 0 ? styles.first : ''}`}
                  href={l.url}
                  target="_blank"
                  rel="noreferrer"
                  title={`Open in ${l.name} (new tab)`}
                >
                  {l.name}
                  <Icon name="external" size={12} />
                  <Kbd keys={l.key} />
                </a>
              ))}
            </div>
          )}
        </div>
        <Button size="sm" variant="ghost" className={styles.close} onClick={onClose} data-autofocus>
          Close <Kbd keys="Escape" />
        </Button>
      </div>

      {error ? (
        <p role="alert" className={`error ${styles.section}`}>
          {error.message}
        </p>
      ) : !d ? (
        <p className={`muted ${styles.section}`}>Asking Plex, Sonarr, Radarr and Seerr…</p>
      ) : (
        <>
          {(d.tagline || d.summary) && <Summary tagline={d.tagline} text={d.summary} />}
          <MediaSections d={d} />
          {d.errors.length > 0 && (
            <div className={styles.section}>
              {d.errors.map((e) => (
                <p key={e} className={`muted ${styles.small}`}>
                  Couldn't read {e}
                </p>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  )
}

/** The poster, or the title's initial when there's none. */
function Cover({ src, title }: { src?: string; title: string }) {
  const [failed, setFailed] = useState<string>()
  return src && failed !== src ? (
    <img className={styles.poster} src={src} alt="" onError={() => setFailed(src)} />
  ) : (
    <span className={styles.poster} aria-hidden="true">
      {title.slice(0, 1)}
    </span>
  )
}

/** The summary, three lines until asked for more. */
function Summary({ tagline, text }: { tagline?: string; text?: string }) {
  const [more, setMore] = useState(false)
  const long = (text?.length ?? 0) > 260
  return (
    <div className={styles.section}>
      {tagline && <p className={styles.tagline}>{tagline}</p>}
      {text && <p className={more || !long ? styles.summary : `${styles.summary} ${styles.clamp}`}>{text}</p>}
      {long && (
        <button type="button" className={styles.more} onClick={() => setMore(!more)} aria-expanded={more}>
          {more ? 'Less' : 'More'}
        </button>
      )}
    </div>
  )
}
