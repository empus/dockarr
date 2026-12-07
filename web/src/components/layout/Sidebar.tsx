import { Link } from '@tanstack/react-router'
import { useNavItems } from '../../app/useNavItems'
import { sidebarPref, toggleSidebar } from '../../lib/prefs'
import { Icon } from '../ui/Icon'
import { Kbd } from '../ui/Kbd'
import { Tooltip } from '../ui/Tooltip'
import styles from './Sidebar.module.css'

export function Sidebar() {
  const [mode] = sidebarPref.use()
  const navItems = useNavItems()
  const collapsed = mode === 'collapsed'
  const toggleLabel = collapsed ? 'Expand sidebar' : 'Collapse sidebar'

  return (
    <nav aria-label="Primary" className={collapsed ? `${styles.sidebar} ${styles.collapsed}` : styles.sidebar}>
      <Link to="/" className={styles.brand} aria-label={collapsed ? 'dockarr overview' : undefined}>
        <span className={styles.logo} aria-hidden="true">
          D
        </span>
        {!collapsed && <span className={styles.name}>dockarr</span>}
      </Link>

      {navItems.map((item, i) => {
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
        const entry = collapsed ? (
          <Tooltip key={item.to} content={item.label} keys={item.keys}>
            {link}
          </Tooltip>
        ) : (
          link
        )
        // The first bottom item starts the group at the foot of the sidebar.
        return item.bottom && !navItems[i - 1]?.bottom
          ? [<span key="spacer" className={styles.spacer} />, entry]
          : entry
      })}

      <Tooltip content={toggleLabel} keys="[">
        <button
          type="button"
          className={`${styles.item} ${styles.toggle}`}
          onClick={toggleSidebar}
          aria-label={toggleLabel}
          aria-expanded={!collapsed}
        >
          <span className={collapsed ? styles.flip : undefined}>
            <Icon name="sidebar" />
          </span>
          {!collapsed && (
            <>
              <span>Collapse</span>
              <Kbd keys="[" />
            </>
          )}
        </button>
      </Tooltip>
    </nav>
  )
}
