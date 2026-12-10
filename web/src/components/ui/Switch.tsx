import type { InputHTMLAttributes, ReactNode } from 'react'
import styles from './Switch.module.css'

/** On/off toggle: a real checkbox with role="switch", so Space toggles it.
 *  help adds a quieter line under the label. */
export function Switch({
  label,
  help,
  ...rest
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> & { label: ReactNode; help?: ReactNode }) {
  return (
    <label className={help ? `${styles.switch} ${styles.withHelp}` : styles.switch}>
      <input type="checkbox" role="switch" {...rest} />
      <span className={styles.track} aria-hidden="true" />
      <span className={styles.label}>
        {label}
        {help && <span className={styles.help}>{help}</span>}
      </span>
    </label>
  )
}
