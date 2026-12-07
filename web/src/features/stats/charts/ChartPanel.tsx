import { useState, type ReactNode } from 'react'
import { Icon } from '../../../components/ui/Icon'
import { Panel } from '../../../components/ui/Panel'
import { seriesColor } from '../metric'
import styles from './charts.module.css'

/**
 * A chart in a panel, with its legend and a switch to the same numbers as
 * a table.
 */
export function ChartPanel({
  title,
  legend,
  chart,
  table,
  className,
}: {
  title: ReactNode
  legend?: { key: string; label: string }[]
  chart: ReactNode
  table: () => ReactNode
  className?: string
}) {
  const [asTable, setAsTable] = useState(false)
  return (
    <Panel title={title} className={className}>
      <div className={styles.head}>
        {legend && legend.length > 1 ? (
          <ul className={styles.legend} aria-label="Legend">
            {legend.map((l) => (
              <li key={l.key}>
                <span className={styles.swatch} style={{ background: seriesColor(l.key) }} />
                {l.label}
              </li>
            ))}
          </ul>
        ) : (
          <span />
        )}
        <button
          type="button"
          className={styles.toggle}
          aria-pressed={asTable}
          onClick={() => setAsTable((t) => !t)}
          title={asTable ? 'Show as a chart' : 'Show as a table'}
        >
          <Icon name={asTable ? 'chart' : 'table'} size={14} />
          {asTable ? 'Chart' : 'Table'}
        </button>
      </div>
      {asTable ? <div className={styles.tableWrap}>{table()}</div> : chart}
    </Panel>
  )
}
