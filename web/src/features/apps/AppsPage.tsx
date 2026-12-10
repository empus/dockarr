import { Link } from '@tanstack/react-router'
import { appOf } from '../../api/client'
import { useRef, useState } from 'react'
import { useContainers } from '../../api/queries'
import { useAppPorts, useAppRoutes } from '../../api/stack'
import { useCheckUpdates, useUpdates } from '../../api/updates'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge } from '../../components/ui/Badge'
import { Notice } from '../../components/ui/Notice'
import { ProblemBadge } from '../events/ProblemBadge'
import { Button } from '../../components/ui/Button'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { OpenApp } from '../../components/ui/OpenApp'
import { Panel } from '../../components/ui/Panel'
import { Segmented } from '../../components/ui/Segmented'
import { formatAgo, formatBytes, formatPercent } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { appsViewPref } from '../../lib/prefs'
import { useListNav } from '../../lib/useListNav'
import { ServiceTile } from '../overview/ServiceTile'
import { SelfUpdate } from './SelfUpdate'
import { UpdateAll } from './UpdateAll'
import { containerStatus } from './status'
import { useRole } from '../../api/useRole'
import styles from './AppsPage.module.css'

export function AppsPage() {
  const { data: containers = [], error, isLoading } = useContainers()
  const stats = useStats()
  const ports = useAppPorts()
  const routes = useAppRoutes()
  const [filter, setFilter] = useState('')
  const filterRef = useRef<HTMLInputElement>(null)
  const listRef = useListNav<HTMLDivElement>()
  const [view, setView] = appsViewPref.use()
  const { data: updates } = useUpdates()
  const check = useCheckUpdates()
  const { canOperate } = useRole()
  const newer = new Set(updates?.updates.map((u) => u.app))
  const unchecked = updates?.errors ?? []

  useHotkeys([
    { keys: '/', label: 'Filter apps', group: 'Apps', run: () => filterRef.current?.focus() },
    { keys: 'v', label: 'Table or cards', group: 'Apps', run: () => setView(view === 'table' ? 'cards' : 'table') },
    ...(canOperate ? [{ keys: 'c', label: 'Check for updates', group: 'Apps', run: () => check.mutate() }] : []),
  ])

  const q = filter.trim().toLowerCase()
  const shown = containers.filter((c) => !q || c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q))

  return (
    <>
      <PageHeader
        eyebrow="Apps"
        title={`${containers.filter((c) => c.state === 'running').length} of ${containers.length} running`}
        wideActions
        actions={
          <>
            <div className={styles.view}>
              <Segmented
                label="View"
                value={view}
                onChange={setView}
                options={[
                  { value: 'table', label: 'Table' },
                  { value: 'cards', label: 'Cards' },
                ]}
              />
              <Kbd keys="v" />
            </div>
            <label className={styles.filter}>
              <span className="sr-only">Filter apps</span>
              <input
                ref={filterRef}
                value={filter}
                placeholder="Filter…"
                onChange={(e) => setFilter(e.target.value)}
                onKeyDown={(e) => e.key === 'Escape' && (setFilter(''), e.currentTarget.blur())}
              />
              <Kbd keys="/" />
            </label>
          </>
        }
      />
      <p className={styles.updates}>
        {canOperate && (
          <Button size="sm" shortcut="c" onClick={() => check.mutate()} disabled={check.isPending}>
            {check.isPending ? 'Checking…' : 'Check for updates'}
          </Button>
        )}
        <UpdateAll />
        <span className="muted">
          {updates?.updates.length
            ? `${updates.updates.length} with a newer version: update them all, or open one to update it. dockarr backs each up first.`
            : updates?.checkedAt
              ? 'Every app is on its newest version.'
              : 'dockarr checks every 12 hours.'}
          {updates?.checkedAt && ` Checked ${formatAgo(Date.parse(updates.checkedAt) / 1000)}.`}
        </span>
        {check.error && (
          <span role="alert" className="error">
            {check.error.message}
          </span>
        )}
      </p>
      {unchecked.length > 0 && (
        <div className={styles.unchecked}>
          <Notice tone="warn">
            <p>
              Couldn't check {unchecked.length} app{unchecked.length === 1 ? '' : 's'} for a newer version. What an
              earlier check found is kept, and dockarr tries again at its next check.
            </p>
            <ul>
              {unchecked.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          </Notice>
        </div>
      )}
      <SelfUpdate updates={updates} />
      <Panel index={1} title="Containers">
        {error ? (
          <p className="muted">{error.message}</p>
        ) : isLoading ? (
          <p className="muted">Loading…</p>
        ) : (
          <div ref={listRef} className={styles.scroll}>
            {view === 'cards' ? (
              <div className={styles.cards}>
                {shown.map((c) => (
                  <ServiceTile
                    key={c.id}
                    container={c}
                    stats={stats[c.id]}
                    port={ports[appOf(c)]}
                    routes={routes[appOf(c)]}
                    details
                  />
                ))}
              </div>
            ) : (
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th className={styles.status}>Status</th>
                    <th>CPU</th>
                    <th className={styles.memory}>Memory</th>
                    <th className={styles.more}>Image</th>
                    <th className={styles.more}>Ports</th>
                    <th className={styles.open}>Open</th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((c) => {
                    const s = containerStatus(c)
                    const st = stats[c.id]
                    return (
                      <tr key={c.id}>
                        <td>
                          <Link to="/apps/$name" params={{ name: c.name }} className={styles.rowLink} data-nav-item>
                            <Led tone={s.tone} label={s.label} />
                            {c.name}
                            {newer.has(c.name) && <Badge tone="accent">update</Badge>}
                            <ProblemBadge id={appOf(c)} />
                          </Link>
                        </td>
                        <td className={`muted ${styles.status}`}>{c.status}</td>
                        <td>{st ? formatPercent(st.cpu) : '—'}</td>
                        <td className={styles.memory}>{st ? formatBytes(st.memUsed) : '—'}</td>
                        <td className={`muted ${styles.image} ${styles.more}`}>{c.image}</td>
                        <td className={`muted ${styles.more}`}>{c.ports.join(' ') || '—'}</td>
                        <td className={styles.open}>
                          {c.state === 'running' && (
                            <OpenApp
                              name={c.name}
                              port={ports[appOf(c)]}
                              routes={routes[appOf(c)]}
                              className={styles.openApp}
                            />
                          )}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            )}
            {shown.length === 0 && <p className="muted">No apps match “{filter}”.</p>}
          </div>
        )}
      </Panel>
    </>
  )
}
