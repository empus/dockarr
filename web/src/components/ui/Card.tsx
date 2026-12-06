import type { HTMLAttributes, ReactNode } from 'react'
import styles from './Card.module.css'

/** Filled surface with a hover state. */
export function Card({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div className={className ? `${styles.card} ${className}` : styles.card} {...rest} />
}

/** Headline number card: label, value with unit, and an optional footer. */
export function Stat({
  label,
  value,
  unit,
  children,
}: {
  label: string
  value: string | number
  unit?: string
  children?: ReactNode
}) {
  return (
    <Card>
      <div className="label">{label}</div>
      <div className={styles.value}>
        {value}
        {unit && <span className={styles.unit}>{unit}</span>}
      </div>
      {children}
    </Card>
  )
}
