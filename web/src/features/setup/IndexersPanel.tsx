import { useState } from 'react'
import { useIndexers, useRemoveIndexer, useTestIndexer, type Indexer } from '../../api/indexers'
import { useStack } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { ListPanel, listStyles as styles } from '../../components/ui/ListPanel'
import { useHotkeys } from '../../lib/hotkeys'
import { routed } from '../stack/settings'
import { IndexerDialog, type Kind } from './IndexerDialog'
import { useRole } from '../../api/useRole'

/**
 * Prowlarr's indexers, with adding (torrent or Usenet), editing, testing and
 * removing. usenet says SABnzbd is on, so Usenet indexers are offered first
 * when there's no torrent client. Calls onChange after a change.
 */
export function IndexersPanel({
  torrent,
  usenet,
  onChange,
  hotkeys = true,
}: {
  torrent: boolean
  usenet: boolean
  onChange: () => void
  /** Register its shortcut (a); off where it's embedded in another page. */
  hotkeys?: boolean
}) {
  const { data: indexers = [], error, isLoading } = useIndexers()
  const test = useTestIndexer()
  const remove = useRemoveIndexer()
  const { canOperate, canAdmin } = useRole()
  const [dialog, setDialog] = useState<{ editing: number | null } | null>(null)
  const [removing, setRemoving] = useState<Indexer | null>(null)
  const [results, setResults] = useState<Record<number, string>>({})
  const first: Kind = !torrent && usenet ? 'usenet' : 'private'
  const vpn = routed(useStack().data?.services.find((s) => s.id === 'qbittorrent'))

  useHotkeys(
    hotkeys && canAdmin
      ? [{ keys: 'a', label: 'Add indexer', group: 'Settings', run: () => setDialog({ editing: null }) }]
      : [],
  )

  const runTest = (id: number) => {
    setResults((r) => ({ ...r, [id]: 'Testing…' }))
    test.mutate(id, {
      onSuccess: () => setResults((r) => ({ ...r, [id]: 'Works' })),
      onError: (e) => setResults((r) => ({ ...r, [id]: e.message })),
    })
  }
  const done = () => {
    setDialog(null)
    onChange()
  }

  return (
    <ListPanel
      title="Indexers in Prowlarr"
      action={
        canAdmin && (
          <Button variant="primary" shortcut={hotkeys ? 'a' : undefined} onClick={() => setDialog({ editing: null })}>
            Add indexer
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
      ) : indexers.length === 0 ? (
        <p className="muted">
          None yet. Add the{' '}
          {usenet && torrent ? 'private trackers and Usenet indexers' : usenet ? 'Usenet indexers' : 'private trackers'}{' '}
          you have accounts with{torrent && ', or public trackers'}.
        </p>
      ) : (
        <ul className={styles.list}>
          {indexers.map((ix) => (
            <li key={ix.id} className={styles.item}>
              <span className={styles.name}>{ix.name}</span>
              <Badge>{ix.protocol === 'usenet' ? 'Usenet' : 'Torrent'}</Badge>
              <Badge>priority {ix.priority}</Badge>
              {!ix.enabled && <Badge tone="warn">off</Badge>}
              {ix.flaresolverr && <Badge tone="info">via FlareSolverr</Badge>}
              {ix.problem && <span className={styles.error}>{ix.problem}</span>}
              {results[ix.id] && (
                <span className={resultClass(results[ix.id])} role="status">
                  {results[ix.id]}
                </span>
              )}
              <span className={styles.actions}>
                {canOperate && (
                  <Button
                    size="sm"
                    onClick={() => runTest(ix.id)}
                    disabled={test.isPending && test.variables === ix.id}
                  >
                    Test
                  </Button>
                )}
                {canAdmin && (
                  <>
                    <Button size="sm" onClick={() => setDialog({ editing: ix.id })}>
                      Edit
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setRemoving(ix)}>
                      Remove
                    </Button>
                  </>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
      {remove.error && (
        <p role="alert" className={styles.error}>
          {remove.error.message}
        </p>
      )}
      <IndexerDialog
        open={dialog !== null}
        editing={dialog?.editing ?? null}
        kind={first}
        vpn={vpn}
        onClose={() => setDialog(null)}
        onDone={done}
      />
      <ConfirmDialog
        open={removing !== null}
        title={`Remove ${removing?.name ?? ''}`}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() => removing && remove.mutate(removing.id, { onSuccess: onChange })}
        onClose={() => setRemoving(null)}
      >
        <p className="muted">
          Prowlarr deletes this indexer and its login, then removes it from Sonarr and Radarr. You can add it again
          later.
        </p>
      </ConfirmDialog>
    </ListPanel>
  )
}

function resultClass(r: string) {
  if (r === 'Works') return styles.ok
  return r === 'Testing…' ? styles.result : styles.error
}
