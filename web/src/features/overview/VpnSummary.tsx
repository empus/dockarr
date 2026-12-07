import { Link } from '@tanstack/react-router'
import { useVpnStatus } from '../../api/setup'
import { LiveStatus, Mono } from '../../components/ui/LiveStatus'
import { vpnSummary } from '../setup/VpnStatus'
import styles from './OverviewPage.module.css'

/** The VPN downloads go through: whether it's up, its exit IP and forwarded port. */
export function VpnSummary() {
  const { data, error } = useVpnStatus()
  if (error)
    return (
      <p role="alert" className="error">
        VPN: {error.message}
      </p>
    )
  if (!data) return null
  const [tone, label] = vpnSummary(data)
  return (
    <section className={styles.tunnel} aria-label="VPN">
      <LiveStatus tone={tone} label={`VPN · ${label}`}>
        {data.exitIp && (
          <span>
            exit <Mono>{data.exitIp}</Mono>
            {data.location && ` · ${data.location}`}
          </span>
        )}
        {data.tunnel === 'running' && <span>{data.port ? `port ${data.port}` : 'no forwarded port'}</span>}
        {tone !== 'ok' &&
          (data.container === 'not deployed' ? (
            <Link to="/setup" search={{ step: 'vpn' }}>
              Set it up in Setup → VPN
            </Link>
          ) : (
            <Link to="/apps/$name" params={{ name: 'gluetun' }} search={{ tab: 'settings' }}>
              Test and fix it on gluetun's page
            </Link>
          ))}
      </LiveStatus>
    </section>
  )
}
