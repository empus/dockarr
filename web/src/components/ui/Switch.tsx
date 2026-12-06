import type { InputHTMLAttributes, ReactNode } from 'react'
import styles from './Switch.module.css'

/** On/off toggle: a real checkbox with role="switch", so Space toggles it. */
export function Switch({ label, ...rest }: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> & { label: ReactNode }) {
  return (
    <label className={styles.switch}>
      <input type="checkbox" role="switch" {...rest} />
      <span className={styles.track} aria-hidden="true" />
      <span className={styles.label}>{label}</span>
    </label>
  )
}
