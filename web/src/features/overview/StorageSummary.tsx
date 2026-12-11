import { Link } from '@tanstack/react-router'
import { diskTone, hottest, nasSummary, nasTone, usedPct, useStorage } from '../../api/storage'
import { Led } from '../../components/ui/Led'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Notice } from '../../components/ui/Notice'
import { Progress } from '../../components/ui/Progress'
import { formatClock, formatPercent, formatSize } from '../../lib/format'
import styles from './OverviewPage.module.css'

/** How full the media share is and when it's full at the current rate, and the NAS's health when it's monitored. */
export function StorageSummary() {
  const { data, error } = useStorage()
  if (error)
    return (
      <Notice tone="err">
        <p>Storage: {error.message}</p>
      </Notice>
    )
  if (!data) return null
  const { share, nas } = data
  const pct = share ? usedPct(share) : 0
  const tone = diskTone(pct, data.warnPct, data.fullPct)
  const hot = nas?.reading ? hottest(nas.reading.disks) : undefined
  if (!share && !nas) return null
  const stuck = data.stuck && (
    <span className={styles.line}>
      <Led tone="err" label="Not accepting writes" /> Not accepting writes since {formatClock(data.stuck)}: check the
      NAS or disk. Apps writing to it wait until it answers.
    </span>
  )
  const nasLine = nas && (
    <span className={styles.line}>
      <Led tone={nasTone(nas)} label={nasSummary(nas)} /> NAS {nasSummary(nas)}
      {nas.reading && ` · ${nas.reading.disks.length} disks${hot != null ? `, the hottest at ${hot} °C` : ''}`}
    </span>
  )
  return (
    <section className={styles.tunnel} aria-label="Storage">
      {share ? (
        <LiveStatus
          card
          tone={data.stuck ? 'err' : worst(tone, nas ? nasTone(nas) : 'ok')}
          label={data.stuck ? 'Storage · not accepting writes' : `Storage · ${formatPercent(pct)} full`}
        >
          {stuck}
          <span className={styles.line}>
            <Progress value={pct} tone={tone} label="Media share used" />
          </span>
          <span>
            {formatSize(share.free)} free of {formatSize(share.total)}
            {data.daysToFull ? `, full in about ${data.daysToFull} days` : ''}
          </span>
          {nasLine}
          <Link to="/storage">Open Storage</Link>
        </LiveStatus>
      ) : (
        nas && (
          <LiveStatus card tone={nasTone(nas)} label={`NAS · ${nasSummary(nas)}`}>
            {nasLine}
            <Link to="/storage">Open Storage</Link>
          </LiveStatus>
        )
      )}
    </section>
  )
}

const rank = { off: 0, ok: 1, info: 1, accent: 1, warn: 2, err: 3 } as Record<string, number>

/** The worse of two tones. */
function worst<T extends string>(a: T, b: T): T {
  return (rank[b] ?? 0) > (rank[a] ?? 0) ? b : a
}
