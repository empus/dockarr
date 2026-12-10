import { Link } from '@tanstack/react-router'
import { useBotStatuses } from '../../api/irc'
import { Led } from '../../components/ui/Led'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { botTone } from './status'
import styles from './IrcPage.module.css'

/** Each IRC bot's state in a line, for the Overview and Settings → Notifications. Nothing without bots,
 *  unless setup is wanted. */
export function IrcSummary({ offerSetup }: { offerSetup?: boolean }) {
  const statuses = useBotStatuses()
  if (!statuses) return null
  if (statuses.length === 0)
    return offerSetup ? (
      <p className="muted">
        dockarr can also post alerts to IRC channels and answer commands there.{' '}
        <Link to="/irc" search={{ add: true }}>
          Set up an IRC bot
        </Link>
      </p>
    ) : null
  const tones = statuses.map(botTone)
  const worst = tones.find((t) => t.tone === 'err') ?? tones.find((t) => t.tone === 'warn') ?? tones[0]
  const connected = statuses.filter((s) => s.connection.state === 'connected').length
  return (
    <section aria-label="IRC Bots">
      <LiveStatus card tone={worst.tone} label={`IRC · ${connected} of ${statuses.length} connected`}>
        {statuses.map((s, i) => (
          <Link key={s.id} to="/irc" search={{ bot: s.id }} className={styles.summaryLink}>
            <Led tone={tones[i].tone} label={tones[i].label} /> {s.name}
            <span className="muted">
              {' '}
              {s.connection.nick
                ? `${s.connection.nick} on ${s.connection.network || s.connection.server}`
                : tones[i].label}
            </span>
          </Link>
        ))}
      </LiveStatus>
    </section>
  )
}
