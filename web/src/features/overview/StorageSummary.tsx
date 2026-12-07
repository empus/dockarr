import { Link } from '@tanstack/react-router'
import { diskTone, hottest, nasSummary, nasTone, usedPct, useStorage } from '../../api/storage'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Progress } from '../../components/ui/Progress'
import { formatPercent, formatSize } from '../../lib/format'
import styles from './OverviewPage.module.css'

/** How full the media share is and when it's full at the current rate, and the NAS's health when it's monitored. */
export function StorageSummary() {
  const { data, error } = useStorage()
  if (error)
    return (
      <p role="alert" className="error">
        Storage: {error.message}
      </p>
    )
  if (!data) return null
  const { share, nas } = data
  const pct = share ? usedPct(share) : 0
  const tone = diskTone(pct, data.warnPct, data.fullPct)
  const hot = nas?.reading ? hottest(nas.reading.disks) : undefined
  if (!share && !nas) return null
  return (
    <section className={styles.tunnel} aria-label="Storage">
      {share && (
        <>
          <LiveStatus tone={tone} label={`Media share · ${formatPercent(pct)} full`}>
            <span>
              {formatSize(share.free)} free of {formatSize(share.total)}
              {data.daysToFull ? `, full in about ${data.daysToFull} days` : ''}
            </span>
            <Link to="/storage">Storage</Link>
          </LiveStatus>
          <Progress value={pct} tone={tone} />
        </>
      )}
      {nas && (
        <LiveStatus tone={nasTone(nas)} label={`NAS · ${nasSummary(nas)}`}>
          {nas.reading && (
            <span>
              {nas.reading.disks.length} disks{hot != null ? `, the hottest at ${hot} °C` : ''}
            </span>
          )}
          {!share && <Link to="/storage">Storage</Link>}
        </LiveStatus>
      )}
    </section>
  )
}
