import { Link } from '@tanstack/react-router'
import { useSetup } from '../../api/setup'
import { Notice } from '../../components/ui/Notice'
import type { AppStatus } from './useAppStates'

/** "Sonarr", "Sonarr and Radarr", "qBittorrent, Sonarr and Radarr". */
function names(apps: AppStatus[]) {
  const n = apps.map((a) => a.name)
  return n.length < 2 ? n.join('') : `${n.slice(0, -1).join(', ')} and ${n.at(-1)}`
}

/**
 * Explains why a page has nothing from apps that are turned on but not
 * running, with the way to start them: finishing setup, the Stack page, or
 * the app's own page. Renders nothing when there are none.
 */
export function NotRunning({ apps }: { apps: AppStatus[] }) {
  const complete = useSetup().data?.complete
  const pending = apps.filter((a) => a.state === 'pending')
  const stopped = apps.filter((a) => a.state === 'stopped')
  const one = (list: AppStatus[]) => list.length === 1
  if (!pending.length && !stopped.length) return null
  return (
    <>
      {pending.length > 0 &&
        (complete ? (
          <Notice action={<Link to="/stack">Open Stack</Link>}>
            <p>
              {names(pending)} {one(pending) ? "isn't" : "aren't"} deployed yet. Apply the changes on the Stack page to
              start {one(pending) ? 'it' : 'them'}.
            </p>
          </Notice>
        ) : (
          <Notice action={<Link to="/settings">Continue setup</Link>}>
            <p>
              {names(pending)} {one(pending) ? "isn't" : "aren't"} running yet.{' '}
              {one(pending) ? 'It starts' : 'They start'} when you finish setup, and {one(pending) ? 'its' : 'their'}{' '}
              details show here then.
            </p>
          </Notice>
        ))}
      {stopped.length > 0 && (
        <Notice
          tone="warn"
          action={
            one(stopped) ? (
              <Link to="/apps/$name" params={{ name: stopped[0].id }}>
                Open {stopped[0].name}
              </Link>
            ) : (
              <Link to="/apps">Open Apps</Link>
            )
          }
        >
          <p>
            {names(stopped)} {one(stopped) ? "isn't" : "aren't"} running. Start {one(stopped) ? 'it' : 'them'} from the
            Apps page to see {one(stopped) ? 'its' : 'their'} details here.
          </p>
        </Notice>
      )}
    </>
  )
}
