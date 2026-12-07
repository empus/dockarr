import { useState } from 'react'
import { usePauseDownload, useRemoveDownload, type Download } from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Icon } from '../../components/ui/Icon'
import { Led, type Tone } from '../../components/ui/Led'
import { Progress } from '../../components/ui/Progress'
import { Switch } from '../../components/ui/Switch'
import { formatBytes, formatDuration, formatPercent, formatRate } from '../../lib/format'
import { appName, clientName, pausable, removable, stateOf } from './labels'
import { MediaTitle } from './MediaTitle'
import styles from './DownloadsPage.module.css'

const barTone: Record<Tone, 'accent' | 'warn' | 'err' | 'muted'> = {
  ok: 'accent',
  info: 'accent',
  warn: 'warn',
  err: 'err',
  off: 'muted',
}

const titleOf = (d: Download) => d.media?.title ?? d.name

/** Downloads in progress or waiting to be imported, each with its progress,
 *  what it is and where it comes from, and pause, resume and remove. */
export function ActiveList({ items, vpn, empty }: { items: Download[]; vpn: Record<string, boolean>; empty: string }) {
  const pause = usePauseDownload()
  const remove = useRemoveDownload()
  const [removing, setRemoving] = useState<Download>()
  const [blocklist, setBlocklist] = useState(true)
  const error = pause.error ?? remove.error

  return (
    <>
      {error && (
        <p role="alert" className="error">
          {error.message}
        </p>
      )}
      {items.length === 0 ? (
        <p className="muted">{empty}</p>
      ) : (
        <ul className={styles.list}>
          {items.map((d) => (
            <Row
              key={d.client + d.id}
              d={d}
              vpn={vpn[d.client]}
              onPause={() => {
                remove.reset()
                pause.mutate({ client: d.client, id: d.id, pause: d.state !== 'paused' })
              }}
              onRemove={() => {
                pause.reset()
                setBlocklist(true)
                setRemoving(d)
              }}
            />
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={!!removing}
        title={removing ? `Remove ${titleOf(removing)}?` : ''}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() =>
          removing &&
          remove.mutate({ client: removing.client, id: removing.id, blocklist: !!removing.media && blocklist })
        }
        onClose={() => setRemoving(undefined)}
      >
        {removing && (
          <>
            <p>
              {removing.media
                ? `${appName[removing.media.app]} removes it from ${clientName[removing.client]}`
                : `${clientName[removing.client]} removes it`}{' '}
              and deletes what it has downloaded so far ({formatBytes(removing.done)} of {formatBytes(removing.size)}).
              Nothing in your library is touched.
            </p>
            {removing.media && (
              <Switch
                label="Don't grab this release again, and search for another"
                checked={blocklist}
                onChange={(e) => setBlocklist(e.target.checked)}
              />
            )}
          </>
        )}
      </ConfirmDialog>
    </>
  )
}

function Row({ d, vpn, onPause, onRemove }: { d: Download; vpn?: boolean; onPause: () => void; onRemove: () => void }) {
  const st = stateOf(d)
  const m = d.media
  const title = titleOf(d)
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
          {pausable(d) && (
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
          {removable(d) && (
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
    </li>
  )
}
