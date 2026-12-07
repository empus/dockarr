import { useRecent } from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatBytes } from '../../lib/format'
import { appName } from './labels'
import { MediaTitle } from './MediaTitle'
import styles from './DownloadsPage.module.css'

/** The latest imports and failed downloads, from Sonarr and Radarr. */
export function RecentTab() {
  const { data, error } = useRecent()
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
