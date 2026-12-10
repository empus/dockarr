import { useState } from 'react'
import { useRecent, useSearchWanted, type Finished } from '../../api/downloads'
import { Button } from '../../components/ui/Button'
import { Badge } from '../../components/ui/Badge'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatBytes } from '../../lib/format'
import { appName } from './labels'
import { MediaTitle } from './MediaTitle'
import { useRole } from '../../api/useRole'
import styles from './DownloadsPage.module.css'

/** The episode or film to search for again after a failed download: one
 *  episode in Sonarr (not a season pack), or the film in Radarr. */
const searchID = (e: Finished) => (e.app === 'sonarr' ? e.episodeId : e.itemId)

/** The latest imports and failed downloads, from Sonarr and Radarr. A failed
 *  one can be searched for again. */
export function RecentTab() {
  const { data, error } = useRecent()
  const search = useSearchWanted()
  const { canOperate } = useRole()
  const [asked, setAsked] = useState<Set<number>>(new Set())
  if (error)
    return (
      <p role="alert" className="error">
        {error.message}
      </p>
    )
  if (!data) return <p className="muted">Loading…</p>
  if (data.length === 0) return <p className="muted">Nothing has been imported yet.</p>
  return (
    <div className={styles.scroll}>
      {search.error && (
        <p role="alert" className="error">
          {search.error.message}
        </p>
      )}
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
                <MediaTitle app={e.app} itemId={e.itemId} episodeId={e.episodeId} title={e.title} detail={e.detail} />
                {e.detail && <span className="muted"> · {e.detail}</span>}
              </td>
              <td>
                <Badge tone={e.kind === 'failed' ? 'err' : 'ok'}>{e.kind === 'failed' ? 'Failed' : 'Imported'}</Badge>
                {e.message && <span className="muted"> {e.message}</span>}
                {canOperate && e.kind === 'failed' && !!searchID(e) && (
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
                )}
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
