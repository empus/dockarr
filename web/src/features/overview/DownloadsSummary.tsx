import { Link } from '@tanstack/react-router'
import { isActive, useDownloadApps, useDownloads } from '../../api/downloads'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { formatRate } from '../../lib/format'
import { needsLook } from '../downloads/labels'
import styles from './OverviewPage.module.css'

/** One line about the download clients: how many downloads are going, how
 *  fast, and whether any need a look. */
export function DownloadsSummary() {
  const apps = useDownloadApps()
  const snap = useDownloads(apps.qbit || apps.sab)
  if (!snap) return null
  const active = snap.items.filter(isActive)
  const going = active.filter((d) => d.state === 'downloading').length
  const trouble = active.filter(needsLook).length
  const broken = snap.clients.filter((c) => c.error)
  const down = snap.clients.reduce((n, c) => n + c.down, 0)
  const label =
    broken.length > 0
      ? `Downloads · can't read ${broken.map((c) => c.name).join(' or ')}`
      : going > 0
        ? `Downloading ${going} · ${formatRate(down)}`
        : active.length > 0
          ? `Downloads · ${active.length} waiting`
          : 'Downloads · idle'
  return (
    <section className={styles.tunnel} aria-label="Downloads">
      <LiveStatus card tone={broken.length ? 'err' : trouble ? 'warn' : going ? 'ok' : 'off'} label={label}>
        {trouble > 0 && (
          <Link to="/downloads" search={{ show: 'attention' }}>
            {trouble} need a look
          </Link>
        )}
        {active.length === 0 && broken.length === 0 && <span>Nothing downloading or waiting</span>}
        <Link to="/downloads">Open Downloads</Link>
      </LiveStatus>
    </section>
  )
}
