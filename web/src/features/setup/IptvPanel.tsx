import { useState } from 'react'
import { busy, useIptvSources, useRemoveIptvSource, type IptvSource } from '../../api/livetv'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { ListPanel, listStyles as styles } from '../../components/ui/ListPanel'
import { useHotkeys } from '../../lib/hotkeys'
import { IptvDialog } from './IptvDialog'
import { useRole } from '../../api/useRole'

const kindLabel = { m3u: 'M3U', xtream: 'Xtream Codes', epg: 'Guide' } as const

/** Dispatcharr's IPTV playlists and guides, with adding and removing. Calls onChange after a change. */
export function IptvPanel({
  onChange,
  hotkeys = true,
}: {
  onChange: () => void
  /** Register its shortcut (i); off where it's embedded in another page. */
  hotkeys?: boolean
}) {
  const { data: sources = [], error, isLoading } = useIptvSources()
  const remove = useRemoveIptvSource()
  const { canAdmin } = useRole()
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<IptvSource | null>(null)

  useHotkeys(
    hotkeys && canAdmin ? [{ keys: 'i', label: 'Add IPTV source', group: 'Settings', run: () => setAdding(true) }] : [],
  )

  return (
    <ListPanel
      title="IPTV sources in Dispatcharr"
      action={
        canAdmin && (
          <Button variant="primary" shortcut={hotkeys ? 'i' : undefined} onClick={() => setAdding(true)}>
            Add source
          </Button>
        )
      }
    >
      {error ? (
        <p role="alert" className={styles.error}>
          {error.message}
        </p>
      ) : isLoading ? (
        <p className="muted">Loading…</p>
      ) : sources.length === 0 ? (
        <p className="muted">
          None yet. Add the M3U playlist or Xtream Codes login from your IPTV provider, and a guide if its playlist has
          none.
        </p>
      ) : (
        <ul className={styles.list}>
          {sources.map((s) => (
            <li key={s.kind + s.id} className={styles.item}>
              <span className={styles.name}>{s.name}</span>
              <Badge>{kindLabel[s.kind]}</Badge>
              {s.host && <span className="muted">{s.host}</span>}
              {s.maxStreams ? <Badge>{s.maxStreams} at once</Badge> : null}
              {!s.active && <Badge tone="warn">off</Badge>}
              {busy(s.status) && <Badge tone="info">reading…</Badge>}
              {s.status === 'error' && (
                <span className={styles.error}>{s.message || 'Dispatcharr couldn’t read it'}</span>
              )}
              {canAdmin && (
                <span className={styles.actions}>
                  <Button size="sm" variant="ghost" onClick={() => setRemoving(s)}>
                    Remove
                  </Button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {remove.error && (
        <p role="alert" className={styles.error}>
          {remove.error.message}
        </p>
      )}
      <IptvDialog
        open={adding}
        onClose={() => setAdding(false)}
        onDone={() => {
          setAdding(false)
          onChange()
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        title={`Remove ${removing?.name ?? ''}`}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() => removing && remove.mutate({ kind: removing.kind, id: removing.id }, { onSuccess: onChange })}
        onClose={() => setRemoving(null)}
      >
        <p className="muted">
          {removing?.kind === 'epg'
            ? 'Dispatcharr deletes this guide. Channels that used it show no programmes until they get another.'
            : 'Dispatcharr deletes this source, its login and the channels it made from it. Plex stops showing them after its next guide reload.'}
        </p>
      </ConfirmDialog>
    </ListPanel>
  )
}
