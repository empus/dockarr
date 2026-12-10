import { Link } from '@tanstack/react-router'
import { appOf, type Container } from '../../api/client'
import type { AppRoute } from '../../api/stack'
import type { LiveStats } from '../../api/useStats'
import { Led } from '../../components/ui/Led'
import { OpenApp } from '../../components/ui/OpenApp'
import { Meter } from '../../components/ui/Meter'
import { sustainedLevel, useBusyLevels, type Busy } from '../../lib/busy'
import { formatBytes, formatPercent } from '../../lib/format'
import { containerStatus } from '../apps/status'
import { ProblemBadge } from '../events/ProblemBadge'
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
  const { warn, crit } = useBusyLevels()
  const cpu = stats ? sustainedLevel(stats.cpuHistory, statsEveryMs, warn, crit) : undefined
  const memPct = (b: number) => (stats?.memLimit ? (b * 100) / stats.memLimit : 0)
  const mem = stats ? sustainedLevel(stats.memHistory.map(memPct), statsEveryMs, warn, crit) : undefined
  const busy = worse(cpu, mem)
  const pill =
    busy &&
    (worse(cpu, mem) === cpu ? `CPU ${formatPercent(stats!.cpu)}` : `Memory ${formatPercent(memPct(stats!.memUsed))}`)
  const cls = [styles.tile, status.tone === 'off' && styles.off, busy && styles[busy]].filter(Boolean).join(' ')
  return (
    <div className={cls}>
      <Link to="/apps/$name" params={{ name: c.name }} className={styles.link} data-nav-item>
        <span className={styles.head}>
          <span className={styles.name}>{c.name}</span>
          {pill && (
            <span
              className={`${styles.pill} ${styles[busy!]}`}
              title={`Above ${busy === 'err' ? crit : warn}% for 30 seconds or more`}
            >
              {pill}
            </span>
          )}
          <ProblemBadge id={appOf(c)} />
          <Led tone={status.tone} label={status.label} />
        </span>
        {stats ? (
          <span className={styles.meters}>
            <Meter
              label="CPU"
              value={formatPercent(stats.cpu)}
              history={stats.cpuHistory}
              color={busyColor(cpu, '--accent')}
            />
            <Meter
              label="Mem"
              value={formatBytes(stats.memUsed)}
              history={stats.memHistory}
              color={busyColor(mem, '--mem')}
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

/** The stats stream's interval. */
const statsEveryMs = 3000

function worse(a: Busy, b: Busy): Busy {
  return a === 'err' || b === 'err' ? 'err' : (a ?? b)
}

/** A meter's colour: its own, or amber or red while busy. */
function busyColor(b: Busy, own: string) {
  return `var(${b === 'err' ? '--err' : b === 'warn' ? '--warn' : own})`
}
