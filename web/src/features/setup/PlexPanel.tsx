import { useEffect, useState, type ReactNode } from 'react'
import { usePlex, usePlexPin, type SetupInput } from '../../api/setup'
import { Button } from '../../components/ui/Button'
import { Led } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import { Stage, stageStates } from '../../components/ui/Stages'
import { useHotkeys } from '../../lib/hotkeys'
import { useRole } from '../../api/useRole'
import styles from './PlexPanel.module.css'

const STACK = 'stack'

/**
 * The Plex step's stages: sign in to Plex in a plex.tv window, pick the
 * server the apps use (one of the account's own, or a new one in the stack),
 * then set it up; children (the checks) go in the last stage. stamp changes
 * after every check, so the account and servers are read again.
 */
export function PlexPanel({
  busy,
  stamp,
  done,
  onRun,
  hotkeys = true,
  children,
}: {
  busy: boolean
  /** Register its shortcuts (i, d); off where it's embedded in another page. */
  hotkeys?: boolean
  stamp?: string
  /** The step's checks pass. */
  done: boolean
  onRun: (action: string, input?: SetupInput) => void
  children: ReactNode
}) {
  const { data, error, refetch } = usePlex()
  const pin = usePlexPin()
  const [picked, setPicked] = useState<string | null>(null)
  const [link, setLink] = useState<string | null>(null)
  const locked = !useRole().canAdmin

  useEffect(() => {
    refetch()
  }, [stamp, refetch])

  const signIn = () => {
    // Open the window now, while the click still allows it, and send it to
    // plex.tv once the sign-in is started.
    const win = window.open('', 'plex-signin', 'width=600,height=720')
    pin.mutate(undefined, {
      onSuccess: ({ id, url }) => {
        if (win) win.location.href = url
        else setLink(url)
        onRun('signin', { pin: id })
      },
      onError: () => win?.close(),
    })
  }
  const fallback = data?.stackOn ? STACK : data?.servers.length === 1 ? data.servers[0].id : ''
  const choice = picked ?? (data?.choice || fallback)
  const setUp = () => choice && onRun('connect', { plex: choice })
  const signedIn = !!data?.signedIn

  useHotkeys(
    hotkeys && !locked
      ? [
          { keys: 'i', label: 'Sign in with Plex', group: 'Settings', run: () => !busy && signIn() },
          ...(signedIn ? [{ keys: 'd', label: 'Set up Plex', group: 'Settings', run: () => !busy && setUp() }] : []),
        ]
      : [],
  )
  const key = (k: string) => (hotkeys && !locked ? k : undefined)

  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data) return null
  const [signInState, chooseState, setUpState] = stageStates([signedIn, signedIn && !!data.choice, done])
  return (
    <>
      <Stage title="Sign in to Plex" state={signInState}>
        {signedIn ? (
          <div className={styles.row}>
            <Led tone="ok" label="signed in" />
            <span>
              Signed in as <strong>{data.user}</strong>
            </span>
            <Button
              size="sm"
              variant="ghost"
              shortcut={key('i')}
              onClick={signIn}
              disabled={busy || pin.isPending || locked}
            >
              Use another account
            </Button>
          </div>
        ) : (
          <div className={styles.row}>
            <Button variant="primary" shortcut={key('i')} onClick={signIn} disabled={busy || pin.isPending || locked}>
              Sign in with Plex
            </Button>
            <span className="muted">
              {busy && pin.isSuccess
                ? 'Waiting for you to approve dockarr in the Plex window…'
                : 'Opens plex.tv in a new window.'}
            </span>
          </div>
        )}
        {data.error && (
          <Notice tone="err">
            <p>{data.error}</p>
          </Notice>
        )}
        {pin.error && (
          <Notice tone="err">
            <p>{pin.error.message}</p>
          </Notice>
        )}
        {link && (
          <p>
            Your browser blocked the Plex window.{' '}
            <a href={link} target="_blank" rel="noreferrer">
              Open the Plex sign-in
            </a>
            .
          </p>
        )}
      </Stage>

      <Stage title="Choose the Plex server" state={chooseState}>
        {!signedIn ? (
          <p className="muted">After you sign in: one of your servers, or a new one in the stack.</p>
        ) : (
          <>
            {data.here && (
              <Notice tone="warn">
                Plex already runs on this machine, in the container {data.here.name}
                {data.here.project ? ` (compose project ${data.here.project})` : ''}, {data.here.state}. To keep using
                it, pick it below, even if it shows as offline.
                {data.here.clash &&
                  ` A new Plex in the stack can’t start while that container is named ${data.here.name}: remove it yourself, or rename the stack’s container under Plex Media Server’s settings in Stack.`}
              </Notice>
            )}
            <fieldset className={styles.servers} disabled={locked}>
              <legend className="sr-only">Which Plex server should the apps use?</legend>
              <label className={styles.server}>
                <input
                  type="radio"
                  name="plex"
                  value={STACK}
                  checked={choice === STACK}
                  onChange={() => setPicked(STACK)}
                />
                <span className={styles.name}>
                  A new Plex Media Server in the stack
                  {data.choice === STACK && <span className={styles.tag}>in use</span>}
                </span>
                <span className={styles.desc}>
                  Signed in to your account, with TV Shows and Movies libraries for your share. It reads your media but
                  never changes it.
                </span>
              </label>
              {data.servers.map((s) => (
                <label key={s.id} className={styles.server}>
                  <input
                    type="radio"
                    name="plex"
                    value={s.id}
                    checked={choice === s.id}
                    onChange={() => setPicked(s.id)}
                  />
                  <span className={styles.name}>
                    <Led tone={s.online ? 'ok' : 'off'} label={s.online ? 'online' : 'offline'} />
                    {s.name}
                    {s.here && <span className={styles.tag}>this machine</span>}
                    {data.choice === s.id && <span className={styles.tag}>in use</span>}
                  </span>
                  <span className={styles.desc}>
                    Your server, {s.address ? `at ${s.address}:${s.port}` : 'with no address on your network yet'}
                  </span>
                </label>
              ))}
            </fieldset>
          </>
        )}
      </Stage>

      <Stage title="Set up Plex" state={setUpState}>
        <div className={styles.row}>
          <Button
            variant={setUpState === 'current' || (chooseState === 'current' && choice) ? 'primary' : 'default'}
            shortcut={key('d')}
            onClick={setUp}
            disabled={busy || !signedIn || !choice || locked}
          >
            Set up Plex
          </Button>
          <span className="muted">
            {choice === STACK
              ? 'Starts Plex, signs it in and adds the libraries, then connects Tautulli, Sonarr and Radarr.'
              : 'Connects Tautulli, Sonarr and Radarr to your server.'}
          </span>
        </div>
        {children}
      </Stage>
    </>
  )
}
