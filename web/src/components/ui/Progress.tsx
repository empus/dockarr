import styles from './Progress.module.css'

/** A thin progress bar. value is 0–100. Pass label to announce it as a
 *  progressbar; without one it's decoration beside a visible number. */
export function Progress({
  value,
  label,
  tone = 'accent',
  className,
}: {
  value: number
  label?: string
  tone?: 'accent' | 'ok' | 'warn' | 'err' | 'muted'
  className?: string
}) {
  const v = Math.min(100, Math.max(0, value))
  return (
    <span
      className={className ? `${styles.bar} ${className}` : styles.bar}
      {...(label
        ? {
            role: 'progressbar',
            'aria-label': label,
            'aria-valuenow': Math.round(v),
            'aria-valuemin': 0,
            'aria-valuemax': 100,
          }
        : { 'aria-hidden': true })}
    >
      <span className={styles[tone]} style={{ width: `${v}%` }} />
    </span>
  )
}
