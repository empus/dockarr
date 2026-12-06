import { appUrl } from '../../lib/appUrl'
import { Icon } from './Icon'
import { Tooltip } from './Tooltip'
import styles from './OpenApp.module.css'

/** Icon link that opens an app's own web UI in a new tab. */
export function OpenApp({ name, port, className }: { name: string; port: string; className?: string }) {
  return (
    <Tooltip content={`Open ${name}'s web UI in a new tab`}>
      <a
        className={className ? `${styles.open} ${className}` : styles.open}
        href={appUrl(port)}
        target="_blank"
        rel="noreferrer"
        aria-label={`Open ${name}`}
      >
        <Icon name="external" size={14} />
      </a>
    </Tooltip>
  )
}
