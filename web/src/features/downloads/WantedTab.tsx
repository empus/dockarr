import { useState } from 'react'
import { useSearchWanted, useWanted, wantedPageSize, type Arr, type WantedKind } from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { Pager } from '../../components/ui/Pager'
import { Segmented } from '../../components/ui/Segmented'
import table from '../../components/ui/Table.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatAgo, formatCount, formatDate } from '../../lib/format'
import { appName } from './labels'
import { ItemCard, Titled } from './ItemCard'
import { MediaTitle } from './MediaTitle'
import type { View } from './search'
import { useRole } from '../../api/useRole'
import styles from './DownloadsPage.module.css'

const kinds: { value: WantedKind; label: string }[] = [
  { value: 'missing', label: 'Missing' },
  { value: 'cutoff', label: 'Below target' },
]

/** What Sonarr or Radarr still wants: missing episodes and films, or ones
 *  below their quality target, with a search for each or for all. */
export function WantedTab({
  arrs,
  app,
  kind,
  onChange,
  view,
}: {
  view: View
  arrs: Arr[]
  app: Arr
  kind: WantedKind
  onChange: (v: { app?: Arr; kind?: WantedKind }) => void
}) {
  const [page, setPage] = useState(0)
  const { data, error, isFetching } = useWanted(app, kind, page + 1)
  const search = useSearchWanted()
  const { canOperate } = useRole()
  const [asked, setAsked] = useState<Set<string>>(new Set())
  const [confirm, setConfirm] = useState(false)
  const pages = Math.max(1, Math.ceil((data?.total ?? 0) / wantedPageSize))
  const what = kind === 'missing' ? 'missing' : 'below its quality target'
  const set = (v: { app?: Arr; kind?: WantedKind }) => {
    setPage(0)
    search.reset()
    onChange(v)
  }
  const find = (ids?: number[]) => {
    search.mutate(
      { app, kind, ids },
      { onSuccess: () => setAsked((old) => new Set([...old, ...(ids ?? ['all']).map((i) => `${app}:${i}`)])) },
    )
  }

  const canSearchAll = !!data?.total && !asked.has(`${app}:all`)
  useHotkeys(
    canOperate
      ? [
          {
            keys: 'S',
            label: 'Search for everything listed',
            group: 'Downloads',
            run: () => canSearchAll && setConfirm(true),
          },
        ]
      : [],
  )

  return (
    <>
      <div className={styles.controls}>
        {arrs.length > 1 && (
          <Segmented
            label="App"
            value={app}
            options={arrs.map((a) => ({ value: a, label: appName[a] }))}
            onChange={(a) => set({ app: a })}
          />
        )}
        <Segmented label="Which" value={kind} options={kinds} onChange={(k) => set({ kind: k })} />
        <span className="muted">
          {data ? `${formatCount(data.total)} ${kind === 'missing' ? 'missing' : 'below target'}` : '…'}
        </span>
        {canOperate && (
          <Button
            size="sm"
            shortcut="S"
            className={styles.push}
            disabled={!canSearchAll}
            onClick={() => setConfirm(true)}
          >
            {asked.has(`${app}:all`) ? 'Searching all…' : 'Search all'}
          </Button>
        )}
      </div>

      {search.error && (
        <Notice tone="err">
          <p>{search.error.message}</p>
        </Notice>
      )}
      {error ? (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : data.items.length === 0 ? (
        <p className="muted">Nothing is {what}.</p>
      ) : view.cards ? (
        <ul className={styles.cards} aria-busy={isFetching}>
          {data.items.map((w) => {
            const done = asked.has(`${app}:${w.id}`)
            return (
              <ItemCard key={w.id} app={w.app} id={w.itemId} posters={view.posters}>
                <span className={styles.cardTitle}>
                  <MediaTitle
                    app={w.app}
                    itemId={w.itemId}
                    episodeId={w.app === 'sonarr' ? w.id : undefined}
                    title={w.title}
                    detail={w.detail}
                    strong
                    className={styles.ellipsis}
                  />
                  {w.detail && <span className={`muted ${styles.ellipsis}`}>{w.detail}</span>}
                </span>
                <p className={`${styles.meta} muted`}>
                  {app === 'sonarr' ? 'Aired' : 'Released'} {w.date ? formatDate(w.date) : '—'}
                  {kind === 'cutoff' && app === 'sonarr' && w.quality && ` · has ${w.quality}`} · searched{' '}
                  {w.searched ? formatAgo(Date.parse(w.searched) / 1000) : 'never'}
                </p>
                <div className={styles.cardActions}>
                  {!w.available && <Badge tone="info">Not released yet</Badge>}
                  {canOperate && (
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={done || search.isPending}
                      aria-label={`Search for ${w.title} ${w.detail}`.trim()}
                      onClick={() => find([w.id])}
                    >
                      {done ? 'Searching…' : 'Search'}
                    </Button>
                  )}
                </div>
              </ItemCard>
            )
          })}
        </ul>
      ) : (
        <div className={styles.scroll} aria-busy={isFetching}>
          <table className={table.table}>
            <thead>
              <tr>
                <th>Title</th>
                <th>{app === 'sonarr' ? 'Aired' : 'Released'}</th>
                {kind === 'cutoff' && app === 'sonarr' && <th>Has</th>}
                <th>Last searched</th>
                {canOperate && (
                  <th>
                    <span className="sr-only">Search</span>
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {data.items.map((w) => {
                const done = asked.has(`${app}:${w.id}`)
                return (
                  <tr key={w.id}>
                    <td className={styles.nameCell}>
                      <Titled app={w.app} id={w.itemId} posters={view.posters}>
                        <MediaTitle
                          app={w.app}
                          itemId={w.itemId}
                          episodeId={w.app === 'sonarr' ? w.id : undefined}
                          title={w.title}
                          detail={w.detail}
                        />
                        {w.detail && <span className="muted"> · {w.detail}</span>}
                      </Titled>
                    </td>
                    <td>
                      {w.date ? formatDate(w.date) : '—'}
                      {!w.available && (
                        <>
                          {' '}
                          <Badge tone="info">Not released yet</Badge>
                        </>
                      )}
                    </td>
                    {kind === 'cutoff' && app === 'sonarr' && <td>{w.quality || '—'}</td>}
                    <td>{w.searched ? formatAgo(Date.parse(w.searched) / 1000) : 'Never'}</td>
                    {canOperate && (
                      <td className={table.num}>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={done || search.isPending}
                          aria-label={`Search for ${w.title} ${w.detail}`.trim()}
                          onClick={() => find([w.id])}
                        >
                          {done ? 'Searching…' : 'Search'}
                        </Button>
                      </td>
                    )}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {data && data.total > wantedPageSize && <Pager page={page} pages={pages} onPage={setPage} group="Downloads" />}

      <ConfirmDialog
        open={confirm}
        title={`Search for everything ${what}?`}
        confirmLabel="Search all"
        onConfirm={() => find()}
        onClose={() => setConfirm(false)}
      >
        <p>
          {appName[app]} searches your indexers for all {data ? formatCount(data.total) : ''} of them. That's many
          searches at once: private trackers limit how often you can search, so you may want to search for a few at a
          time instead.
        </p>
      </ConfirmDialog>
    </>
  )
}
