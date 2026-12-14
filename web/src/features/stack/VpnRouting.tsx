import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { usePlan, useSaveService, type ServiceView, type StackView } from '../../api/stack'
import { Notice } from '../../components/ui/Notice'
import { Switch } from '../../components/ui/Switch'
import { ConfirmOff, OffWarning } from './SettingsForm'
import { vpnSetting, warnsOff } from './settings'
import { useRole } from '../../api/useRole'
import { Locked } from '../../components/ui/Locked'
import styles from './VpnRouting.module.css'

/**
 * Which apps go through the VPN: a switch for each one that's turned on,
 * saved at once. Taking qBittorrent off the VPN asks first, and warns while
 * it's off. A change takes effect when the app is applied.
 */
export function VpnRouting({ stack }: { stack: StackView }) {
  const save = useSaveService()
  const { data: plan } = usePlan()
  const [confirm, setConfirm] = useState<ServiceView | null>(null)
  const { canAdmin } = useRole()
  const apps = stack.services.filter((s) => s.enabled && vpnSetting(s))
  const set = (svc: ServiceView, on: boolean) => save.mutate({ id: svc.id, values: { vpn: String(on) } })

  if (apps.length === 0) return <p className="muted">Turn on qBittorrent or SABnzbd to route it through the VPN.</p>
  return (
    <Locked locked={!canAdmin}>
      <div className={styles.routing}>
        {apps.map((svc) => {
          const s = vpnSetting(svc)!
          const pending = plan?.changes.some((c) => c.service === svc.id)
          return (
            <div key={svc.id} className={styles.app}>
              <Switch
                label={`${svc.name} through the VPN`}
                checked={s.value === 'true'}
                disabled={save.isPending}
                onChange={(e) => (e.target.checked || !s.confirmOff ? set(svc, e.target.checked) : setConfirm(svc))}
              />
              {s.help && <p className={styles.help}>{s.help}</p>}
              {warnsOff(s) && <OffWarning s={s} />}
              {pending && (
                <p className={styles.help}>
                  {svc.name} has a change to apply. It takes effect when {svc.name} is applied, on the{' '}
                  <Link to="/stack" search={{ cat: svc.category }}>
                    Stack page
                  </Link>{' '}
                  or its own page; that restarts it.
                </p>
              )}
            </div>
          )
        })}
        {save.error && (
          <Notice tone="err">
            <p>{save.error.message}</p>
          </Notice>
        )}
        <ConfirmOff
          setting={confirm ? vpnSetting(confirm)! : null}
          title={confirm ? `Take ${confirm.name} off the VPN?` : ''}
          onConfirm={() => confirm && set(confirm, false)}
          onClose={() => setConfirm(null)}
        />
      </div>
    </Locked>
  )
}
