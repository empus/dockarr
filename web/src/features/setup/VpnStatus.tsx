import { useVpnStatus, type VpnStatus as Status } from '../../api/setup'
import type { Tone } from '../../components/ui/Led'
import { LiveStatus, Mono } from '../../components/ui/LiveStatus'
import { useRecheckOnChange } from './useRecheckOnChange'

/** gluetun's state as a light and a few words. */
export function vpnSummary(v: Status): [Tone, string] {
  if (v.container === 'not deployed') return ['off', 'Not deployed']
  if (!v.container.startsWith('running')) return ['err', `gluetun is ${v.container}`]
  if (v.tunnel !== 'running') return ['err', `Tunnel ${v.tunnel || 'not answering'}`]
  if (!v.exitIp) return ['warn', 'Connecting…']
  return [v.port ? 'ok' : 'warn', 'Connected']
}

/**
 * gluetun's state, live. When it changes while nothing else is running,
 * onChange re-runs the step's checks.
 */
export function VpnStatus({ busy, onChange }: { busy: boolean; onChange: () => void }) {
  const { data, error } = useVpnStatus()
  useRecheckOnChange(data ? JSON.stringify(data) : null, busy, onChange)

  if (error)
    return (
      <p role="alert" className="error">
        {error.message}
      </p>
    )
  if (!data) return null
  const [tone, label] = vpnSummary(data)
  return (
    <LiveStatus tone={tone} label={label}>
      {data.exitIp && (
        <span>
          exit <Mono>{data.exitIp}</Mono>
          {data.location && ` · ${data.location}`}
        </span>
      )}
      {data.tunnel === 'running' && <span>{data.port ? `port ${data.port}` : 'no forwarded port'}</span>}
      {data.server && <span>pinned to {data.server}</span>}
    </LiveStatus>
  )
}
