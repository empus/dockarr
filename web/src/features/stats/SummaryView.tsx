import type { Summary } from '../../api/plexStats'
import { Stat } from '../../components/ui/Card'
import table from '../../components/ui/Table.module.css'
import { formatCount, formatDuration, formatPercent } from '../../lib/format'
import { BarList } from './charts/BarList'
import { ChartPanel } from './charts/ChartPanel'
import { HeatmapTable, SeriesTable } from './charts/ChartTables'
import { Heatmap } from './charts/Heatmap'
import { StackedChart } from './charts/StackedChart'
import { formatValue, value, type Metric } from './metric'
import { Avatar } from './Poster'
import { Shelf, shelfIds } from './Shelf'
import styles from './StatsPage.module.css'

const top = 10

/**
 * A range's charts: headline numbers, plays over time, how they were
 * streamed, when people watch, platforms, users and the top titles. With
 * onUser, the users list opens a user's own statistics; without it (a
 * user's own page) the user-only parts are left out.
 */
export function SummaryView({
  summary: s,
  metric,
  onUser,
}: {
  summary: Summary
  metric: Metric
  onUser?: (id: number) => void
}) {
  // Tautulli lists the most transcodes, direct plays… and streams of any
  // kind at once; the last is the highest.
  const peak = [...(s.cards.find((c) => c.stat_id === 'most_concurrent')?.rows ?? [])].sort(
    (a, b) => (b.count ?? 0) - (a.count ?? 0),
  )[0]
  const sorted = <T extends { plays: number; seconds: number }>(list: T[]) =>
    [...list].sort((a, b) => value(b, metric) - value(a, metric)).slice(0, top)
  const shelves = s.cards.filter((c) => shelfIds.includes(c.stat_id) && c.rows?.length)
  const recent = s.cards.find((c) => c.stat_id === 'last_watched')
  const what = metric === 'plays' ? 'Plays' : 'Watch time'

  return (
    <>
      <div className={styles.stats}>
        <Stat label="Plays" value={formatCount(s.totals.plays)} />
        <Stat label="Watch time" value={formatDuration(s.totals.seconds)} />
        {onUser && <Stat label="Users" value={formatCount(s.totals.users)} />}
        <Stat label="Titles" value={formatCount(s.totals.titles)} />
        <Stat
          label="Transcoded"
          value={s.totals.plays ? formatPercent((s.totals.transcodes / s.totals.plays) * 100) : '—'}
        >
          <p className={styles.of}>{formatCount(s.totals.transcodes)} plays</p>
        </Stat>
        {onUser && (
          <Stat label="Most at once" value={peak?.count ?? '—'}>
            {peak?.started && <p className={styles.of}>streams, {peak.started.slice(0, 10)}</p>}
          </Stat>
        )}
      </div>
      {s.partial && (
        <p className="muted">
          There are too many plays to chart them all: the oldest are left out. Pick a shorter range.
        </p>
      )}

      <ChartPanel
        title={`${what} over time · by media type`}
        legend={s.media.series}
        chart={
          <StackedChart chart={s.media} metric={metric} granularity={s.granularity} label={`${what} by media type`} />
        }
        table={() => <SeriesTable chart={s.media} metric={metric} granularity={s.granularity} />}
      />

      <div className={styles.pair}>
        <ChartPanel
          title={`${what} · how they were streamed`}
          legend={s.streams.series}
          chart={
            <StackedChart
              chart={s.streams}
              metric={metric}
              granularity={s.granularity}
              label={`${what} by stream type`}
              height={200}
            />
          }
          table={() => <SeriesTable chart={s.streams} metric={metric} granularity={s.granularity} />}
        />
        <ChartPanel
          title={`${what} · day and hour`}
          chart={<Heatmap data={s.heatmap} metric={metric} />}
          table={() => <HeatmapTable data={s.heatmap} metric={metric} />}
        />
      </div>

      <div className={styles.pair}>
        <ChartPanel
          title={`${what} · platforms`}
          chart={
            <BarList
              label="Platforms"
              items={sorted(s.platforms).map((p) => ({
                key: p.name,
                label: p.name || 'Unknown',
                value: value(p, metric),
                text: formatValue(value(p, metric), metric),
              }))}
            />
          }
          table={() => (
            <table className={table.table}>
              <thead>
                <tr>
                  <th>Platform</th>
                  <th className={table.num}>Plays</th>
                  <th className={table.num}>Watch time</th>
                </tr>
              </thead>
              <tbody>
                {s.platforms.map((p) => (
                  <tr key={p.name}>
                    <td>{p.name || 'Unknown'}</td>
                    <td className={table.num}>{formatCount(p.plays)}</td>
                    <td className={table.num}>{formatDuration(p.seconds)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        />
        {onUser && (
          <ChartPanel
            title={`${what} · top users`}
            chart={
              <BarList
                label="Top users"
                color="var(--series-2)"
                items={sorted(s.users).map((u) => ({
                  key: String(u.id),
                  label: (
                    <>
                      <Avatar src={u.thumb} name={u.name} size={20} />
                      {u.name}
                    </>
                  ),
                  value: value(u, metric),
                  text: formatValue(value(u, metric), metric),
                  note: u.platform,
                  onSelect: () => onUser(u.id),
                }))}
              />
            }
            table={() => (
              <table className={table.table}>
                <thead>
                  <tr>
                    <th>User</th>
                    <th className={table.num}>Plays</th>
                    <th className={table.num}>Watch time</th>
                  </tr>
                </thead>
                <tbody>
                  {s.users.map((u) => (
                    <tr key={u.id}>
                      <td>{u.name}</td>
                      <td className={table.num}>{formatCount(u.plays)}</td>
                      <td className={table.num}>{formatDuration(u.seconds)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          />
        )}
      </div>

      {shelves.map((c) => (
        <Shelf key={c.stat_id} card={c} />
      ))}
      {recent && recent.rows?.length > 0 && <Shelf card={recent} />}
    </>
  )
}
