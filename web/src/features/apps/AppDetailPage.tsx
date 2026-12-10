import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router'
import { appOf } from '../../api/client'
import { useEffect, useState } from 'react'
import { useContainer } from '../../api/queries'
import { useRole } from '../../api/useRole'
import { useAppPorts, useAppRoutes } from '../../api/stack'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { Panel } from '../../components/ui/Panel'
import { RoleNote } from '../../components/ui/RoleNote'
import { Meter } from '../../components/ui/Meter'
import { appUrl } from '../../lib/appUrl'
import { formatBytes, formatPercent } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { AppActions } from './AppActions'
import { AppSettings } from './AppSettings'
import { LogViewer } from './LogViewer'
import { containerStatus } from './status'
import tabStyles from '../../components/ui/Tabs.module.css'
import styles from './AppDetailPage.module.css'

const open = (url: string) => window.open(url, '_blank', 'noopener,noreferrer')

const tabs = [
  { id: 'logs', label: 'Logs', keys: '1' },
  { id: 'info', label: 'Info', keys: '2' },
  { id: 'settings', label: 'Settings', keys: '3' },
] as const

const tabSearch = (id: (typeof tabs)[number]['id']) => (id === 'logs' ? {} : { tab: id })

export function AppDetailPage() {
  const { name } = useParams({ from: '/apps/$name' })
  const tab = useSearch({ from: '/apps/$name' }).tab ?? 'logs'
  const navigate = useNavigate({ from: '/apps/$name' })
  const { data: c, error } = useContainer(name)
  const { canOperate } = useRole()
  const live = useStats()[c?.id ?? '']
  // The stack's port for its web UI (qBittorrent's is published by gluetun), else its first published port.
  const app = c ? appOf(c) : name
  const webPort = useAppPorts()[app] ?? c?.ports[0]?.split(':')[0]
  const routes = useAppRoutes()[app] ?? []
  const lan = routes.find((r) => !r.public)
  const pub = routes.find((r) => r.public)
  const [wide, setWide] = useWide()

  useHotkeys([
    ...tabs.map((t) => ({
      keys: t.keys,
      label: `${t.label} tab`,
      group: 'App',
      run: () => navigate({ search: tabSearch(t.id) }),
    })),
    {
      keys: 'o',
      label: 'Open app UI',
      group: 'App',
      run: () => webPort && window.open(appUrl(webPort), '_blank', 'noopener,noreferrer'),
    },
    ...(lan ? [{ keys: 'h', label: 'Open at its HTTPS name', group: 'App', run: () => open(lan.url) }] : []),
    ...(pub ? [{ keys: 'p', label: 'Open its public address', group: 'App', run: () => open(pub.url) }] : []),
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
            {lan && (
              <a className={buttonClass()} href={lan.url} target="_blank" rel="noreferrer" title="On your network">
                <Icon name="lock" size={14} /> {lan.url.replace('https://', '')}
                <Kbd keys="h" />
              </a>
            )}
            {pub && (
              <a className={buttonClass()} href={pub.url} target="_blank" rel="noreferrer" title={pub.url}>
                <Icon name="globe" size={14} /> Public address
                <Kbd keys="p" />
              </a>
            )}
          </>
        }
      />
      <p className={styles.sub}>
        {c.image} · started {new Date(c.startedAt).toLocaleString()}
      </p>

      <div role="tablist" aria-label="App sections" className={tabStyles.tabs}>
        {tabs.map((t) => (
          <Link
            key={t.id}
            role="tab"
            aria-selected={tab === t.id}
            className={tab === t.id ? `${tabStyles.tab} ${tabStyles.active}` : tabStyles.tab}
            to="/apps/$name"
            params={{ name }}
            search={tabSearch(t.id)}
          >
            {t.label} <Kbd keys={t.keys} />
          </Link>
        ))}
      </div>

      <div className={wide && tab === 'logs' ? `${styles.body} ${styles.wide}` : styles.body}>
        <div className={styles.primary}>
          {tab === 'logs' ? (
            canOperate ? (
              <LogViewer
                url={`/api/stream/logs/${encodeURIComponent(c.name)}?tail=500`}
                file={`${c.name}.log`}
                wide={wide}
                onWide={setWide}
              />
            ) : (
              <RoleNote>read app logs, which can contain keys and addresses</RoleNote>
            )
          ) : tab === 'settings' ? (
            <AppSettings name={c.name} project={c.project} service={c.service} />
          ) : (
            <InfoPanel c={c} />
          )}
        </div>
        <aside className={styles.side}>
          <Panel index={3} title="Resources">
            {live ? (
              <div className={styles.metrics}>
                <Meter
                  label="CPU"
                  value={formatPercent(live.cpu)}
                  history={live.cpuHistory}
                  color="var(--accent)"
                  height={32}
                />
                <Meter
                  label="Memory"
                  value={`${formatBytes(live.memUsed)} of ${formatBytes(live.memLimit)}`}
                  history={live.memHistory}
                  color="var(--mem)"
                  height={32}
                  min={64 << 20}
                />
              </div>
            ) : (
              <p className="muted">Not running.</p>
            )}
          </Panel>
          {tab !== 'info' && <InfoPanel c={c} />}
        </aside>
      </div>
    </>
  )
}

const wideKey = 'dockarr.logs.wide'

/** Whether the logs use the full window width, remembered per browser. */
function useWide(): [boolean, (on: boolean) => void] {
  const [wide, setWide] = useState(() => {
    try {
      return localStorage.getItem(wideKey) === '1'
    } catch {
      return false
    }
  })
  useEffect(() => {
    const root = document.documentElement
    if (wide) root.dataset.wide = ''
    else delete root.dataset.wide
    return () => {
      delete root.dataset.wide
    }
  }, [wide])
  const set = (on: boolean) => {
    setWide(on)
    try {
      localStorage.setItem(wideKey, on ? '1' : '0')
    } catch {
      // private mode: remembered for this page only
    }
  }
  return [wide, set]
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
