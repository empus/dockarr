import { useState } from 'react'
import { useRecent, useSearchWanted, type Finished } from '../../api/downloads'
import { Button } from '../../components/ui/Button'
import { Badge } from '../../components/ui/Badge'
import { Notice } from '../../components/ui/Notice'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatBytes } from '../../lib/format'
import { appName } from './labels'
import { ItemCard, Titled } from './ItemCard'
import { MediaTitle } from './MediaTitle'
import type { View } from './search'
import { useRole } from '../../api/useRole'
import styles from './DownloadsPage.module.css'

/** The episode or film to search for again after a failed download: one
 *  episode in Sonarr (not a season pack), or the film in Radarr. */
const searchID = (e: Finished) => (e.app === 'sonarr' ? e.episodeId : e.itemId)

/** The latest imports and failed downloads, from Sonarr and Radarr. A failed
 *  one can be searched for again. */
export function RecentTab({ view }: { view: View }) {
  const { data, error } = useRecent()
  const search = useSearchWanted()
  const { canOperate } = useRole()
  const [asked, setAsked] = useState<Set<number>>(new Set())
  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data) return <p className="muted">Loading…</p>
  if (data.length === 0) return <p className="muted">Nothing has been imported yet.</p>
  const again = (e: Finished, i: number) =>
    canOperate &&
    e.kind === 'failed' &&
    !!searchID(e) && (
      <Button
        size="sm"
        variant="ghost"
        tip={`Ask ${appName[e.app]} to search the indexers for it again`}
        disabled={asked.has(i)}
        onClick={() =>
          search.mutate(
            { app: e.app, kind: 'missing', ids: [searchID(e)!] },
            { onSuccess: () => setAsked((s) => new Set(s).add(i)) },
          )
        }
      >
        {asked.has(i) ? 'Searching' : 'Search again'}
      </Button>
    )
  const failed = search.error && (
    <Notice tone="err">
      <p>{search.error.message}</p>
    </Notice>
  )
  if (view.cards)
    return (
      <>
        {failed}
        <ul className={styles.cards}>
          {data.map((e, i) => (
            <ItemCard key={i} app={e.app} id={e.itemId} posters={view.posters}>
              <span className={styles.cardTitle} title={e.release}>
                <MediaTitle
                  app={e.app}
                  itemId={e.itemId}
                  episodeId={e.episodeId}
                  title={e.title}
                  detail={e.detail}
                  strong
                  className={styles.ellipsis}
                />
                {e.detail && <span className={`muted ${styles.ellipsis}`}>{e.detail}</span>}
              </span>
              <p className={`${styles.meta} muted`}>
                {[
                  formatAgo(Date.parse(e.date) / 1000),
                  e.quality,
                  e.size ? formatBytes(e.size) : '',
                  [e.client, appName[e.app]].filter(Boolean).join(' · '),
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </p>
              <div className={styles.cardActions}>
                <Badge tone={e.kind === 'failed' ? 'err' : 'ok'}>{e.kind === 'failed' ? 'Failed' : 'Imported'}</Badge>
                {e.message && <span className="muted">{e.message}</span>}
                {again(e, i)}
              </div>
            </ItemCard>
          ))}
        </ul>
      </>
    )
  return (
    <div className={styles.scroll}>
      {failed}
      <table className={table.table}>
        <thead>
          <tr>
            <th>When</th>
            <th>Title</th>
            <th>Result</th>
            <th>Quality</th>
            <th className={table.num}>Size</th>
            <th>From</th>
          </tr>
        </thead>
        <tbody>
          {data.map((e, i) => (
            <tr key={i}>
              <td title={new Date(e.date).toLocaleString()}>{formatAgo(Date.parse(e.date) / 1000)}</td>
              <td className={styles.nameCell} title={e.release}>
                <Titled app={e.app} id={e.itemId} posters={view.posters}>
                  <MediaTitle app={e.app} itemId={e.itemId} episodeId={e.episodeId} title={e.title} detail={e.detail} />
                  {e.detail && <span className="muted"> · {e.detail}</span>}
                </Titled>
              </td>
              <td>
                <Badge tone={e.kind === 'failed' ? 'err' : 'ok'}>{e.kind === 'failed' ? 'Failed' : 'Imported'}</Badge>
                {e.message && <span className="muted"> {e.message}</span>}
                {again(e, i)}
              </td>
              <td>{e.quality}</td>
              <td className={table.num}>{e.size ? formatBytes(e.size) : '—'}</td>
              <td>
                {e.client || '—'} · {appName[e.app]}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
