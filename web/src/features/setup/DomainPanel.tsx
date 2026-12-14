import { useState, type ReactNode } from 'react'
import type { SetupInput, SetupStep } from '../../api/setup'
import { useSaveService, type StackView } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { Stage, stageStates } from '../../components/ui/Stages'
import { Switch } from '../../components/ui/Switch'
import { useHotkeys } from '../../lib/hotkeys'
import { SettingsForm } from '../stack/SettingsForm'
import { DomainRecords } from './DomainRecords'
import { TunnelStatus } from './TunnelStatus'
import { useRole } from '../../api/useRole'
import { Locked } from '../../components/ui/Locked'
import styles from './SettingsPage.module.css'

const TUNNEL = 'cloudflared'

/**
 * The Domain step's stages after the domain and token: the apps' names on
 * the LAN, then (optionally) publishing Seerr through a Cloudflare tunnel,
 * then the checks (children). ready says the domain and token are in, so
 * these stages can start.
 */
export function DomainPanel({
  stack,
  step,
  ready,
  done,
  busy,
  onRun,
  onChange,
  children,
}: {
  stack: StackView
  step: SetupStep
  ready: boolean
  /** The step's checks pass. */
  done: boolean
  busy: boolean
  onRun: (action: string, input?: SetupInput) => void
  /** Re-runs the checks after a change. */
  onChange: () => void
  children: ReactNode
}) {
  const saveService = useSaveService()
  const { canAdmin } = useRole()
  const [toggling, setToggling] = useState<boolean | null>(null)
  const svc = (id: string) => stack.services.find((s) => s.id === id)
  const seerr = svc('seerr')
  const tunnelOn = toggling ?? !!svc(TUNNEL)?.enabled
  const check = (id: string) => step.checks.find((c) => c.id === id)
  const failed = (id: string) => check(id)?.status === 'fail'
  const stopping = !tunnelOn && failed('tunnel') // off, but cloudflared still publishes

  const namesDone = !!check('dns') && !failed('dns') && !failed('https')
  const publicDone = tunnelOn ? check('tunnel')?.status === 'ok' && !failed('public') : !stopping
  const states = ready ? stageStates([namesDone, publicDone, done]) : (['todo', 'todo', 'todo'] as const)

  const names = seerr?.settings.filter((s) => s.key === 'subdomain' || s.key === 'aliases') ?? []
  const tunnelName = svc(TUNNEL)?.settings.filter((s) => s.key === 'tunnel_name') ?? []
  const lanIP = stack.global.find((s) => s.key === 'lan_ip')?.value
  const saved = () => onChange()
  const failedSave = () => {} // the form shows the mutation's error

  const toggle = (on: boolean) => {
    setToggling(on)
    saveService
      .mutateAsync({ id: TUNNEL, enabled: on })
      .then(saved, failedSave)
      .finally(() => setToggling(null))
  }
  const setUpNames = () => onRun('connect')
  const setUpPublic = () => onRun('tunnel')

  useHotkeys(
    canAdmin
      ? [
          { keys: 'd', label: 'Set up names', group: 'Settings', run: () => !busy && ready && setUpNames() },
          ...(tunnelOn || stopping
            ? [
                {
                  keys: 'p',
                  label: stopping ? 'Stop public access' : 'Set up public access',
                  group: 'Settings',
                  run: () => !busy && ready && setUpPublic(),
                },
              ]
            : []),
        ]
      : [],
  )

  return (
    <>
      <Locked locked={!canAdmin}>
        <Stage title="Names on your network" state={states[0]}>
          <p className={styles.note}>
            Each app gets a name like <strong>sonarr.{stack.global.find((s) => s.key === 'domain')?.value}</strong>,
            pointing to this server{lanIP ? ` (${lanIP})` : ''}. Traefik serves them over HTTPS with a Let's Encrypt
            certificate. They work only on your network.
          </p>
          <div className={styles.row}>
            <Button
              variant={states[0] === 'current' ? 'primary' : 'default'}
              shortcut="d"
              onClick={setUpNames}
              disabled={busy || !ready}
            >
              Set up names
            </Button>
            {!lanIP && <span className="muted">Finds this server's LAN address.</span>}
          </div>
          <DomainRecords
            public={false}
            action="connect"
            keys={canAdmin ? 'r' : undefined}
            busy={busy}
            stamp={step.checkedAt}
            onRun={onRun}
          />
        </Stage>

        <Stage
          title={
            <>
              Public access to Seerr <span className={styles.optional}>optional</span>
            </>
          }
          state={states[1]}
        >
          <Switch
            label="Publish Seerr on the internet"
            checked={tunnelOn}
            aria-busy={toggling !== null}
            disabled={toggling !== null || (!tunnelOn && !seerr?.enabled)}
            onChange={(e) => toggle(e.target.checked)}
          />
          <p className={styles.note}>
            Your Plex users can then request shows and movies from anywhere, through a Cloudflare tunnel: no ports are
            opened on your router, and dockarr and the other apps stay private. This needs the Argo Tunnel (Legacy) →
            Edit permission on your token.
          </p>
          {!seerr?.enabled && <p className="muted">Turn on Seerr in the Services step to publish it.</p>}
          {saveService.error && (
            <Notice tone="err">
              <p>{saveService.error.message}</p>
            </Notice>
          )}
          {tunnelOn && seerr?.enabled && (
            <>
              <SettingsForm
                settings={names}
                saving={saveService.isPending}
                onSave={(values) => saveService.mutateAsync({ id: 'seerr', values }).then(saved, failedSave)}
              />
              <SettingsForm
                settings={tunnelName}
                saving={saveService.isPending}
                onSave={(values) => saveService.mutateAsync({ id: TUNNEL, values }).then(saved, failedSave)}
              />
              <div className={styles.row}>
                <Button
                  variant={states[1] === 'current' ? 'primary' : 'default'}
                  shortcut="p"
                  onClick={setUpPublic}
                  disabled={busy || !ready}
                >
                  Set up public access
                </Button>
                <span className="muted">Creates the tunnel, points Seerr's names at it and starts cloudflared.</span>
              </div>
              <TunnelStatus busy={busy} onChange={onChange} />
              <DomainRecords public action="tunnel" busy={busy} stamp={step.checkedAt} onRun={onRun} />
            </>
          )}
          {stopping && (
            <div className={styles.row}>
              <Button
                variant={states[1] === 'current' ? 'primary' : 'default'}
                shortcut="p"
                onClick={setUpPublic}
                disabled={busy}
              >
                Stop public access
              </Button>
              <span className="muted">
                cloudflared still publishes Seerr. This stops it and points Seerr's names back at this server.
              </span>
            </div>
          )}
        </Stage>
      </Locked>

      <Stage title="Check" state={states[2]}>
        {children}
      </Stage>
    </>
  )
}
