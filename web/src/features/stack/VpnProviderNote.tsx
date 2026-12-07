import type { StackView } from '../../api/stack'
import { buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import styles from './VpnProviderNote.module.css'

const forwarding = {
  native: 'Port forwarding: automatic, so peers can connect in to qBittorrent.',
  manual:
    'Port forwarding: reserve a port in your account and enter it as the forwarded port, so peers can connect in.',
  none: 'No port forwarding: torrents still download, with fewer peers.',
}

/** What the chosen VPN provider needs: where to get its login, how it
 *  forwards ports, and whether it supports the chosen connection. */
export function VpnProviderNote({
  providers,
  values,
}: {
  providers?: StackView['vpnProviders']
  values: Record<string, string>
}) {
  const p = providers?.find((x) => x.id === values.vpn_provider)
  if (!p) return null
  const kind = values.vpn_type ?? ''
  const names: Record<string, string> = { wireguard: 'WireGuard', openvpn: 'OpenVPN' }
  return (
    <div className={styles.note}>
      {!p.types.includes(kind) && (
        <p role="alert" className="error">
          {p.name} connects over {p.types.map((t) => names[t] ?? t).join(' or ')} only here; choose that connection.
        </p>
      )}
      {p.help && <p>{p.help}</p>}
      <p className="muted">{forwarding[p.portForwarding as keyof typeof forwarding]}</p>
      {p.url && (
        <a className={buttonClass('default', 'sm')} href={p.url} target="_blank" rel="noreferrer">
          Your {p.name} account <Icon name="external" size={14} />
        </a>
      )}
    </div>
  )
}
