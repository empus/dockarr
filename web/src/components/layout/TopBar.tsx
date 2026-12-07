import { Link, useNavigate } from '@tanstack/react-router'
import { usePlexActivity, useTautulliOn } from '../../api/plexStats'
import { useAuthStatus, useContainers, useSignOut } from '../../api/queries'
import { useStats } from '../../api/useStats'
import { formatBytes, formatPercent } from '../../lib/format'
import { toggleMode, useMode } from '../../lib/theme'
import { useScrollHide } from '../../lib/useScrollHide'
import { Button } from '../ui/Button'
import { Icon } from '../ui/Icon'
import { Kbd } from '../ui/Kbd'
import { Led } from '../ui/Led'
import { Menu } from '../ui/Menu'
import { Tooltip } from '../ui/Tooltip'
import styles from './TopBar.module.css'

/**
 * The bar above every page: search, how the stack is doing, light or dark
 * mode and the account menu. It tucks away while scrolling down and comes
 * back on the way up.
 */
export function TopBar({ onSearch, onShortcuts }: { onSearch: () => void; onShortcuts: () => void }) {
  const hidden = useScrollHide()
  const navigate = useNavigate()
  const mode = useMode()
  const { data: auth } = useAuthStatus()
  const signOut = useSignOut()
  const { data: containers = [] } = useContainers()
  const stats = Object.values(useStats())
  const plexOn = useTautulliOn()
  const playing = usePlexActivity(plexOn).data?.stream_count ?? 0

  const running = containers.filter((c) => c.state === 'running').length
  const cpu = stats.reduce((n, s) => n + s.cpu, 0)
  const mem = stats.reduce((n, s) => n + s.memUsed, 0)
  const tone = containers.length === 0 ? 'off' : running === containers.length ? 'ok' : 'warn'
  const user = auth?.user
  const other = mode === 'dark' ? 'light' : 'dark'

  return (
    <header className={styles.bar} data-hidden={hidden || undefined}>
      <Link to="/" className={styles.logo} aria-label="dockarr overview">
        D
      </Link>

      <Tooltip content="Search or run a command" keys="mod+k">
        <button type="button" className={styles.search} onClick={onSearch} aria-label="Search or run a command">
          <Icon name="search" size={14} />
          <span>Search or run…</span>
          <Kbd keys="mod+k" />
        </button>
      </Tooltip>

      <div className={styles.status}>
        <Link to="/apps" className={styles.stat}>
          <Led tone={tone} label={`${running} of ${containers.length} apps running`} />
          <span className="mono">
            {running}/{containers.length}
          </span>
          <span className={styles.wide}>running</span>
        </Link>
        <span className={`${styles.stat} ${styles.wide}`}>
          <span className="label">CPU</span>
          <span className="mono">{formatPercent(cpu)}</span>
        </span>
        <span className={`${styles.stat} ${styles.wide}`}>
          <span className="label">Mem</span>
          <span className="mono">{formatBytes(mem)}</span>
        </span>
        {plexOn && (
          <Link to="/stats" className={styles.stat}>
            <Icon name="play" size={12} />
            <span className="mono">{playing}</span>
            <span className={styles.wide}>playing</span>
          </Link>
        )}
      </div>

      <Button
        variant="ghost"
        className={styles.icon}
        tip={`Switch to ${other} mode`}
        shortcut="L"
        aria-label={`Switch to ${other} mode`}
        onClick={toggleMode}
      >
        <Icon name={mode === 'dark' ? 'sun' : 'moon'} />
      </Button>

      <Menu
        label="Account"
        buttonClass={styles.avatar}
        button={user?.username.slice(0, 1).toUpperCase() ?? '?'}
        header={
          <>
            <div className={styles.user}>{user?.username}</div>
            <div className="muted">{user?.role}</div>
          </>
        }
        items={[
          { label: 'Settings', icon: 'settings', keys: 'g s', onSelect: () => navigate({ to: '/settings' }) },
          { label: 'Keyboard shortcuts', icon: 'keyboard', keys: '?', onSelect: onShortcuts },
          { label: 'Sign out', icon: 'logout', onSelect: () => signOut.mutate() },
        ]}
      />
    </header>
  )
}
