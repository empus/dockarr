import type { HTMLAttributes, ReactNode } from 'react'
import styles from './Card.module.css'

/** Filled surface with a hover state. */
export function Card({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={className ? `${styles.card} ${className}` : styles.card} {...rest} />
}

/** Headline number card: label, value with unit, and an optional footer.
 *  meter (0–100) draws a bar along the bottom; tone colours the card when
 *  the value is high. */
export function Stat({
  label,
  value,
  unit,
  meter,
  tone,
  title,
  children,
}: {
  label: string
  value: string | number
  unit?: string
  meter?: number
  tone?: 'warn' | 'err'
  title?: string
  children?: ReactNode
}) {
  return (
    <Card className={tone ? `${styles.stat} ${styles[tone]}` : styles.stat} title={title}>
      <div className="label">{label}</div>
      <div className={styles.value}>
        {value}
        {unit && <span className={styles.unit}>{unit}</span>}
      </div>
      {children}
      {meter != null && (
        <span className={styles.meter} aria-hidden="true">
          <span style={{ width: `${Math.min(100, Math.max(0, meter))}%` }} />
        </span>
      )}
    </Card>
  )
}
