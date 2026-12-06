import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { useContainer } from '../../api/queries'
import { useAppPorts } from '../../api/stack'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { Panel } from '../../components/ui/Panel'
import { Sparkline } from '../../components/ui/Sparkline'
import { appUrl } from '../../lib/appUrl'
import { formatBytes, formatPercent } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { AppActions } from './AppActions'
import { LogViewer } from './LogViewer'
import { containerStatus } from './status'
import styles from './AppDetailPage.module.css'

const tabs = [
  { id: 'logs', label: 'Logs', keys: '1' },
  { id: 'info', label: 'Info', keys: '2' },
] as const

export function AppDetailPage() {
  const { name } = useParams({ from: '/apps/$name' })
  const tab = useSearch({ from: '/apps/$name' }).tab ?? 'logs'
  const navigate = useNavigate({ from: '/apps/$name' })
  const { data: c, error } = useContainer(name)
  const live = useStats()[c?.id ?? '']
  // The stack's port for its web UI (qBittorrent's is published by gluetun), else its first published port.
  const webPort = useAppPorts()[name] ?? c?.ports[0]?.split(':')[0]

  useHotkeys([
    ...tabs.map((t) => ({
      keys: t.keys,
      label: `${t.label} tab`,
      group: 'App',
      run: () => navigate({ search: t.id === 'info' ? { tab: 'info' } : {} }),
    })),
    { keys: 'o', label: 'Open app UI', group: 'App', run: () => webPort && window.open(appUrl(webPort), '_blank') },
  ])

  if (error) return <p className="muted">{error.message}</p>
  if (!c) return <p className="muted">Loading…</p>
  const status = containerStatus(c)

  return (
    <>
      <div className={styles.crumbs}>
        <Link to="/apps">Apps</Link> / <span>{c.name}</span>
      </div>
      <PageHeader
        title={
          <>
            <span className="mono">{c.name}</span>
            <Led tone={status.tone} label={status.label} />
            <span className={styles.state}>{status.label}</span>
          </>
        }
        actions={
          <>
            <AppActions c={c} />
            {webPort && (
              <a className={buttonClass('primary')} href={appUrl(webPort)} target="_blank" rel="noreferrer">
                Open {c.name} <Icon name="external" size={14} />
                <Kbd keys="o" onAccent />
              </a>
            )}
          </>
        }
      />
      <p className={styles.sub}>
        {c.image} · started {new Date(c.startedAt).toLocaleString()}
      </p>

      <div role="tablist" aria-label="App sections" className={styles.tabs}>
        {tabs.map((t) => (
          <Link
            key={t.id}
            role="tab"
            aria-selected={tab === t.id}
            className={tab === t.id ? `${styles.tab} ${styles.active}` : styles.tab}
            to="/apps/$name"
            params={{ name }}
            search={t.id === 'info' ? { tab: 'info' } : {}}
          >
            {t.label} <Kbd keys={t.keys} />
          </Link>
        ))}
      </div>

      <div className={styles.body}>
        <div className={styles.primary}>{tab === 'logs' ? <LogViewer name={c.name} /> : <InfoPanel c={c} />}</div>
        <aside className={styles.side}>
          <Panel index={3} title="Resources">
            {live ? (
              <div className={styles.metrics}>
                <div>
                  <div className={styles.metric}>
                    <span className="muted">CPU</span>
                    <span className="mono">{formatPercent(live.cpu)}</span>
                  </div>
                  <Sparkline values={live.cpuHistory} color="var(--focus)" height={28} />
                </div>
                <div className={styles.metric}>
                  <span className="muted">Memory</span>
                  <span className="mono">
                    {formatBytes(live.memUsed)} / {formatBytes(live.memLimit)}
                  </span>
                </div>
              </div>
            ) : (
              <p className="muted">Not running.</p>
            )}
          </Panel>
          {tab === 'logs' && <InfoPanel c={c} />}
        </aside>
      </div>
    </>
  )
}

function InfoPanel({ c }: { c: NonNullable<ReturnType<typeof useContainer>['data']> }) {
  const rows: [string, string][] = [
    ['networks', c.networks.join(', ') || '—'],
    ['ports', c.ports.join(' ') || '—'],
    ['restart', c.restartPolicy || '—'],
    ...c.mounts.map((m): [string, string] => [m.destination, `${m.source}${m.readWrite ? '' : ' (ro)'}`]),
  ]
  return (
    <Panel index={4} title="Container">
      <dl className={styles.info}>
        {rows.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </Panel>
  )
}
