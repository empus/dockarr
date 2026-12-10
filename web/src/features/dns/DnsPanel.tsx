import { useTunnel } from '../../api/setup'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { useHotkeys } from '../../lib/hotkeys'
import { DomainRecords } from '../setup/DomainRecords'
import { TunnelStatus } from '../setup/TunnelStatus'
import { useStepAction } from '../setup/useStepAction'
import { summarize, useDnsChanges, type DnsChange } from './useDnsChanges'
import { useRole } from '../../api/useRole'
import styles from './DnsPanel.module.css'

const tones = { add: 'accent', update: 'info', remove: 'warn', route: 'info' } as const

/** DNS changes as a list, each with what it does. */
export function DnsChangeList({ changes }: { changes: DnsChange[] }) {
  return (
    <ul className={styles.changes}>
      {changes.map((c) => (
        <li key={c.key}>
          <Badge tone={tones[c.action]}>{c.action}</Badge>
          <span className={styles.name}>{c.name}</span>
          <span className={styles.detail}>{c.detail}</span>
        </li>
      ))}
    </ul>
  )
}

/**
 * The apps' names in Cloudflare, for every app or one (its service ID):
 * what's out of step with a Sync DNS button, the records, and (with tunnel)
 * the tunnel's status. Syncing changes only records dockarr created, apart
 * from names you select to replace, and restarts nothing. With hotkeys, y
 * syncs. Without records, only what's out of step shows (the Stack page's
 * notice). In a panel with title. Shows nothing until the domain and token
 * are in.
 */
export function DnsPanel({
  app,
  title,
  tunnel,
  hotkeys,
  records = true,
}: {
  app?: string
  title?: string
  tunnel?: boolean
  hotkeys?: boolean
  records?: boolean
}) {
  const step = useStepAction()
  const { changes, ready } = useDnsChanges(app)
  const { canAdmin } = useRole()
  const checkedAt = step.steps.find((s) => s.id === 'domain')?.checkedAt
  const { data: t } = useTunnel(!!tunnel)
  // Public access is on but the tunnel isn't created or cloudflared isn't
  // connected: setting it up creates the tunnel, routes it and starts
  // cloudflared.
  const setUpTunnel = !!tunnel && !!t?.enabled && ['missing', 'inactive', 'down'].includes(t.status)
  const sync = () => step.run('domain', 'sync')
  useHotkeys(
    hotkeys && canAdmin && changes.length > 0
      ? [{ keys: 'y', label: 'Sync DNS to Cloudflare', group: 'Stack', run: () => !step.busy && sync() }]
      : [],
  )

  if (!ready || (!records && changes.length === 0)) return null
  const body = (
    <div className={styles.dns}>
      {changes.length > 0 && (
        <Notice
          action={
            canAdmin && (
              <Button variant="primary" shortcut={hotkeys ? 'y' : undefined} onClick={sync} disabled={step.busy}>
                Sync DNS
              </Button>
            )
          }
        >
          <p>
            Cloudflare's DNS is behind the apps' names: {summarize(changes)}. Syncing changes only records dockarr
            created, and restarts nothing.
          </p>
          <DnsChangeList changes={changes} />
        </Notice>
      )}
      {/* No checks show here, so a change in the tunnel's status needn't re-run them. */}
      {tunnel && <TunnelStatus busy={step.busy} onChange={() => {}} />}
      {setUpTunnel && canAdmin && (
        <div className={styles.row}>
          <Button
            variant={changes.length ? 'default' : 'primary'}
            onClick={() => step.run('domain', 'tunnel')}
            disabled={step.busy}
          >
            Set up public access
          </Button>
          <span className="muted">
            Creates the tunnel if needed, points the public names at it and starts cloudflared.
          </span>
        </div>
      )}
      {records && (
        <DomainRecords
          app={app}
          action="sync"
          busy={step.busy}
          stamp={checkedAt}
          onRun={(a, i) => step.run('domain', a, i)}
        />
      )}
      {step.error && (
        <p role="alert" className="error">
          {step.error.message}
        </p>
      )}
      {step.dialog}
    </div>
  )
  return title ? <Panel title={title}>{body}</Panel> : body
}
