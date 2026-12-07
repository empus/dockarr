import { Link } from '@tanstack/react-router'
import { useVpnStatus } from '../../api/setup'
import { useStack } from '../../api/stack'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { vpnSetting, warnsOff } from '../stack/settings'
import { VpnFacts, vpnSummary } from '../setup/VpnStatus'
import styles from './OverviewPage.module.css'

/** The VPN downloads go through (when it's on): whether it's up, its exit
 *  IP and forwarded port; and a warning for each app that should use it but
 *  doesn't. */
export function VpnSummary({ vpn }: { vpn: boolean }) {
  const { data, error } = useVpnStatus(vpn)
  const unprotected = (useStack().data?.services ?? []).filter((s) => s.enabled && warnsOff(vpnSetting(s)))
  const warnings = unprotected.map((s) => (
    <p key={s.id} role="alert" className="error">
      {s.name} doesn't use the VPN, so peers see your own IP address.{' '}
      <Link to="/apps/$name" params={{ name: s.id }} search={{ tab: 'settings' }}>
        Route it through the VPN
      </Link>
    </p>
  ))
  if (!vpn || error || !data)
    return (
      (warnings.length > 0 || (vpn && error)) && (
        <section className={styles.wide} aria-label="VPN">
          {vpn && error && (
            <p role="alert" className="error">
              VPN: {error.message}
            </p>
          )}
          {warnings}
        </section>
      )
    )
  const [tone, label] = vpnSummary(data)
  return (
    <>
      <section className={styles.tunnel} aria-label="VPN">
        <LiveStatus card tone={tone} label={`VPN · ${label}`}>
          <VpnFacts v={data} />
          {tone !== 'ok' &&
            (data.container === 'not deployed' ? (
              <Link to="/settings" search={{ step: 'vpn' }}>
                Set it up in Settings → VPN
              </Link>
            ) : (
              <Link to="/apps/$name" params={{ name: 'gluetun' }} search={{ tab: 'settings' }}>
                Test and fix it on gluetun's page
              </Link>
            ))}
        </LiveStatus>
      </section>
      {warnings.length > 0 && <div className={styles.wide}>{warnings}</div>}
    </>
  )
}
