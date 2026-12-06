import { Link } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { useContainers } from '../../api/queries'
import { useAppPorts, useAppRoutes } from '../../api/stack'
import { useStats } from '../../api/useStats'
import { PageHeader } from '../../components/layout/PageHeader'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { OpenApp } from '../../components/ui/OpenApp'
import { Panel } from '../../components/ui/Panel'
import { formatBytes, formatPercent } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { useListNav } from '../../lib/useListNav'
import { containerStatus } from './status'
import styles from './AppsPage.module.css'

export function AppsPage() {
  const { data: containers = [], error, isLoading } = useContainers()
  const stats = useStats()
  const ports = useAppPorts()
  const routes = useAppRoutes()
  const [filter, setFilter] = useState('')
  const filterRef = useRef<HTMLInputElement>(null)
  const listRef = useListNav<HTMLTableSectionElement>()

  useHotkeys([{ keys: '/', label: 'Filter apps', group: 'Apps', run: () => filterRef.current?.focus() }])

  const q = filter.trim().toLowerCase()
  const shown = containers.filter((c) => !q || c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q))

  return (
    <>
      <PageHeader
        eyebrow="Apps"
        title={`${containers.filter((c) => c.state === 'running').length} of ${containers.length} running`}
        actions={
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
        }
      />
      <Panel index={1} title="Containers">
        {error ? (
          <p className="muted">{error.message}</p>
        ) : isLoading ? (
          <p className="muted">Loading…</p>
        ) : (
          <div className={styles.scroll}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Status</th>
                  <th>CPU</th>
                  <th>Memory</th>
                  <th>Image</th>
                  <th>Ports</th>
                  <th className={styles.open}>Open</th>
                </tr>
              </thead>
              <tbody ref={listRef}>
                {shown.map((c) => {
                  const s = containerStatus(c)
                  const st = stats[c.id]
                  return (
                    <tr key={c.id}>
                      <td>
                        <Link to="/apps/$name" params={{ name: c.name }} className={styles.rowLink} data-nav-item>
                          <Led tone={s.tone} label={s.label} />
                          {c.name}
                        </Link>
                      </td>
                      <td className="muted">{c.status}</td>
                      <td>{st ? formatPercent(st.cpu) : '—'}</td>
                      <td>{st ? formatBytes(st.memUsed) : '—'}</td>
                      <td className={`muted ${styles.image}`}>{c.image}</td>
                      <td className="muted">{c.ports.join(' ') || '—'}</td>
                      <td className={styles.open}>
                        {c.state === 'running' && (
                          <OpenApp
                            name={c.name}
                            port={ports[c.name]}
                            routes={routes[c.name]}
                            className={styles.openApp}
                          />
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
            {shown.length === 0 && <p className="muted">No apps match “{filter}”.</p>}
          </div>
        )}
      </Panel>
    </>
  )
}
