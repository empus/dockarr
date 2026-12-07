import { Link } from '@tanstack/react-router'
import { diskTone, usedPct, useStorage } from '../../api/storage'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Progress } from '../../components/ui/Progress'
import { formatPercent, formatSize } from '../../lib/format'
import styles from './OverviewPage.module.css'

/** How full the media share is, and when it's full at the current rate. */
export function StorageSummary() {
  const { data, error } = useStorage()
  if (error)
    return (
      <p role="alert" className="error">
        Storage: {error.message}
      </p>
    )
  const share = data?.share
  if (!data || !share) return null
  const pct = usedPct(share)
  const tone = diskTone(pct, data.warnPct, data.fullPct)
  return (
    <section className={styles.tunnel} aria-label="Media share">
      <LiveStatus tone={tone} label={`Media share · ${formatPercent(pct)} full`}>
        <span>
          {formatSize(share.free)} free of {formatSize(share.total)}
          {data.daysToFull ? `, full in about ${data.daysToFull} days` : ''}
        </span>
        <Link to="/storage">Storage</Link>
      </LiveStatus>
      <Progress value={pct} tone={tone} />
    </section>
  )
}
