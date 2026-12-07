import { Link } from '@tanstack/react-router'
import type { Container } from '../../api/client'
import type { AppRoute } from '../../api/stack'
import type { LiveStats } from '../../api/useStats'
import { Led } from '../../components/ui/Led'
import { OpenApp } from '../../components/ui/OpenApp'
import { Meter } from '../../components/ui/Meter'
import { formatBytes, formatPercent } from '../../lib/format'
import { containerStatus } from '../apps/status'
import styles from './ServiceTile.module.css'

/** Dashboard tile for one container. The tile links to its detail page; the
 *  corner icons open the app's own web UI, at each address it has. With
 *  details, it also shows the container's status, image and ports. */
export function ServiceTile({
  container: c,
  stats,
  port,
  routes,
  details,
}: {
  container: Container
  stats?: LiveStats
  port?: string
  routes?: AppRoute[]
  details?: boolean
}) {
  const status = containerStatus(c)
  return (
    <div className={status.tone === 'off' ? `${styles.tile} ${styles.off}` : styles.tile}>
      <Link to="/apps/$name" params={{ name: c.name }} className={styles.link} data-nav-item>
        <span className={styles.head}>
          <span className={styles.name}>{c.name}</span>
          <Led tone={status.tone} label={status.label} />
        </span>
        {stats ? (
          <span className={styles.meters}>
            <Meter label="CPU" value={formatPercent(stats.cpu)} history={stats.cpuHistory} color="var(--accent)" />
            <Meter
              label="Mem"
              value={formatBytes(stats.memUsed)}
              history={stats.memHistory}
              color="var(--mem)"
              min={64 << 20}
            />
          </span>
        ) : (
          <span className={styles.meta}>{status.label}</span>
        )}
        {details && (
          <span className={styles.details}>
            <span>{c.status}</span>
            <span>{c.image}</span>
            {c.ports.length > 0 && <span>{c.ports.join(' ')}</span>}
          </span>
        )}
        <span className={styles.hint} aria-hidden="true">
          ↵ details
        </span>
      </Link>
      {c.state === 'running' && <OpenApp name={c.name} port={port} routes={routes} className={styles.app} />}
    </div>
  )
}
