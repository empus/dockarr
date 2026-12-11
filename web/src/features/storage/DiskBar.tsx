import { diskTone, usedPct, type Space } from '../../api/storage'
import { Progress } from '../../components/ui/Progress'
import { formatPercent, formatSize } from '../../lib/format'
import styles from './StoragePage.module.css'

/** A disk's usage as a bar with its numbers. */
export function DiskBar({ label, disk, warn, full }: { label: string; disk: Space; warn: number; full: number }) {
  const pct = usedPct(disk)
  return (
    <div className={styles.bar}>
      <Progress value={pct} tone={diskTone(pct, warn, full)} label={`${label} used`} />
      <p>
        {formatPercent(pct)} used · {formatSize(disk.free)} free of {formatSize(disk.total)}
      </p>
    </div>
  )
}
