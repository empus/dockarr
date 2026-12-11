import { Link } from '@tanstack/react-router'
import { diskTone, nasSummary, nasTone, type NasPool, type NasStatus } from '../../api/storage'
import { Badge } from '../../components/ui/Badge'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { Progress } from '../../components/ui/Progress'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatPercent, formatRate, formatSize } from '../../lib/format'
import styles from './StoragePage.module.css'

const poolTone = { healthy: 'ok', busy: 'info', degraded: 'warn', failed: 'err' } as const

function PoolRow({ pool, warn, full }: { pool: NasPool; warn: number; full: number }) {
  const pct = pool.total > 0 ? (pool.used * 100) / pool.total : 0
  return (
    <div className={styles.pool}>
      <div className={styles.poolHead}>
        <strong>{pool.name}</strong>
        {pool.level && <span className="muted">{pool.level}</span>}
        <Badge tone={poolTone[pool.state]}>{pool.status}</Badge>
        {pool.progress != null && <span className="mono">{pool.progress}%</span>}
      </div>
      {pool.progress != null && <Progress value={pool.progress} tone="accent" label={`${pool.name} ${pool.status}`} />}
      <div className={styles.bar}>
        <Progress value={pct} tone={diskTone(pct, warn, full)} label={`${pool.name} used`} />
        <p>
          {formatPercent(pct)} used · {formatSize(pool.total - pool.used)} free of {formatSize(pool.total)}
        </p>
      </div>
      {pool.lastScrub && <p className="error">The {pool.lastScrub}.</p>}
      {pool.scrubScheduled === false && (
        <p className="muted">
          Data scrubbing isn't scheduled, so the NAS doesn't check this pool for silent errors. Schedule it in the NAS's
          own app; dockarr doesn't change it.
        </p>
      )}
    </div>
  )
}

/** The NAS read through its API: the system and its pools, then its disks. */
export function NasPanels({
  nas,
  warn,
  full,
  tempMax,
  index,
}: {
  nas: NasStatus
  warn: number
  full: number
  tempMax: number
  /** The first panel's number. */
  index: number
}) {
  const r = nas.reading
  const sys = r?.system
  const facts = sys
    ? [
        sys.version,
        sys.cpuPct != null &&
          `CPU ${formatPercent(sys.cpuPct)}${sys.cpuTemp != null ? ` at ${Math.round(sys.cpuTemp)} °C` : ''}`,
        sys.memTotal != null &&
          sys.memUsed != null &&
          `memory ${formatSize(sys.memUsed)} of ${formatSize(sys.memTotal)}`,
        sys.netRx != null && sys.netTx != null && `network ↓ ${formatRate(sys.netRx)} ↑ ${formatRate(sys.netTx)}`,
        sys.started && `up since ${new Date(sys.started).toLocaleString()}`,
      ].filter(Boolean)
    : []

  return (
    <>
      <Panel index={index} title={sys ? `${sys.model} · ${sys.name}` : nas.name}>
        <LiveStatus tone={nasTone(nas)} label={`NAS · ${nasSummary(nas)}`}>
          {nas.readAt && <span>read {formatAgo(Date.parse(nas.readAt) / 1000)}</span>}
        </LiveStatus>
        {nas.error && (
          <Notice
            tone="err"
            action={
              <Link to="/settings" search={{ step: 'nas' }}>
                Check it in Settings → Media share
              </Link>
            }
          >
            <p>{nas.error}</p>
          </Notice>
        )}
        {facts.length > 0 && <p className={styles.facts}>{facts.join(' · ')}</p>}
        {r?.pools.map((p) => (
          <PoolRow key={p.name} pool={p} warn={warn} full={full} />
        ))}
        {r?.alertsSupported && r.alerts.length > 0 && (
          <ul className={styles.alerts} aria-label="The NAS's alerts">
            {r.alerts.map((a) => (
              <li key={a.time + a.message}>
                <Badge tone={a.level === 'critical' ? 'err' : a.level === 'warning' ? 'warn' : 'info'}>{a.level}</Badge>{' '}
                {a.message} <span className="muted">{formatAgo(Date.parse(a.time) / 1000)}</span>
              </li>
            ))}
          </ul>
        )}
      </Panel>

      {r && r.disks.length > 0 && (
        <Panel index={index + 1} title={`Disks · ${r.disks.length}`}>
          <div className={styles.scroll}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th>Slot</th>
                  <th>Model</th>
                  <th>Pool</th>
                  <th className={table.num}>Size</th>
                  <th>State</th>
                  <th className={table.num}>Temp</th>
                  <th className={table.num}>Hours</th>
                  <th className={table.num}>Bad sectors</th>
                  <th className={table.num}>Health</th>
                </tr>
              </thead>
              <tbody>
                {r.disks.map((d) => {
                  const hot = d.temp != null && tempMax > 0 && d.temp > tempMax
                  const sectors = (d.badSectors ?? 0) + (d.uncorrectable ?? 0)
                  return (
                    <tr key={d.slot}>
                      <td>{d.slot}</td>
                      <td>{d.model}</td>
                      <td>{d.pool || '—'}</td>
                      <td className={table.num}>{formatSize(d.size)}</td>
                      <td>
                        <Badge tone={d.ok ? 'ok' : 'err'}>{d.status}</Badge>
                        {d.risks.length > 0 && <span className="error"> {d.risks.join(', ')}</span>}
                      </td>
                      <td className={`${table.num} ${hot ? 'error' : ''}`}>{d.temp != null ? `${d.temp} °C` : '—'}</td>
                      <td className={table.num}>{d.powerOnHours?.toLocaleString() ?? '—'}</td>
                      <td className={`${table.num} ${sectors > 0 ? 'error' : ''}`}>
                        {d.badSectors == null && d.uncorrectable == null ? '—' : sectors}
                      </td>
                      <td className={table.num}>{d.health != null ? `${d.health}/5` : '—'}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </Panel>
      )}
    </>
  )
}
