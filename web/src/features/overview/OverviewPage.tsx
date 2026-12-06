import { Link } from '@tanstack/react-router'
import { useContainers } from '../../api/queries'
import { useSetup } from '../../api/setup'
import { useAppPorts } from '../../api/stack'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { Stat } from '../../components/ui/Card'
import { Led } from '../../components/ui/Led'
import { Panel } from '../../components/ui/Panel'
import { formatBytes, formatPercent, formatRate } from '../../lib/format'
import { useListNav } from '../../lib/useListNav'
import { needsAttention } from '../apps/status'
import { ServiceTile } from './ServiceTile'
import styles from './OverviewPage.module.css'

export function OverviewPage() {
  const { data: containers = [], error } = useContainers()
  const stats = useStats()
  const ports = useAppPorts()
  const live = Object.values(stats)
  const running = containers.filter((c) => c.state === 'running').length
  const attention = containers.filter(needsAttention)
  const listRef = useListNav<HTMLDivElement>()
  const setup = useSetup().data
  const stepsLeft = setup ? setup.steps.filter((s) => !s.done).length : 0

  const headline = error
    ? { tone: 'err' as const, text: 'Docker is unreachable' }
    : attention.length
      ? { tone: 'err' as const, text: `${attention.length} app${attention.length > 1 ? 's' : ''} need attention` }
      : { tone: 'ok' as const, text: 'All systems nominal' }

  return (
    <>
      <PageHeader
        eyebrow={`Overview · ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`}
        title={
          <>
            <Led tone={headline.tone} label={headline.text} />
            {headline.text}
          </>
        }
      />

      {stepsLeft > 0 && (
        <p className={styles.setup}>
          Setup isn't finished: {stepsLeft} of {setup?.steps.length} steps to go. <Link to="/setup">Continue setup</Link>
        </p>
      )}

      <div className={styles.stats}>
        <Stat label="Running" value={running} unit={`/${containers.length}`} />
        <Stat label="CPU" value={formatPercent(live.reduce((n, s) => n + s.cpu, 0))} />
        <Stat label="Memory" value={formatBytes(live.reduce((n, s) => n + s.memUsed, 0))} />
        <Stat label="Network in" value={formatRate(live.reduce((n, s) => n + s.rxRate, 0))} />
      </div>

      <Panel index={1} title={`Services · ${containers.length}`}>
        {error ? (
          <p className="muted">{error.message}</p>
        ) : (
          <div ref={listRef} className={styles.tiles}>
            {containers.map((c) => (
              <ServiceTile key={c.id} container={c} stats={stats[c.id]} port={ports[c.name]} />
            ))}
          </div>
        )}
      </Panel>
    </>
  )
}
