import { useVpnStatus, type VpnStatus as Status } from '../../api/setup'
import type { Tone } from '../../components/ui/Led'
import { LiveStatus, Mono } from '../../components/ui/LiveStatus'
import { Notice } from '../../components/ui/Notice'
import { useRecheckOnChange } from './useRecheckOnChange'

/** gluetun's state as a light and a few words. */
export function vpnSummary(v: Status): [Tone, string] {
  if (v.container === 'not deployed') return ['off', 'Not deployed']
  if (!v.container.startsWith('running')) return ['err', `gluetun is ${v.container}`]
  if (v.tunnel !== 'running') return ['err', `Tunnel ${v.tunnel || 'not answering'}`]
  if (!v.exitIp) return ['warn', 'Connecting…']
  return [v.port || v.forwarding !== 'native' ? 'ok' : 'warn', 'Connected']
}

/** The VPN's connection, exit IP, forwarded port and pinned server, as LiveStatus items. */
export function VpnFacts({ v }: { v: Status }) {
  const port = v.port
    ? `port ${v.port}`
    : v.forwarding === 'none'
      ? 'no port forwarding'
      : v.forwarding === 'manual'
        ? 'no forwarded port set'
        : 'no forwarded port'
  return (
    <>
      {v.provider && v.tunnel === 'running' && <span>{v.provider}</span>}
      {v.exitIp && (
        <span>
          exit <Mono>{v.exitIp}</Mono>
          {v.location && ` · ${v.location}`}
        </span>
      )}
      {v.tunnel === 'running' && <span>{port}</span>}
      {v.server && <span>pinned to {v.server}</span>}
    </>
  )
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
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data) return null
  const [tone, label] = vpnSummary(data)
  return (
    <LiveStatus tone={tone} label={label}>
      <VpnFacts v={data} />
    </LiveStatus>
  )
}
