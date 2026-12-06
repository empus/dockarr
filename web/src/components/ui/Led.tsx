import styles from './Led.module.css'

export type Tone = 'ok' | 'warn' | 'err' | 'off' | 'info'

/** Status light. `label` is announced to screen readers. */
export function Led({ tone, label }: { tone: Tone; label: string }) {
  return <span className={`${styles.led} ${styles[tone]}`} role="img" aria-label={label} title={label} />
}
