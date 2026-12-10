import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import type { Container } from '../../api/client'
import type { Plan, ServiceView } from '../../api/stack'
import { useSaveService } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Led } from '../../components/ui/Led'
import { ProblemBadge } from '../events/ProblemBadge'
import { OpenApp } from '../../components/ui/OpenApp'
import { Switch } from '../../components/ui/Switch'
import { containerStatus } from '../apps/status'
import { serviceStep } from '../setup/serviceStep'
import { ServiceSettings } from './ServiceSettings'
import { ServiceTools } from './ServiceTools'
import { warnsOff } from './settings'
import { useRole } from '../../api/useRole'
import styles from './ServiceRow.module.css'

type Change = Plan['changes'][number]
type Issue = Plan['issues'][number]

const changeBadge = {
  add: { tone: 'accent', text: 'pending: add' },
  update: { tone: 'info', text: 'pending: update' },
  remove: { tone: 'warn', text: 'pending: remove' },
} as const

/** One catalog service: status, on/off, pending change, settings. */
export function ServiceRow({
  svc,
  container,
  change,
  issues,
  canApply,
  onApply,
}: {
  svc: ServiceView
  container?: Container
  change?: Change
  issues: Issue[]
  canApply: boolean
  onApply: () => void
}) {
  const [open, setOpen] = useState(false)
  const save = useSaveService()
  const { canAdmin } = useRole()
  const status = container ? containerStatus(container) : { tone: 'off' as const, label: 'not deployed' }
  const webPort = svc.webPort && svc.settings.find((s) => s.key === `port_${svc.webPort}`)?.value
  // A protective switch that's off, e.g. qBittorrent without the VPN.
  const offBadge = svc.settings.find((s) => s.offBadge && warnsOff(s))?.offBadge
  const hasSettings = svc.settings.length > 0 || !!svc.notes || (svc.enabled && !!serviceStep[svc.id])

  return (
    <li className={styles.row}>
      <div className={styles.main}>
        <Led tone={status.tone} label={status.label} />
        <div className={styles.text}>
          <div className={styles.name}>
            {container ? (
              <Link to="/apps/$name" params={{ name: container.name }}>
                {svc.name}
              </Link>
            ) : (
              svc.name
            )}
            {change && <Badge tone={changeBadge[change.action].tone}>{changeBadge[change.action].text}</Badge>}
            {svc.enabled && issues.length > 0 && <Badge tone="err">needs setup</Badge>}
            {svc.enabled && offBadge && <Badge tone="err">{offBadge}</Badge>}
            {svc.enabled && <ProblemBadge id={svc.id} />}
          </div>
          <div className={styles.desc}>{svc.description}</div>
          <div className={`mono ${styles.meta}`}>
            {svc.image}
            {svc.network && ` · network via ${svc.network}`} · {status.label}
          </div>
        </div>
        <div className={styles.controls}>
          {change && canAdmin && (
            <Button size="sm" variant="primary" disabled={!canApply || issues.length > 0} onClick={onApply}>
              Apply
            </Button>
          )}
          {container?.state === 'running' && webPort && <OpenApp name={svc.name} port={webPort} />}
          {hasSettings && (
            <Button size="sm" variant="ghost" aria-expanded={open} onClick={() => setOpen(!open)}>
              Settings <Icon name="chevron" size={12} />
            </Button>
          )}
          <Switch
            label={<span className="sr-only">{svc.name} enabled</span>}
            checked={svc.enabled}
            disabled={save.isPending || !canAdmin}
            onChange={(e) => save.mutate({ id: svc.id, enabled: e.target.checked })}
          />
        </div>
      </div>
      {svc.enabled &&
        issues.map((i) => (
          <p key={i.message} className={styles.issue}>
            {i.message}
          </p>
        ))}
      {open && (
        <div className={styles.settings}>
          <ServiceSettings svc={svc} />
          <ServiceTools svc={svc} />
        </div>
      )}
    </li>
  )
}
