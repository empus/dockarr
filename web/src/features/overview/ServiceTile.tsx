import { Link } from '@tanstack/react-router'
import type { Container } from '../../api/client'
import type { LiveStats } from '../../api/useStats'
import { Led } from '../../components/ui/Led'
import { OpenApp } from '../../components/ui/OpenApp'
import { Sparkline } from '../../components/ui/Sparkline'
import { formatBytes, formatPercent } from '../../lib/format'
import { containerStatus } from '../apps/status'
import styles from './ServiceTile.module.css'

/** Dashboard tile for one container. The tile links to its detail page; the
 *  corner icon opens the app's own web UI, when it has one. */
export function ServiceTile({ container: c, stats, port }: { container: Container; stats?: LiveStats; port?: string }) {
  const status = containerStatus(c)
  return (
    <div className={status.tone === 'off' ? `${styles.tile} ${styles.off}` : styles.tile}>
      <Link to="/apps/$name" params={{ name: c.name }} className={styles.link} data-nav-item>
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
        <span className={styles.hint} aria-hidden="true">
          ↵ details
        </span>
      </Link>
      {port && c.state === 'running' && <OpenApp name={c.name} port={port} className={styles.app} />}
    </div>
  )
}
