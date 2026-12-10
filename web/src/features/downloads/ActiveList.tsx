import { useState } from 'react'
import {
  useImportDownload,
  usePauseDownload,
  useRejectDownload,
  useRemoveDownload,
  type Download,
} from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Icon } from '../../components/ui/Icon'
import { Led, type Tone } from '../../components/ui/Led'
import { Progress } from '../../components/ui/Progress'
import { Switch } from '../../components/ui/Switch'
import { formatBytes, formatDuration, formatPercent, formatRate } from '../../lib/format'
import { appName, clientName, needsImport, pausable, removable, stateOf } from './labels'
import { MediaTitle } from './MediaTitle'
import { useRole } from '../../api/useRole'
import styles from './DownloadsPage.module.css'

const barTone: Record<Tone, 'accent' | 'warn' | 'err' | 'muted'> = {
  ok: 'accent',
  info: 'accent',
  warn: 'warn',
  err: 'err',
  off: 'muted',
}

const titleOf = (d: Download) => d.media?.title ?? d.name

/** A failed download an app sent is retried: removed through the app, which
 *  blocklists the release and searches for another. */
const retry = (d: Download) => d.state === 'failed' && !!d.media

/** Downloads in progress or waiting to be imported, each with its progress,
 *  what it is and where it comes from, and pause, resume and remove. One
 *  Sonarr or Radarr holds for a manual import can be imported or rejected. */
export function ActiveList({ items, vpn, empty }: { items: Download[]; vpn: Record<string, boolean>; empty: string }) {
  const pause = usePauseDownload()
  const remove = useRemoveDownload()
  const [removing, setRemoving] = useState<Download>()
  const [blocklist, setBlocklist] = useState(true)
  const importIt = useImportDownload()
  const reject = useRejectDownload()
  const [deciding, setDeciding] = useState<{ d: Download; reject: boolean }>()
  const error = pause.error ?? remove.error ?? importIt.error ?? reject.error
  const reset = () => [pause, remove, importIt, reject].forEach((m) => m.reset())

  return (
    <>
      {error && (
        <p role="alert" className="error">
          {error.message}
        </p>
      )}
      {importIt.data && (
        <p role="status" className={styles.note}>
          {importIt.data.imported === 1 ? 'Importing 1 file.' : `Importing ${importIt.data.imported} files.`}
          {importIt.data.skipped.length > 0 && ` Left out: ${importIt.data.skipped.join('; ')}.`}
        </p>
      )}
      {reject.isSuccess && (
        <p role="status" className={styles.note}>
          Rejected: it's blocklisted and a search for another release has started.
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
                reset()
                pause.mutate({ client: d.client, id: d.id, pause: d.state !== 'paused' })
              }}
              onRemove={() => {
                reset()
                setBlocklist(true)
                setRemoving(d)
              }}
              onDecide={(rejectIt) => {
                reset()
                setDeciding({ d, reject: rejectIt })
              }}
            />
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={!!removing}
        title={removing ? `${retry(removing) ? 'Retry' : 'Remove'} ${titleOf(removing)}?` : ''}
        confirmLabel={removing && retry(removing) ? 'Retry' : 'Remove'}
        tone="warn"
        onConfirm={() =>
          removing &&
          remove.mutate({ client: removing.client, id: removing.id, blocklist: !!removing.media && blocklist })
        }
        onClose={() => setRemoving(undefined)}
      >
        {removing && retry(removing) && (
          <p>
            {appName[removing.media!.app]} removes the failed download from {clientName[removing.client]} with its
            files, blocklists the release and searches for another. Nothing in your library is touched.
          </p>
        )}
        {removing && !retry(removing) && (
          <>
            <p>
              {removing.media
                ? `${appName[removing.media.app]} removes it from ${clientName[removing.client]}`
                : `${clientName[removing.client]} removes it`}{' '}
              and deletes what it has downloaded{removing.state === 'failed' ? '' : ' so far'} (
              {formatBytes(removing.done)} of {formatBytes(removing.size)}). Nothing in your library is touched.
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
      <ConfirmDialog
        open={!!deciding}
        title={deciding ? `${deciding.reject ? 'Reject' : 'Import'} ${titleOf(deciding.d)}?` : ''}
        confirmLabel={deciding?.reject ? 'Reject and search again' : 'Import'}
        tone={deciding?.reject ? 'warn' : 'primary'}
        onConfirm={() => {
          if (!deciding) return
          const ref = { client: deciding.d.client, id: deciding.d.id }
          if (deciding.reject) reject.mutate(ref)
          else importIt.mutate(ref)
        }}
        onClose={() => setDeciding(undefined)}
      >
        {deciding?.d.media && <Decision d={deciding.d} reject={deciding.reject} />}
      </ConfirmDialog>
    </>
  )
}

/** What importing or rejecting a held download does, with the release
 *  name next to what the app matched it to, so you can judge the match. */
function Decision({ d, reject }: { d: Download; reject: boolean }) {
  const app = appName[d.media!.app]
  return (
    <>
      <dl className={styles.match}>
        <dt>Release</dt>
        <dd className="mono">{d.name}</dd>
        <dt>{app} matched it to</dt>
        <dd>{[d.media!.title, d.media!.detail].filter(Boolean).join(' · ')}</dd>
      </dl>
      <p>
        {reject
          ? `${app} blocklists this release and searches for another. The downloaded files stay in ${clientName[d.client]}: remove them there when you no longer want to seed them.`
          : `${app} imports it as that, the same as its own Manual Import. Only do this if the release really is it. The download keeps seeding.`}
      </p>
    </>
  )
}

function Row({
  d,
  vpn,
  onPause,
  onRemove,
  onDecide,
}: {
  d: Download
  vpn?: boolean
  onPause: () => void
  onRemove: () => void
  onDecide: (reject: boolean) => void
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
    </li>
  )
}
