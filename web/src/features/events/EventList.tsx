import { useDismissEvent, type StackEvent } from '../../api/events'
import { useRole } from '../../api/useRole'
import { Button } from '../../components/ui/Button'
import { Led, type Tone } from '../../components/ui/Led'
import { formatClock, formatDate } from '../../lib/format'
import styles from './EventList.module.css'

const kinds: Record<StackEvent['kind'], [Tone, string]> = {
  problem: ['err', 'Problem'],
  warning: ['warn', 'Warning'],
  fixed: ['ok', 'Fixed'],
  repair: ['ok', 'Repaired'],
  action: ['info', 'Change'],
  update: ['info', 'Update'],
}

function when(iso: string) {
  const sameDay = new Date(iso).toDateString() === new Date().toDateString()
  return sameDay ? formatClock(iso) : `${formatDate(iso)} ${formatClock(iso)}`
}

/** Events, newest first: what broke, what dockarr fixed, and who changed
 *  what. Open problems and warnings can be dismissed. */
export function EventList({ events, onApp }: { events: StackEvent[]; onApp?: (app: string) => void }) {
  const { canOperate } = useRole()
  const dismiss = useDismissEvent()
  return (
    <ul className={styles.list}>
      {events.map((e) => {
        const [tone, label] = kinds[e.kind]
        const app = e.app || 'dockarr'
        return (
          <li key={e.id} className={styles.item}>
            <Led
              tone={e.open || e.kind === 'action' || e.kind === 'update' ? tone : 'off'}
              label={e.open ? `${label}, open` : label}
            />
            <time className={styles.time} dateTime={e.time}>
              {when(e.time)}
            </time>
            {onApp ? (
              <button type="button" className={styles.app} onClick={() => onApp(e.app)} title={`Only ${app}`}>
                {app}
              </button>
            ) : (
              <span className={styles.app}>{app}</span>
            )}
            <span className={styles.message}>
              {e.message}
              {e.count > 1 && <span className="muted"> ×{e.count}</span>}
              {e.actor && <span className="muted"> · by {e.actor}</span>}
              {!e.open && (e.kind === 'problem' || e.kind === 'warning') && <span className="muted"> · over</span>}
            </span>
            {e.open && canOperate && (
              <Button
                size="sm"
                variant="ghost"
                disabled={dismiss.isPending}
                onClick={() => dismiss.mutate(e.id)}
                title="Hide it until it's reported again"
              >
                Dismiss
              </Button>
            )}
          </li>
        )
      })}
      {dismiss.error && (
        <li role="alert" className="error">
          {dismiss.error.message}
        </li>
      )}
    </ul>
  )
}
