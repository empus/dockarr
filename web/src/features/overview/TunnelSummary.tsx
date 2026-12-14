import { Link } from '@tanstack/react-router'
import { useTunnel } from '../../api/setup'
import { LiveStatus } from '../../components/ui/LiveStatus'
import { Notice } from '../../components/ui/Notice'
import { tunnelSummary } from '../setup/TunnelStatus'
import styles from './OverviewPage.module.css'

/** Public access through the Cloudflare tunnel: whether it's connected and what it publishes. */
export function TunnelSummary() {
  const { data, error } = useTunnel()
  if (error)
    return (
      <Notice tone="err">
        <p>Public access: {error.message}</p>
      </Notice>
    )
  if (!data?.enabled) return null
  const [tone, label] = tunnelSummary(data)
  return (
    <section className={styles.tunnel} aria-label="Public access">
      <LiveStatus card tone={tone} label={`Public access · ${label}`}>
        {data.urls.map((u) => (
          <a key={u} href={u} target="_blank" rel="noreferrer">
            {u.replace('https://', '')}
          </a>
        ))}
        {tone !== 'ok' && (
          <Link to="/settings" search={{ step: 'domain' }}>
            Set it up in Settings → Domain
          </Link>
        )}
      </LiveStatus>
    </section>
  )
}
