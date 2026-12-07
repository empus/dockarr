import { Link } from '@tanstack/react-router'
import { useNavItems } from '../../app/useNavItems'
import { Icon } from '../ui/Icon'
import styles from './BottomNav.module.css'

/** Phone navigation: shown instead of the sidebar on narrow screens. */
export function BottomNav({ onSearch }: { onSearch: () => void }) {
  const navItems = useNavItems().filter((i) => !i.notOnPhone)
  return (
    <nav aria-label="Primary" className={styles.bar}>
      {navItems.map((item) => (
        <Link
          key={item.to}
          to={item.to}
          className={styles.tab}
          activeProps={{ className: `${styles.tab} ${styles.active}`, 'aria-current': 'page' }}
          activeOptions={{ exact: item.to === '/' }}
        >
          <Icon name={item.icon} size={20} />
          {item.short ?? item.label}
        </Link>
      ))}
      <button type="button" className={styles.tab} onClick={onSearch}>
        <Icon name="search" size={20} />
        Search
      </button>
    </nav>
  )
}
