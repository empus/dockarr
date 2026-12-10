import type { Download } from '../../api/downloads'
import { ShowMore } from '../../components/ui/ShowMore'
import table from '../../components/ui/Table.module.css'
import { formatBytes, formatDuration, formatRate } from '../../lib/format'
import { useProgressive } from '../../lib/useProgressive'
import { ItemCard, Titled } from './ItemCard'
import { MediaTitle } from './MediaTitle'
import type { View } from './search'
import styles from './DownloadsPage.module.css'

function Name({ d }: { d: Download }) {
  return (
    <>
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
    </>
  )
}

/** Finished torrents still in qBittorrent: what they've given back. */
export function SeedingTab({ items, view, reset }: { items: Download[]; view: View; reset: string }) {
  const { shown, showMore } = useProgressive(items, reset)
  if (items.length === 0) return <p className="muted">Nothing is seeding.</p>
  const more = <ShowMore shown={shown.length} total={items.length} onMore={showMore} />
  if (view.cards)
    return (
      <>
        <ul className={styles.cards}>
          {shown.map((d) => (
            <ItemCard key={d.id} app={d.media?.app} id={d.media?.itemId} posters={view.posters}>
              <span className={styles.ellipsis} title={d.name}>
                <Name d={d} />
              </span>
              <p className={styles.meta}>
                {formatBytes(d.size)} · ratio {d.ratio.toFixed(2)} · {formatBytes(d.uploaded)} up
                {d.up > 0 && ` · ${formatRate(d.up)}`}
              </p>
              <p className={`${styles.meta} muted`}>
                Seeding for {formatDuration(d.seedTime)}
                {d.tracker && ` · ${d.tracker}`}
              </p>
            </ItemCard>
          ))}
        </ul>
        {more}
      </>
    )
  return (
    <>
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
            {shown.map((d) => (
              <tr key={d.id}>
                <td className={styles.nameCell} title={d.name}>
                  <Titled app={d.media?.app} id={d.media?.itemId} posters={view.posters}>
                    <Name d={d} />
                  </Titled>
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
      {more}
    </>
  )
}
