import { useEffect, useRef } from 'react'
import { useVpnStatus, type VpnStatus as Status } from '../../api/setup'
import { Led, type Tone } from '../../components/ui/Led'
import styles from './VpnStatus.module.css'

function summary(v: Status): [Tone, string] {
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
  const checked = useRef<string | null>(null)
  const sig = data ? JSON.stringify(data) : null

  useEffect(() => {
    if (!sig) return
    // The first reading, and anything seen during an action (which ends with
    // its own checks), count as checked.
    if (checked.current === null || busy) checked.current = sig
    else if (sig !== checked.current) {
      checked.current = sig
      onChange()
    }
  }, [sig, busy, onChange])

  if (error)
    return (
      <p role="alert" className="error">
        {error.message}
      </p>
    )
  if (!data) return null
  const [tone, label] = summary(data)
  return (
    <div className={styles.status} role="status" aria-live="polite">
      <Led tone={tone} label={label} />
      <strong>{label}</strong>
      {data.exitIp && (
        <span>
          exit <span className={styles.mono}>{data.exitIp}</span>
          {data.location && ` · ${data.location}`}
        </span>
      )}
      {data.tunnel === 'running' && <span>{data.port ? `port ${data.port}` : 'no forwarded port'}</span>}
      {data.server && <span>pinned to {data.server}</span>}
      <span className={styles.live}>live</span>
    </div>
  )
}
