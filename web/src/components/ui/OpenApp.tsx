import type { AppRoute } from '../../api/stack'
import { appUrl } from '../../lib/appUrl'
import { Icon, type IconName } from './Icon'
import { Tooltip } from './Tooltip'
import styles from './OpenApp.module.css'

/**
 * Icon links that open an app's web UI in a new tab: at its port on this
 * server, at its HTTPS name on your network, and at its public address
 * through the tunnel. Each is shown only when the app has it.
 */
export function OpenApp({
  name,
  port,
  routes = [],
  className,
}: {
  name: string
  port?: string
  routes?: AppRoute[]
  className?: string
}) {
  const lan = routes.find((r) => !r.public)
  const pub = routes.find((r) => r.public)
  const links: { url: string; icon: IconName; tip: string }[] = [
    ...(port ? [{ url: appUrl(port), icon: 'external' as const, tip: `Open ${name} at its port on this server` }] : []),
    ...(lan ? [{ url: lan.url, icon: 'lock' as const, tip: `Open ${name} at ${host(lan.url)} (your network)` }] : []),
    ...(pub ? [{ url: pub.url, icon: 'globe' as const, tip: `Open ${name}'s public address, ${host(pub.url)}` }] : []),
  ]
  if (links.length === 0) return null
  return (
    <span className={className ? `${styles.links} ${className}` : styles.links}>
      {links.map((l) => (
        <Tooltip key={l.url} content={l.tip}>
          <a className={styles.open} href={l.url} target="_blank" rel="noreferrer" aria-label={l.tip}>
            <Icon name={l.icon} size={14} />
          </a>
        </Tooltip>
      ))}
    </span>
  )
}

const host = (url: string) => url.replace(/^https?:\/\//, '')
