import type { Download } from '../../api/downloads'
import table from '../../components/ui/Table.module.css'
import { formatBytes, formatDuration, formatRate } from '../../lib/format'
import { MediaTitle } from './MediaTitle'
import styles from './DownloadsPage.module.css'

/** Finished torrents still in qBittorrent: what they've given back. */
export function SeedingTab({ items }: { items: Download[] }) {
  if (items.length === 0) return <p className="muted">Nothing is seeding.</p>
  return (
    <div className={styles.scroll}>
      <table className={table.table}>
        <thead>
          <tr>
            <th>Name</th>
            <th className={table.num}>Size</th>
            <th className={table.num}>Ratio</th>
            <th className={table.num}>Uploaded</th>
            <th className={table.num}>Upload</th>
            <th className={table.num}>Seeding for</th>
            <th>Tracker</th>
          </tr>
        </thead>
        <tbody>
          {items.map((d) => (
            <tr key={d.id}>
              <td className={styles.nameCell} title={d.name}>
                {d.media ? (
                  <>
                    <MediaTitle
                      app={d.media.app}
                      itemId={d.media.itemId}
                      episodeId={d.media.episodeId}
                      title={d.media.title}
                      detail={d.media.detail}
                    />
                    {d.media.detail && <span className="muted"> · {d.media.detail}</span>}
                  </>
                ) : (
                  d.name
                )}
                {d.state === 'done' && <span className="muted"> · stopped</span>}
              </td>
              <td className={table.num}>{formatBytes(d.size)}</td>
              <td className={table.num}>{d.ratio.toFixed(2)}</td>
              <td className={table.num}>{formatBytes(d.uploaded)}</td>
              <td className={table.num}>{d.up > 0 ? formatRate(d.up) : '—'}</td>
              <td className={table.num}>{formatDuration(d.seedTime)}</td>
              <td>{d.tracker || '—'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
