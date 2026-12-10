import { Link, useNavigate } from '@tanstack/react-router'
import { useEventStatus } from '../../api/events'
import { usePlexActivity, useTautulliOn } from '../../api/plexStats'
import { diskTone, usedPct, useStorage } from '../../api/storage'
import { useAuthStatus, useContainers, useSignOut } from '../../api/queries'
import { useStats } from '../../api/useStats'
import { formatBytes, formatPercent, formatRate, formatSize } from '../../lib/format'
import { toggleMode, useMode } from '../../lib/theme'
import { useScrollHide } from '../../lib/useScrollHide'
import { Icon } from '../ui/Icon'
import { Kbd } from '../ui/Kbd'
import { Led } from '../ui/Led'
import { Menu } from '../ui/Menu'
import { Tooltip } from '../ui/Tooltip'
import styles from './TopBar.module.css'

/**
 * The bar above every page: search, how the stack is doing (apps running,
 * CPU, memory, network, how full the media share is, Plex streams), and the account
 * bell (problems you haven't seen, on the Events page), and the account
 * menu (your account, light or dark mode, shortcuts, signing out). It tucks away while scrolling down and comes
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
  const unread = useEventStatus().data?.unread ?? 0

  const running = containers.filter((c) => c.state === 'running').length
  const cpu = stats.reduce((n, s) => n + s.cpu, 0)
  const mem = stats.reduce((n, s) => n + s.memUsed, 0)
  const rx = stats.reduce((n, s) => n + s.rxRate, 0)
  const tx = stats.reduce((n, s) => n + s.txRate, 0)
  const storage = useStorage().data
  const share = storage?.share
  const sharePct = share ? usedPct(share) : 0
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
        <span className={`${styles.stat} ${styles.wide}`} title="The apps' network traffic">
          <span className="label">Net</span>
          <span className="mono">
            ↓{formatRate(rx)} ↑{formatRate(tx)}
          </span>
        </span>
        {share && storage && (
          <Link
            to="/storage"
            className={styles.stat}
            title={
              storage.stuck
                ? "The media share isn't accepting writes"
                : `${formatSize(share.free)} free on the media share`
            }
          >
            <Led
              tone={storage.stuck ? 'err' : diskTone(sharePct, storage.warnPct, storage.fullPct)}
              label={
                storage.stuck ? "Media share isn't accepting writes" : `Media share ${formatPercent(sharePct)} full`
              }
            />
            <span className={styles.wide}>Share</span>
            <span className="mono">{formatPercent(sharePct)}</span>
          </Link>
        )}
        {plexOn && (
          <Link to="/stats" className={styles.stat}>
            <Icon name="play" size={12} />
            <span className="mono">{playing}</span>
            <span className={styles.wide}>playing</span>
          </Link>
        )}
      </div>

      <Tooltip content={unread ? `${unread} new problem${unread === 1 ? '' : 's'}` : 'Events'} keys="g e">
        <Link
          to="/events"
          className={styles.bell}
          aria-label={unread ? `Events: ${unread} new problem${unread === 1 ? '' : 's'}` : 'Events'}
        >
          <Icon name="bell" size={16} />
          {unread > 0 && <span className={styles.unread}>{unread > 9 ? '9+' : unread}</span>}
        </Link>
      </Tooltip>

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
          { label: 'Account', icon: 'user', keys: 'g u', onSelect: () => navigate({ to: '/account' }) },
          {
            label: `Switch to ${other} mode`,
            icon: mode === 'dark' ? 'sun' : 'moon',
            keys: 'L',
            onSelect: toggleMode,
          },
          { label: 'Keyboard shortcuts', icon: 'keyboard', keys: '?', onSelect: onShortcuts },
          { label: 'Sign out', icon: 'logout', onSelect: () => signOut.mutate() },
        ]}
      />
    </header>
  )
}
