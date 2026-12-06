import { Link } from '@tanstack/react-router'
import type { Container } from '../../api/client'
import type { LiveStats } from '../../api/useStats'
import { Led } from '../../components/ui/Led'
import { Sparkline } from '../../components/ui/Sparkline'
import { formatBytes, formatPercent } from '../../lib/format'
import { containerStatus } from '../apps/status'
import styles from './ServiceTile.module.css'

/** Dashboard tile for one container; the whole tile links to its detail page. */
export function ServiceTile({ container: c, stats }: { container: Container; stats?: LiveStats }) {
  const status = containerStatus(c)
  return (
    <Link
      to="/apps/$name"
      params={{ name: c.name }}
      className={status.tone === 'off' ? `${styles.tile} ${styles.off}` : styles.tile}
      data-nav-item
    >
      <span className={styles.head}>
        <span className={styles.name}>{c.name}</span>
        <Led tone={status.tone} label={status.label} />
      </span>
      {stats ? (
        <>
          <Sparkline values={stats.cpuHistory} />
          <span className={styles.meta}>
            {formatPercent(stats.cpu)} · {formatBytes(stats.memUsed)}
          </span>
        </>
      ) : (
        <span className={styles.meta}>{status.label}</span>
      )}
      <span className={styles.open} aria-hidden="true">
        ↵ open
      </span>
    </Link>
  )
}
