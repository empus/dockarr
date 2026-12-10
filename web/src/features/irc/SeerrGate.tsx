import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { useSeerrUsers } from '../../api/irc'
import { Notice } from '../../components/ui/Notice'
import { useAppStates } from '../apps/useAppStates'

/**
 * Shows children only once Seerr answers, since every bot user makes their
 * requests as a Seerr user. Otherwise says what to do first: turn Seerr on,
 * start it, or finish setting it up.
 */
export function SeerrGate({ children }: { children: ReactNode }) {
  const seerr = useAppStates(['seerr'])?.[0]
  const running = seerr?.state === 'running'
  const users = useSeerrUsers(running)

  if (!seerr || (running && users.isLoading)) return <p className="muted">Checking Seerr…</p>
  if (seerr.state === 'off')
    return (
      <Notice
        action={
          <Link to="/settings" search={{ step: 'services' }}>
            Turn on Seerr
          </Link>
        }
      >
        <p>
          IRC Bots need Seerr: each bot user makes requests as one of Seerr's users. Turn Seerr on in Settings →
          Services, then set it up in Settings → Requests.
        </p>
      </Notice>
    )
  if (!running)
    return (
      <Notice
        tone="warn"
        action={
          seerr.state === 'stopped' ? (
            <Link to="/apps/$name" params={{ name: 'seerr' }}>
              Open Seerr
            </Link>
          ) : (
            <Link to="/stack">Open Stack</Link>
          )
        }
      >
        <p>
          IRC Bots need Seerr, which{' '}
          {seerr.state === 'stopped' ? "isn't running. Start it" : "isn't deployed yet. Apply it"} first: each bot user
          makes requests as one of Seerr's users.
        </p>
      </Notice>
    )
  if (users.error)
    return (
      <Notice
        tone="warn"
        action={
          <Link to="/settings" search={{ step: 'requests' }}>
            Set up Seerr
          </Link>
        }
      >
        <p>
          Seerr is running but doesn't answer dockarr yet ({users.error.message}). Finish setting it up in Settings →
          Requests.
        </p>
      </Notice>
    )
  return children
}
