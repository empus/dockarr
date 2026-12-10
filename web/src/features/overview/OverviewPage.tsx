import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { appOf } from '../../api/client'
import { useContainers } from '../../api/queries'
import { useSetup } from '../../api/setup'
import { useTautulliOn } from '../../api/plexStats'
import { useAppPorts, useAppRoutes, useStack } from '../../api/stack'
import { useSystem } from '../../api/system'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Stat } from '../../components/ui/Card'
import { Led } from '../../components/ui/Led'
import { Panel } from '../../components/ui/Panel'
import { useBusyLevels, useSustained, type Busy } from '../../lib/busy'
import { formatBytes, formatPercent, formatRate } from '../../lib/format'
import { useListNav } from '../../lib/useListNav'
import { needsAttention } from '../apps/status'
import { ActivityPanel } from '../stats/ActivityPanel'
import { IrcSummary } from '../irc/IrcSummary'
import { DownloadsSummary } from './DownloadsSummary'
import { AttentionPanel } from './AttentionPanel'
import { HealPanel } from './HealPanel'
import { ServiceTile } from './ServiceTile'
import { UpdatesBanner } from './UpdatesBanner'
import { StorageSummary } from './StorageSummary'
import { TunnelSummary } from './TunnelSummary'
import { VpnSummary } from './VpnSummary'
import styles from './OverviewPage.module.css'

export function OverviewPage() {
  const { data: containers = [], error } = useContainers()
  const stats = useStats()
  const ports = useAppPorts()
  const routes = useAppRoutes()
  const system = useSystem().data
  const services = useStack().data?.services
  const on = (id: string) => !!services?.find((s) => s.id === id)?.enabled
  const tunnelOn = on('cloudflared')
  const vpnOn = on('gluetun')
  const plexStats = useTautulliOn()
  const live = Object.values(stats)
  const docker = system?.docker
  // On a Mac the containers run in Docker Desktop's VM, a part of the machine.
  const where = system?.os === 'darwin' ? " in Docker Desktop's VM" : ''
  const running = containers.filter((c) => c.state === 'running').length
  const attention = containers.filter(needsAttention)
  const listRef = useListNav<HTMLDivElement>()
  const setup = useSetup().data
  // Steps for services that are off are skipped, not left to do.
  const steps = setup?.steps.filter((s) => !s.skipped) ?? []
  const stepsLeft = steps.filter((s) => !s.done).length
  const justFinished = useSearch({ from: '/' }).setup === 'done'
  const navigate = useNavigate({ from: '/' })
  const { warn, crit } = useBusyLevels()
  const pct = (used?: number, total?: number) => (used != null && total ? (used * 100) / total : undefined)
  const appsCpu = live.reduce((n, s) => n + s.cpu, 0)
  const appsMem = live.reduce((n, s) => n + s.memUsed, 0)
  const appsMemPct = pct(appsMem, docker?.memTotal)
  const machineMemPct = pct(system?.machine.memUsed, system?.machine.memTotal)
  const busy = {
    appsCpu: useSustained(live.length ? appsCpu : undefined, warn, crit),
    appsMem: useSustained(appsMemPct, warn, crit),
    cpu: useSustained(system?.machine.cpu, warn, crit),
    mem: useSustained(machineMemPct, warn, crit),
  }
  const why = (b: Busy) =>
    b && `Above ${b === 'err' ? crit : warn}% for 30 seconds or more. Change the levels in Settings → Host.`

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

      {justFinished && (
        <section className={styles.done} role="status" aria-labelledby="setup-done">
          <h2 id="setup-done" className={styles.doneTitle}>
            <Led tone="ok" label="done" /> Setup complete
          </h2>
          <p>
            Your stack is running and connected: downloads go through the VPN, Sonarr and Radarr search your indexers,
            and Bazarr fetches subtitles. Add a show in Sonarr or a movie in Radarr to start. Open either from its tile
            below.
          </p>
          <p className="muted">
            Change any setting, or re-run a section's checks, in <Link to="/settings">Settings</Link>, and add more apps
            on the <Link to="/stack">Stack</Link> page.
          </p>
          <div>
            <Button size="sm" onClick={() => navigate({ search: {} })}>
              Dismiss
            </Button>
          </div>
        </section>
      )}

      <UpdatesBanner />

      {stepsLeft > 0 && (
        <p className={styles.setup}>
          Setup isn't finished: {stepsLeft} of {steps.length} steps to go. <Link to="/settings">Continue setup</Link>
        </p>
      )}

      <div className={styles.stats}>
        <Stat
          label="Running"
          value={running}
          unit={`/${containers.length}`}
          meter={containers.length ? (running * 100) / containers.length : undefined}
        />
        <Stat
          label="Apps CPU"
          value={formatPercent(appsCpu)}
          meter={appsCpu}
          tone={busy.appsCpu}
          title={why(busy.appsCpu)}
        >
          {docker && (
            <p className={styles.of}>
              of {docker.cores} cores{where}
            </p>
          )}
        </Stat>
        <Stat
          label="Apps memory"
          value={formatBytes(appsMem)}
          meter={appsMemPct}
          tone={busy.appsMem}
          title={why(busy.appsMem)}
        >
          {docker && (
            <p className={styles.of}>
              of {formatBytes(docker.memTotal)}
              {where}
            </p>
          )}
        </Stat>
        <Stat
          label="Machine CPU"
          value={system ? formatPercent(system.machine.cpu) : '—'}
          meter={system?.machine.cpu}
          tone={busy.cpu}
          title={why(busy.cpu)}
        >
          {system && <p className={styles.of}>{system.machine.cores} cores, everything running on it</p>}
        </Stat>
        <Stat
          label="Machine memory"
          value={system ? formatBytes(system.machine.memUsed) : '—'}
          meter={machineMemPct}
          tone={busy.mem}
          title={why(busy.mem)}
        >
          {system && (
            <p className={styles.of}>
              of {formatBytes(system.machine.memTotal)}, without caches
              {machineMemPct != null && ` · ${formatPercent(machineMemPct)}`}
            </p>
          )}
        </Stat>
        <Stat label="Network in" value={formatRate(live.reduce((n, s) => n + s.rxRate, 0))} />
      </div>

      <div className={styles.status}>
        <VpnSummary vpn={vpnOn} />
        {tunnelOn && <TunnelSummary />}
        <StorageSummary />
        <IrcSummary />
        {(on('qbittorrent') || on('sabnzbd')) && <DownloadsSummary />}
      </div>

      <AttentionPanel />

      {plexStats && <ActivityPanel link />}

      <Panel index={1} title={`Services · ${containers.length}`}>
        {error ? (
          <p className="muted">{error.message}</p>
        ) : (
          <div ref={listRef} className={styles.tiles}>
            {containers.map((c) => (
              <ServiceTile
                key={c.id}
                container={c}
                stats={stats[c.id]}
                port={ports[appOf(c)]}
                routes={routes[appOf(c)]}
              />
            ))}
          </div>
        )}
      </Panel>

      <HealPanel />
    </>
  )
}
