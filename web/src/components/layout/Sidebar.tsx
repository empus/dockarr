import { Link } from '@tanstack/react-router'
import { useContainers } from '../../api/queries'
import { useStats } from '../../api/useStats'
import { useNavItems } from '../../app/useNavItems'
import { formatBytes, formatPercent } from '../../lib/format'
import { sidebarPref } from '../../lib/prefs'
import { Icon } from '../ui/Icon'
import { Kbd } from '../ui/Kbd'
import { Tooltip } from '../ui/Tooltip'
import styles from './Sidebar.module.css'

export function Sidebar({ onSearch }: { onSearch: () => void }) {
  const [mode] = sidebarPref.use()
  const navItems = useNavItems()
  const collapsed = mode === 'collapsed'
  const { data: containers = [] } = useContainers()
  const stats = Object.values(useStats())
  const running = containers.filter((c) => c.state === 'running').length
  const cpu = stats.reduce((n, s) => n + s.cpu, 0)
  const mem = stats.reduce((n, s) => n + s.memUsed, 0)

  return (
    <nav aria-label="Primary" className={collapsed ? `${styles.sidebar} ${styles.collapsed}` : styles.sidebar}>
      <div className={styles.brand}>
        <span className={styles.logo} aria-hidden="true">
          D
        </span>
        {!collapsed && <span className={styles.name}>dockarr</span>}
      </div>

      <Tooltip content="Search or run a command" keys="mod+k">
        <button type="button" className={styles.search} onClick={onSearch} aria-label="Search or run a command">
          <Icon name="search" size={14} />
          {!collapsed && (
            <>
              <span>Search or run…</span>
              <Kbd keys="mod+k" />
            </>
          )}
        </button>
      </Tooltip>

      {navItems.map((item) => {
        const link = (
          <Link
            key={item.to}
            to={item.to}
            className={styles.item}
            activeProps={{ className: `${styles.item} ${styles.active}`, 'aria-current': 'page' }}
            activeOptions={{ exact: item.to === '/' }}
            aria-label={collapsed ? item.label : undefined}
          >
            <Icon name={item.icon} />
            {!collapsed && (
              <>
                <span>{item.label}</span>
                <Kbd keys={item.keys} />
              </>
            )}
          </Link>
        )
        return collapsed ? (
          <Tooltip key={item.to} content={item.label} keys={item.keys}>
            {link}
          </Tooltip>
        ) : (
          link
        )
      })}

      {!collapsed && (
        <div className={styles.host}>
          <div className="mono">
            {running}/{containers.length} running
          </div>
          <div className="muted">
            cpu {formatPercent(cpu)} · mem {formatBytes(mem)}
          </div>
        </div>
      )}
    </nav>
  )
}
