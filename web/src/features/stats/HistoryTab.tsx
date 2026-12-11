import { useEffect, useState } from 'react'
import {
  historyPageSize,
  plexImage,
  usePlexHistory,
  usePlexUsers,
  type HistoryFilter,
  type Play,
  type StatsRange,
} from '../../api/plexStats'
import { Badge } from '../../components/ui/Badge'
import { Select } from '../../components/ui/Field'
import { Kbd } from '../../components/ui/Kbd'
import { Notice } from '../../components/ui/Notice'
import { Pager } from '../../components/ui/Pager'
import { Panel } from '../../components/ui/Panel'
import { Progress } from '../../components/ui/Progress'
import { Segmented } from '../../components/ui/Segmented'
import table from '../../components/ui/Table.module.css'
import fields from '../../components/ui/Field.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatCount, formatDuration } from '../../lib/format'
import { MediaButton, MediaEye } from '../media/MediaButton'
import { Poster } from './Poster'
import styles from './StatsPage.module.css'

const types: { value: HistoryFilter['type']; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'movie', label: 'Movies' },
  { value: 'episode', label: 'TV' },
  { value: 'track', label: 'Music' },
  { value: 'live', label: 'Live TV' },
]

const decisions: Record<string, string> = {
  'direct play': 'Direct play',
  copy: 'Direct stream',
  transcode: 'Transcode',
}

/** A play's title: a show's name with the episode, else its own. */
function title(p: Play) {
  if (p.media_type === 'episode')
    return { main: p.grandparent_title, sub: `S${p.parent_media_index}·E${p.media_index} · ${p.title}` }
  if (p.media_type === 'track') return { main: p.title, sub: `${p.grandparent_title} · ${p.parent_title}` }
  return { main: p.title, sub: p.year ? String(p.year) : '' }
}

/** A play's poster and title; eye adds the details cue. */
function TitleCell({ p, t, eye = false }: { p: Play; t: ReturnType<typeof title>; eye?: boolean }) {
  return (
    <>
      <Poster path={p.thumb} title={t.main} width={28} square={p.media_type === 'track'} />
      <span className={styles.titleText}>
        <strong className={styles.ellipsis}>{t.main}</strong>
        <span className={`muted ${styles.ellipsis}`}>{t.sub}</span>
      </span>
      {eye && <MediaEye />}
    </>
  )
}

const when = (unix: number) =>
  new Date(unix * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

/** Every play in the range, newest first, filtered by user, type or text. */
export function HistoryTab({ range }: { range: StatsRange }) {
  const [f, setF] = useState<HistoryFilter>({ user: '', type: '', search: '', page: 0 })
  const [text, setText] = useState('')
  const users = usePlexUsers().data ?? []
  const { data, error, isFetching } = usePlexHistory(range, f)
  const pages = Math.max(1, Math.ceil((data?.total ?? 0) / historyPageSize))
  const set = (p: Partial<HistoryFilter>) => setF((old) => ({ ...old, page: 0, ...p }))

  // Search as the user types, once they pause.
  useEffect(() => {
    const t = window.setTimeout(
      () => setF((old) => (old.search === text ? old : { ...old, search: text, page: 0 })),
      300,
    )
    return () => window.clearTimeout(t)
  }, [text])
  const rangeKey = JSON.stringify(range)
  useEffect(() => setF((old) => (old.page ? { ...old, page: 0 } : old)), [rangeKey]) // a new range starts at page 1

  useHotkeys([
    {
      keys: '/',
      label: 'Search the history',
      group: 'Statistics',
      run: (e) => {
        e.preventDefault()
        document.getElementById('history-search')?.focus()
      },
    },
  ])

  return (
    <Panel title={`History · ${data ? formatCount(data.total) : '…'} plays`}>
      <div className={styles.filters}>
        <div className={styles.filter}>
          <span className="label" aria-hidden="true">
            Type
          </span>
          <Segmented label="Media type" value={f.type} options={types} onChange={(type) => set({ type })} />
        </div>
        <div className={styles.filter}>
          <span className="label" aria-hidden="true">
            User
          </span>
          <Select
            label="User"
            value={f.user}
            options={[
              { value: '', label: 'Everyone' },
              ...users.map((u) => ({ value: String(u.user_id), label: u.friendly_name })),
            ]}
            onChange={(user) => set({ user })}
          />
        </div>
        <label className={`${styles.filter} ${styles.search}`}>
          <span className="label">
            Search <Kbd keys="/" />
          </span>
          <input
            id="history-search"
            className={fields.input}
            type="search"
            value={text}
            placeholder="Title, user or player"
            maxLength={100}
            onChange={(e) => setText(e.target.value)}
          />
        </label>
      </div>

      {error ? (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : data.rows.length === 0 ? (
        <p className="muted">No plays match.</p>
      ) : (
        <div className={styles.scroll} aria-busy={isFetching}>
          <table className={table.table}>
            <thead>
              <tr>
                <th>Title</th>
                <th>User</th>
                <th>Player</th>
                <th>Started</th>
                <th className={table.num}>Watched</th>
                <th className={table.num}>Done</th>
                <th>Stream</th>
              </tr>
            </thead>
            <tbody>
              {data.rows.map((p) => {
                const t = title(p)
                return (
                  <tr key={p.row_id}>
                    <td>
                      {p.rating_key && !p.live ? (
                        <MediaButton
                          item={{ plex: String(p.rating_key) }}
                          preview={{
                            title: t.main,
                            subtitle: t.sub,
                            poster: p.thumb ? plexImage(p.thumb, 112, 168) : undefined,
                          }}
                          className={styles.titleCell}
                        >
                          <TitleCell p={p} t={t} eye />
                        </MediaButton>
                      ) : (
                        <span className={styles.titleCell}>
                          <TitleCell p={p} t={t} />
                        </span>
                      )}
                    </td>
                    <td>{p.friendly_name}</td>
                    <td>
                      {p.player || p.platform}
                      {p.location === 'wan' && (
                        <>
                          {' '}
                          <Badge tone="info">Remote</Badge>
                        </>
                      )}
                    </td>
                    <td>{when(p.started)}</td>
                    <td className={table.num}>{formatDuration(p.play_duration)}</td>
                    <td className={table.num}>
                      <span className={styles.done}>
                        <Progress value={p.percent_complete} className={styles.doneBar} />
                        {p.percent_complete}%
                      </span>
                    </td>
                    <td>
                      <Badge tone={p.transcode_decision === 'transcode' ? 'warn' : 'default'}>
                        {decisions[p.transcode_decision] ?? 'Direct play'}
                      </Badge>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      <Pager page={f.page} pages={pages} onPage={(page) => setF((old) => ({ ...old, page }))} group="Statistics" />
    </Panel>
  )
}
