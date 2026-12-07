import type { Chart, Tally } from '../../../api/plexStats'
import table from '../../../components/ui/Table.module.css'
import { formatValue, periodLabel, value, type Metric } from '../metric'
import { hourLabel, weekdays } from './Heatmap'

/** A stacked chart's numbers: a row per period, newest first. */
export function SeriesTable({ chart, metric, granularity }: { chart: Chart; metric: Metric; granularity: string }) {
  const rows = chart.categories.map((c, i) => ({
    c,
    values: chart.series.map((s) => value(s.values[i], metric)),
  }))
  return (
    <table className={table.table}>
      <thead>
        <tr>
          <th>Period</th>
          {chart.series.map((s) => (
            <th key={s.key} className={table.num}>
              {s.label}
            </th>
          ))}
          {chart.series.length > 1 && <th className={table.num}>Total</th>}
        </tr>
      </thead>
      <tbody>
        {rows.reverse().map((r) => (
          <tr key={r.c}>
            <td>{periodLabel(r.c, granularity, true)}</td>
            {r.values.map((v, i) => (
              <td key={chart.series[i].key} className={table.num}>
                {formatValue(v, metric)}
              </td>
            ))}
            {chart.series.length > 1 && (
              <td className={table.num}>
                {formatValue(
                  r.values.reduce((a, b) => a + b, 0),
                  metric,
                )}
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

/** The heatmap's numbers: a row per hour, a column per weekday. */
export function HeatmapTable({ data, metric }: { data: Tally[][]; metric: Metric }) {
  return (
    <table className={table.table}>
      <thead>
        <tr>
          <th>Hour</th>
          {weekdays.map((w) => (
            <th key={w.index} className={table.num}>
              {w.short}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {Array.from({ length: 24 }, (_, h) => (
          <tr key={h}>
            <td>{hourLabel(h)}</td>
            {weekdays.map((w) => (
              <td key={w.index} className={table.num}>
                {formatValue(value(data[w.index][h], metric), metric)}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
