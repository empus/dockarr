import { useHeal } from '../../api/heal'
import { Led } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { formatClock, formatDate } from '../../lib/format'
import styles from './HealPanel.module.css'

const shown = 8

function when(iso: string) {
  const sameDay = new Date(iso).toDateString() === new Date().toDateString()
  return sameDay ? formatClock(iso) : `${formatDate(iso)} ${formatClock(iso)}`
}

/** What dockarr repaired by itself, and what it couldn't fix. */
export function HealPanel() {
  const { data, error } = useHeal()
  const events = data?.events ?? []
  return (
    <Panel index={2} title="Self-heal">
      {error ? (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      ) : (
        <>
          <p className="muted">
            Every minute dockarr keeps the VPN on its pinned server, keeps qBittorrent on the VPN, asks trackers again
            for stalled torrents, and clears the backoff Sonarr, Radarr and Prowlarr put on what failed, once it works
            again.{' '}
            {data?.lastRun ? `Last checked ${formatClock(data.lastRun)}.` : 'The first check runs shortly after start.'}
          </p>
          {events.length === 0 ? (
            <p className="muted">Nothing has needed fixing since dockarr started.</p>
          ) : (
            <ul className={styles.list}>
              {events.slice(0, shown).map((e) => (
                <li key={e.app + e.message} className={styles.item}>
                  <Led tone={e.ok ? 'ok' : 'err'} label={e.ok ? 'fixed' : 'needs you'} />
                  <time className={styles.time} dateTime={e.time}>
                    {when(e.time)}
                  </time>
                  <span className={styles.app}>{e.app}</span>
                  <span>
                    {e.message}
                    {e.count > 1 && <span className="muted"> ×{e.count}</span>}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </Panel>
  )
}
