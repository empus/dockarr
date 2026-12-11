import { useState } from 'react'
import { usePlexSummary, usePlexUsers, type StatsRange, type Summary, type UserTally } from '../../api/plexStats'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import table from '../../components/ui/Table.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatAgo, formatCount, formatDuration, formatPercent } from '../../lib/format'
import type { Metric } from './metric'
import { Avatar } from './Poster'
import { SummaryView } from './SummaryView'
import styles from './StatsPage.module.css'

type Column = { key: keyof UserTally | 'share'; label: string; num?: boolean; get: (u: UserTally) => number | string }

const columns: Column[] = [
  { key: 'name', label: 'User', get: (u) => u.name.toLowerCase() },
  { key: 'plays', label: 'Plays', num: true, get: (u) => u.plays },
  { key: 'seconds', label: 'Watch time', num: true, get: (u) => u.seconds },
  { key: 'titles', label: 'Titles', num: true, get: (u) => u.titles },
  { key: 'share', label: 'Transcoded', num: true, get: (u) => (u.plays ? u.transcodes / u.plays : 0) },
  { key: 'platform', label: 'Mostly on', get: (u) => u.platform.toLowerCase() },
  { key: 'lastPlayed', label: 'Last played', num: true, get: (u) => u.lastPlayed },
]

/** The range's users in a sortable table; picking one opens their own statistics. */
export function UsersTab({ summary, onUser }: { summary: Summary; onUser: (id: number) => void }) {
  const [sort, setSort] = useState<{ key: Column['key']; desc: boolean }>({ key: 'plays', desc: true })
  const all = usePlexUsers().data ?? []
  const col = columns.find((c) => c.key === sort.key) ?? columns[1]
  const rows = [...summary.users].sort((a, b) => {
    const x = col.get(a)
    const y = col.get(b)
    return (x < y ? -1 : x > y ? 1 : 0) * (sort.desc ? -1 : 1)
  })
  const idle = all.filter((u) => !summary.users.some((s) => s.id === u.user_id))

  return (
    <Panel title={`Users · ${summary.users.length} watched in this range`}>
      {rows.length === 0 ? (
        <p className="muted">Nobody watched anything in this range.</p>
      ) : (
        <div className={styles.scroll}>
          <table className={table.table}>
            <thead>
              <tr>
                {columns.map((c) => (
                  <th
                    key={c.key}
                    className={c.num ? table.num : undefined}
                    aria-sort={sort.key === c.key ? (sort.desc ? 'descending' : 'ascending') : undefined}
                  >
                    <button
                      type="button"
                      className={styles.sort}
                      onClick={() => setSort({ key: c.key, desc: sort.key === c.key ? !sort.desc : c.num === true })}
                    >
                      {c.label}
                      <span aria-hidden="true">{sort.key === c.key ? (sort.desc ? ' ↓' : ' ↑') : ''}</span>
                    </button>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((u) => (
                <tr key={u.id}>
                  <td>
                    <button type="button" className={styles.rowButton} onClick={() => onUser(u.id)}>
                      <Avatar src={u.thumb} name={u.name} />
                      {u.name}
                    </button>
                  </td>
                  <td className={table.num}>{formatCount(u.plays)}</td>
                  <td className={table.num}>{formatDuration(u.seconds)}</td>
                  <td className={table.num}>{formatCount(u.titles)}</td>
                  <td className={table.num}>{u.plays ? formatPercent((u.transcodes / u.plays) * 100) : '—'}</td>
                  <td>{u.platform || '—'}</td>
                  <td className={table.num}>{formatAgo(u.lastPlayed)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {idle.length > 0 && (
        <p className="muted">Didn't watch in this range: {idle.map((u) => u.friendly_name).join(', ')}.</p>
      )}
    </Panel>
  )
}

/** One user's own statistics for the range, with their all-time totals. */
export function UserView({
  id,
  range,
  metric,
  onBack,
}: {
  id: string
  range: StatsRange
  metric: Metric
  onBack: () => void
}) {
  const { data, error } = usePlexSummary(range, id)
  const user = usePlexUsers().data?.find((u) => String(u.user_id) === id)
  const name = user?.friendly_name ?? data?.users[0]?.name ?? 'User'
  useHotkeys([{ keys: 'b', label: 'Back to all users', group: 'Statistics', run: onBack }])

  return (
    <>
      <div className={styles.userHead}>
        <Button size="sm" variant="ghost" shortcut="b" onClick={onBack}>
          All users
        </Button>
        <Avatar src={user?.user_thumb} name={name} size={44} />
        <div>
          <h2 className={styles.userName}>{name}</h2>
          {user && (
            <p className="muted">
              All time: {formatCount(user.plays)} plays, {formatDuration(user.duration)} · last seen{' '}
              {formatAgo(user.last_seen)}
              {user.player ? ` on ${user.player}` : ''}
            </p>
          )}
        </div>
      </div>
      {error ? (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : (
        <SummaryView summary={data} metric={metric} />
      )}
    </>
  )
}
