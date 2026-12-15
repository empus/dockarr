import type { CalendarItem } from '../../api/downloads'
import { MediaTitle } from '../downloads/MediaTitle'
import { addDays, dayKey, detailOf } from './days'
import styles from './MonthGrid.module.css'

/** A month as weeks of seven days from Monday, each day listing its titles in one line apiece. */
export function MonthGrid({
  start,
  weeks,
  month,
  items,
  loaded,
}: {
  start: Date
  weeks: number
  month: number
  items: CalendarItem[]
  loaded: boolean
}) {
  const days = Array.from({ length: weeks * 7 }, (_, i) => addDays(start, i))
  const today = dayKey(new Date())
  return (
    <div className={styles.month}>
      <ol className={styles.weekdays} aria-hidden>
        {days.slice(0, 7).map((d) => (
          <li key={d.getDay()}>{d.toLocaleDateString(undefined, { weekday: 'short' })}</li>
        ))}
      </ol>
      <ol className={styles.grid} aria-busy={!loaded}>
        {days.map((d) => {
          const list = items.filter((it) => dayKey(new Date(it.date)) === dayKey(d))
          const isToday = dayKey(d) === today
          const cls = [
            styles.day,
            d.getMonth() !== month && styles.outside,
            isToday && styles.today,
            list.length === 0 && styles.empty,
          ]
          return (
            <li key={dayKey(d)} className={cls.filter(Boolean).join(' ')}>
              <h3 className={styles.date} aria-current={isToday ? 'date' : undefined}>
                <span className={styles.wide}>{d.getDate()}</span>
                <span className={styles.narrow}>
                  {d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })}
                </span>
              </h3>
              {list.length > 0 && (
                <ul className={styles.items}>
                  {list.map((it) => (
                    <Line key={`${it.app}-${it.id}-${it.episodeId ?? it.release}`} item={it} />
                  ))}
                </ul>
              )}
            </li>
          )
        })}
      </ol>
    </div>
  )
}

function Line({ item }: { item: CalendarItem }) {
  const detail = detailOf(item)
  const state = item.hasFile ? 'Downloaded' : new Date(item.date) < new Date() ? 'Missing' : ''
  const tone = state === 'Downloaded' ? styles.ok : state === 'Missing' ? styles.warn : ''
  const short = item.app === 'sonarr' ? item.code : detail
  return (
    <li className={`${styles.item} ${tone}`} title={[item.title, detail, state].filter(Boolean).join(' · ')}>
      <MediaTitle
        app={item.app}
        itemId={item.id}
        episodeId={item.episodeId}
        title={item.title}
        detail={detail}
        className={styles.title}
      />
      {short && <span className={`muted ${styles.detail}`}>{short}</span>}
      {state && <span className="sr-only">{state}</span>}
    </li>
  )
}
