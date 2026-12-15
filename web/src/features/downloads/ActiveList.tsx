import { useState } from 'react'
import {
  useClearDownload,
  useImportDownload,
  usePauseDownload,
  useRecheckDownload,
  useRejectDownload,
  useRemoveDownload,
  type Download,
} from '../../api/downloads'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { ShowMore } from '../../components/ui/ShowMore'
import { Switch } from '../../components/ui/Switch'
import { formatBytes } from '../../lib/format'
import { useProgressive } from '../../lib/useProgressive'
import { ActiveRow, retry, titleOf } from './ActiveRow'
import { appName, clientName, lost } from './labels'
import styles from './DownloadsPage.module.css'

/** Downloads in progress or waiting to be imported, each with its progress,
 *  what it is and where it comes from, and pause, resume and remove. One
 *  Sonarr or Radarr holds for a manual import can be imported or rejected,
 *  and a finished one it finds nothing to import from cleared. */
export function ActiveList({
  items,
  vpn,
  empty,
  view,
  reset: start,
}: {
  items: Download[]
  vpn: Record<string, boolean>
  empty: string
  view: { cards: boolean; posters: boolean }
  /** Changes when the filters do, to show from the top again. */
  reset: string
}) {
  const pause = usePauseDownload()
  const remove = useRemoveDownload()
  const [removing, setRemoving] = useState<Download>()
  const [blocklist, setBlocklist] = useState(true)
  const importIt = useImportDownload()
  const reject = useRejectDownload()
  const [deciding, setDeciding] = useState<{ d: Download; reject: boolean }>()
  const clear = useClearDownload()
  const [clearing, setClearing] = useState<Download>()
  const recheck = useRecheckDownload()
  const error = pause.error ?? remove.error ?? importIt.error ?? reject.error ?? clear.error ?? recheck.error
  const reset = () => [pause, remove, importIt, reject, clear, recheck].forEach((m) => m.reset())
  const { shown, showMore } = useProgressive(items, start)

  return (
    <>
      {error && (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      )}
      {importIt.data && (
        <Notice>
          <p>
            {importIt.data.imported === 1 ? 'Importing 1 file.' : `Importing ${importIt.data.imported} files.`}
            {importIt.data.skipped.length > 0 && ` Left out: ${importIt.data.skipped.join('; ')}.`}
          </p>
        </Notice>
      )}
      {reject.isSuccess && (
        <Notice>
          <p>Rejected: it's blocklisted and a search for another release has started.</p>
        </Notice>
      )}
      {items.length === 0 ? (
        <p className="muted">{empty}</p>
      ) : (
        <ul className={view.cards ? styles.cards : styles.list}>
          {shown.map((d) => (
            <ActiveRow
              key={d.client + d.id}
              d={d}
              vpn={vpn[d.client]}
              posters={view.posters}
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
              onClear={() => {
                reset()
                setClearing(d)
              }}
              onRecheck={() => {
                reset()
                recheck.mutate({ client: d.client, id: d.id })
              }}
            />
          ))}
        </ul>
      )}
      <ShowMore shown={shown.length} total={items.length} onMore={showMore} />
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
        {removing && !retry(removing) && lost(removing) && (
          <p>
            {clientName[removing.client]} forgets it. Its files are already gone, so nothing is deleted. Recheck first
            if you put them back.
          </p>
        )}
        {removing && !retry(removing) && !lost(removing) && (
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
      <ConfirmDialog
        open={!!clearing}
        title={clearing ? `Clear ${titleOf(clearing)} from ${appName[clearing.media!.app]}'s queue?` : ''}
        confirmLabel="Clear"
        onConfirm={() => clearing && clear.mutate({ client: clearing.client, id: clearing.id })}
        onClose={() => setClearing(undefined)}
      >
        {clearing?.media && (
          <p>
            {appName[clearing.media.app]} stops trying to import it. Nothing is deleted, blocklisted or searched for:
            what it imported stays in your library, and {clientName[clearing.client]} keeps the download. Episodes it
            didn't have stay missing; unmonitor them in {appName[clearing.media.app]} unless you want it to search for
            them.
          </p>
        )}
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
