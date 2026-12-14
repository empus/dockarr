import { useTunnel, type TunnelState } from '../../api/setup'
import type { Tone } from '../../components/ui/Led'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Notice } from '../../components/ui/Notice'
import { useRecheckOnChange } from './useRecheckOnChange'

/** The tunnel's state as a light and a few words. */
export function tunnelSummary(t: TunnelState): [Tone, string] {
  switch (t.status) {
    case 'off':
      return ['off', 'Off']
    case 'unset':
      return ['off', 'Needs your domain and token']
    case 'missing':
      return ['warn', 'Not set up yet']
    case 'healthy':
      return ['ok', 'Connected']
    case 'degraded':
      return ['warn', 'Partly connected']
    case 'error':
      return ['err', "Can't read the tunnel"]
    default:
      return ['err', `Not connected (${t.status})`]
  }
}

/**
 * The tunnel's state, live. When it changes while nothing else is running,
 * onChange re-runs the step's checks, so they don't lag behind cloudflared
 * connecting.
 */
export function TunnelStatus({ busy, onChange }: { busy: boolean; onChange: () => void }) {
  const { data, error } = useTunnel()
  useRecheckOnChange(data ? data.status : null, busy, onChange)

  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data?.enabled) return null
  const [tone, label] = tunnelSummary(data)
  return (
    <LiveStatus tone={tone} label={label}>
      {data.status === 'healthy'
        ? data.urls.map((u) => (
            <a key={u} href={u} target="_blank" rel="noreferrer">
              {u.replace('https://', '')}
            </a>
          ))
        : data.detail && <span>{data.detail}</span>}
    </LiveStatus>
  )
}
