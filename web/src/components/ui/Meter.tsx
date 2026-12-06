import { Sparkline } from './Sparkline'
import styles from './Meter.module.css'

/** A labelled value with its recent history, e.g. CPU or memory. */
export function Meter({
  label,
  value,
  history,
  color,
  height = 22,
  min,
}: {
  label: string
  value: string
  history: number[]
  color: string
  height?: number
  min?: number
}) {
  return (
    <div className={styles.meter}>
      <div className={styles.row}>
        <span className={styles.label}>{label}</span>
        <span className={styles.value}>{value}</span>
      </div>
      <Sparkline values={history} color={color} height={height} min={min} />
    </div>
  )
}
