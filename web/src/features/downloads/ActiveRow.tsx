import type { Download } from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Led, type Tone } from '../../components/ui/Led'
import { Progress } from '../../components/ui/Progress'
import { formatBytes, formatDuration, formatPercent, formatRate } from '../../lib/format'
import { appName, clientName, needsImport, pausable, recheckable, removable, stateOf } from './labels'
import { MediaTitle } from './MediaTitle'
import { Thumb } from './Thumb'
import { useRole } from '../../api/useRole'
import styles from './DownloadsPage.module.css'

const barTone: Record<Tone, 'accent' | 'warn' | 'err' | 'muted'> = {
  ok: 'accent',
  info: 'accent',
  warn: 'warn',
  err: 'err',
  off: 'muted',
}

export const titleOf = (d: Download) => d.media?.title ?? d.name

/** A failed download an app sent is retried: removed through the app, which
 *  blocklists the release and searches for another. */
export const retry = (d: Download) => d.state === 'failed' && !!d.media

/** One download: what it is, its progress and its actions, as a row or a
 *  card, with the poster when posters is set. */
export function ActiveRow({
  d,
  vpn,
  posters,
  onPause,
  onRemove,
  onRecheck,
  onDecide,
  onClear,
}: {
  d: Download
  vpn?: boolean
  posters: boolean
  onPause: () => void
  onRemove: () => void
  onRecheck: () => void
  onDecide: (reject: boolean) => void
  onClear: () => void
}) {
  const st = stateOf(d)
  const m = d.media
  const title = titleOf(d)
  const { canOperate } = useRole()
  const facts = [
    formatPercent(d.progress * 100),
    d.size > 0 && `${formatBytes(d.done)} of ${formatBytes(d.size)}`,
    d.down > 0 && formatRate(d.down),
    d.eta >= 0 && `${formatDuration(d.eta)} left`,
  ]
  const torrent = d.client === 'qbittorrent' && d.live && d.progress < 1
  const source = [m?.indexer, d.tracker, torrent && `${d.seeds} seeds · ${d.peers} peers`, vpn && 'through the VPN']
  const notes = m && m.health !== 'ok' ? m.messages : d.message ? [d.message] : []
  return (
    <li className={styles.row}>
      {posters && <Thumb app={m?.app} id={m?.itemId} size="md" />}
      <div className={styles.rowMain}>
        <div className={styles.head}>
          <div className={styles.what}>
            <MediaTitle
              app={m?.app}
              itemId={m?.itemId}
              episodeId={m?.episodeId}
              title={title}
              detail={m?.detail}
              strong
              className={styles.ellipsis}
            />
            {m && (m.detail || m.quality) && (
              <span className={styles.ellipsis}>{[m.detail, m.quality].filter(Boolean).join(' · ')}</span>
            )}
            <span className={`${styles.release} ${styles.ellipsis}`} title={d.name}>
              {m ? d.name : 'Added by hand'}
            </span>
          </div>
          <div className={styles.who}>
            <Badge tone={m ? 'default' : 'info'}>{m ? appName[m.app] : 'Manual'}</Badge>
            <Badge>{clientName[d.client]}</Badge>
          </div>
          <div className={styles.rowActions}>
            {canOperate && pausable(d) && (
              <Button
                size="sm"
                variant="ghost"
                aria-label={d.state === 'paused' ? `Resume ${title}` : `Pause ${title}`}
                tip={d.state === 'paused' ? 'Resume' : 'Pause'}
                onClick={onPause}
              >
                <Icon name={d.state === 'paused' ? 'play' : 'pause'} size={14} />
              </Button>
            )}
            {canOperate && needsImport(d) && (
              <>
                <Button
                  size="sm"
                  variant="primary"
                  tip="Import it as what the app matched"
                  onClick={() => onDecide(false)}
                >
                  Import…
                </Button>
                <Button size="sm" variant="ghost" tip="Blocklist it and search again" onClick={() => onDecide(true)}>
                  Wrong release…
                </Button>
              </>
            )}
            {canOperate && m?.clearable && !needsImport(d) && (
              <Button size="sm" variant="ghost" tip={`Take it off ${appName[m.app]}'s queue`} onClick={onClear}>
                Clear…
              </Button>
            )}
            {canOperate && recheckable(d) && (
              <Button size="sm" variant="ghost" tip="Check its files on disk again" onClick={onRecheck}>
                Recheck
              </Button>
            )}
            {canOperate && removable(d) && retry(d) && (
              <Button size="sm" variant="primary" tip="Blocklist it and search for another" onClick={onRemove}>
                Retry…
              </Button>
            )}
            {canOperate && removable(d) && !retry(d) && (
              <Button size="sm" variant="ghost" aria-label={`Remove ${title}`} tip="Remove…" onClick={onRemove}>
                <Icon name="close" size={14} />
              </Button>
            )}
          </div>
        </div>
        <Progress value={d.progress * 100} tone={barTone[st.tone]} label={`${title}: ${st.label}`} />
        <p className={styles.meta}>
          <Led tone={st.tone} label={st.label} />
          <span>{st.label}</span>
          {facts.filter(Boolean).map((f) => (
            <span key={String(f)}>· {f}</span>
          ))}
        </p>
        {source.some(Boolean) && <p className={`${styles.meta} muted`}>{source.filter(Boolean).join(' · ')}</p>}
        {notes.map((n) => (
          <p key={n} className={st.tone === 'err' ? 'error' : styles.note}>
            {n}
          </p>
        ))}
        {!d.live && (
          <p className={`${styles.meta} muted`}>
            {clientName[d.client]} can't be read, so these numbers are {m ? appName[m.app] : 'the app'}'s, updated about
            once a minute.
          </p>
        )}
      </div>
    </li>
  )
}
