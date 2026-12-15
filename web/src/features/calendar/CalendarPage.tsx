import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useCalendar, useDownloadApps, type Arr, type CalendarItem } from '../../api/downloads'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Segmented } from '../../components/ui/Segmented'
import { useHotkeys } from '../../lib/hotkeys'
import { createPref } from '../../lib/prefs'
import { NotRunning } from '../apps/NotRunning'
import { notRunning, useAppStates } from '../apps/useAppStates'
import { MediaTitle } from '../downloads/MediaTitle'
import { Thumb } from '../downloads/Thumb'
import styles from './CalendarPage.module.css'
import { addDays, dayKey, detailOf, monday, monthGrid } from './days'
import { MonthGrid } from './MonthGrid'

type Show = 'all' | Arr

const shows: { value: Show; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'sonarr', label: 'TV' },
  { value: 'radarr', label: 'Films' },
]

type View = 'week' | 'month'

const views: { value: View; label: string }[] = [
  { value: 'week', label: 'Week' },
  { value: 'month', label: 'Month' },
]

const viewPref = createPref<View>('dockarr.calendar', 'week', ['week', 'month'])

/** What Sonarr and Radarr expect, a week or a month at a time: episodes airing and films released, day by day. */
export function CalendarPage() {
  const apps = useDownloadApps()
  const down = notRunning(useAppStates(apps.arrs))
  const [view, setView] = viewPref.use()
  const [at, setAt] = useState(() => new Date())
  const [show, setShow] = useState<Show>('all')
  const week = monday(at)
  const days = Array.from({ length: 7 }, (_, i) => addDays(week, i))
  const grid = monthGrid(at)
  const [start, end] = view === 'week' ? [week, addDays(week, 7)] : [grid.start, addDays(grid.start, grid.weeks * 7)]
  const { data, error, isFetching } = useCalendar(start, end, apps.arrs.length > 0 && down.length === 0)
  const unit = view === 'week' ? 'week' : 'month'
  const move = (n: number) =>
    setAt((d) => (view === 'week' ? addDays(d, n * 7) : new Date(d.getFullYear(), d.getMonth() + n, 1)))
  const now = () => setAt(new Date())
  useHotkeys([
    { keys: 'p', label: `Previous ${unit}`, group: 'Calendar', run: () => move(-1) },
    { keys: 'n', label: `Next ${unit}`, group: 'Calendar', run: () => move(1) },
    { keys: 't', label: `This ${unit}`, group: 'Calendar', run: now },
    { keys: 'w', label: 'Week view', group: 'Calendar', run: () => setView('week') },
    { keys: 'm', label: 'Month view', group: 'Calendar', run: () => setView('month') },
  ])

  if (apps.loaded && apps.arrs.length === 0)
    return (
      <>
        <PageHeader title="Calendar" />
        <p className="muted">
          The calendar comes from Sonarr and Radarr, which are turned off. Turn them on in{' '}
          <Link to="/settings" search={{ step: 'services' }}>
            Settings → Services
          </Link>
          .
        </p>
      </>
    )

  const items = (data ?? []).filter((it) => show === 'all' || it.app === show)
  const today = dayKey(new Date())
  const range =
    view === 'month'
      ? at.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })
      : `${days[0].toLocaleDateString(undefined, { day: 'numeric', month: 'short' })} – ${days[6].toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })}`
  return (
    <>
      <PageHeader eyebrow={apps.arrs.map((a) => (a === 'sonarr' ? 'Sonarr' : 'Radarr')).join(' · ')} title="Calendar" />
      <div className={styles.controls}>
        <Button tip={`Previous ${unit}`} shortcut="p" aria-label={`Previous ${unit}`} onClick={() => move(-1)}>
          ‹
        </Button>
        <Button shortcut="t" onClick={now}>
          This {unit}
        </Button>
        <Button tip={`Next ${unit}`} shortcut="n" aria-label={`Next ${unit}`} onClick={() => move(1)}>
          ›
        </Button>
        <h2 className={styles.range} aria-live="polite">
          {range}
        </h2>
        <Segmented label="View (w, m)" value={view} options={views} onChange={setView} />
        {apps.arrs.length > 1 && <Segmented label="Show" value={show} options={shows} onChange={setShow} />}
      </div>
      <NotRunning apps={down} />
      {error && (
        <p role="alert" className="error">
          {error.message}
        </p>
      )}
      {view === 'month' ? (
        <>
          <MonthGrid start={grid.start} weeks={grid.weeks} month={at.getMonth()} items={items} loaded={!isFetching} />
          {data && items.length === 0 && <p className={`muted ${styles.empty}`}>Nothing this month.</p>}
        </>
      ) : (
        <ol className={styles.week} aria-busy={isFetching}>
          {days.map((d) => {
            const list = items.filter((it) => dayKey(new Date(it.date)) === dayKey(d))
            const isToday = dayKey(d) === today
            return (
              <li key={dayKey(d)} className={isToday ? `${styles.day} ${styles.today}` : styles.day}>
                <h3 className={styles.dayName} aria-current={isToday ? 'date' : undefined}>
                  {d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })}
                </h3>
                {list.length === 0 ? (
                  <p className={`muted ${styles.none}`}>{data ? 'Nothing' : ''}</p>
                ) : (
                  <ul className={styles.items}>
                    {list.map((it) => (
                      <Entry key={`${it.app}-${it.id}-${it.episodeId ?? it.release}`} item={it} />
                    ))}
                  </ul>
                )}
              </li>
            )
          })}
        </ol>
      )}
    </>
  )
}

function Entry({ item }: { item: CalendarItem }) {
  const when = new Date(item.date)
  const detail = detailOf(item)
  const missing = !item.hasFile && when < new Date()
  return (
    <li className={styles.item}>
      <Thumb app={item.app} id={item.id} />
      <div className={styles.body}>
        <MediaTitle
          app={item.app}
          itemId={item.id}
          episodeId={item.episodeId}
          title={item.title}
          detail={detail}
          className={styles.title}
        />
        <span className={`muted ${styles.detail}`}>
          {item.app === 'sonarr' && `${when.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })} · `}
          {detail}
        </span>
        {item.hasFile && <Badge tone="ok">Downloaded</Badge>}
        {missing && <Badge tone="warn">Missing</Badge>}
      </div>
    </li>
  )
}
