import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { Button } from './Button'
import { Icon } from './Icon'
import styles from './DateRangePicker.module.css'

/** A local date as YYYY-MM-DD. */
export const ymd = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

const parse = (s: string) => {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}

const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n)
const sameMonth = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth()

// Monday-first weekday initials, in the viewer's language.
const weekdays = Array.from({ length: 7 }, (_, i) =>
  new Date(2024, 0, 1 + i).toLocaleDateString(undefined, { weekday: 'narrow' }),
)
const long = (d: Date) => d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })

/**
 * A calendar for picking a range of days: click (or Enter on) the first
 * day, then the last. Arrow keys move by day and week, Page Up and Page Down
 * by month. Days after max can't be picked.
 */
export function DateRangePicker({
  start,
  end,
  max,
  onApply,
  onCancel,
}: {
  start?: string
  end?: string
  /** The last day that can be picked, YYYY-MM-DD. */
  max: string
  onApply: (start: string, end: string) => void
  onCancel: () => void
}) {
  const last = parse(max)
  const [from, setFrom] = useState<Date | null>(start ? parse(start) : null)
  const [to, setTo] = useState<Date | null>(end ? parse(end) : null)
  const [hover, setHover] = useState<Date | null>(null)
  const [focus, setFocus] = useState<Date>(to ?? from ?? last)
  const [month, setMonth] = useState(new Date(focus.getFullYear(), focus.getMonth(), 1))
  const grid = useRef<HTMLDivElement>(null)
  const moved = useRef(true) // focus the chosen day on opening, then follow the keys

  useEffect(() => {
    if (!moved.current) return
    grid.current?.querySelector<HTMLButtonElement>(`[data-day="${ymd(focus)}"]`)?.focus()
  }, [focus, month])

  const pick = (d: Date) => {
    if (d > last) return
    if (!from || to) {
      setFrom(d)
      setTo(null)
    } else if (d < from) {
      setTo(from)
      setFrom(d)
    } else {
      setTo(d)
    }
  }

  const move = (d: Date) => {
    const next = d > last ? last : d
    moved.current = true
    setFocus(next)
    if (!sameMonth(next, month)) setMonth(new Date(next.getFullYear(), next.getMonth(), 1))
  }

  const keys = (e: KeyboardEvent) => {
    const steps: Record<string, () => Date> = {
      ArrowLeft: () => addDays(focus, -1),
      ArrowRight: () => addDays(focus, 1),
      ArrowUp: () => addDays(focus, -7),
      ArrowDown: () => addDays(focus, 7),
      PageUp: () => new Date(focus.getFullYear(), focus.getMonth() - 1, focus.getDate()),
      PageDown: () => new Date(focus.getFullYear(), focus.getMonth() + 1, focus.getDate()),
      Home: () => addDays(focus, -((focus.getDay() + 6) % 7)),
      End: () => addDays(focus, 6 - ((focus.getDay() + 6) % 7)),
    }
    if (steps[e.key]) {
      e.preventDefault()
      move(steps[e.key]())
    }
  }

  // The month's days, padded to whole Monday-first weeks.
  const first = addDays(month, -((month.getDay() + 6) % 7))
  const days = Array.from({ length: 42 }, (_, i) => addDays(first, i))
  const weeks = Array.from({ length: 6 }, (_, w) => days.slice(w * 7, w * 7 + 7)).filter((w) =>
    w.some((d) => sameMonth(d, month)),
  )
  const end2 = to ?? (from && hover && hover >= from ? hover : null)
  const inRange = (d: Date) => !!from && !!end2 && d >= from && d <= end2
  const shift = (n: number) => setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1))
  const canNext = new Date(month.getFullYear(), month.getMonth() + 1, 1) <= last

  return (
    <div className={styles.picker} role="dialog" aria-label="Choose dates">
      <div className={styles.nav}>
        <button type="button" className={styles.navButton} onClick={() => shift(-1)} aria-label="Previous month">
          <span className={styles.flip}>
            <Icon name="chevron" size={14} />
          </span>
        </button>
        <strong aria-live="polite">{month.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</strong>
        <button
          type="button"
          className={styles.navButton}
          onClick={() => shift(1)}
          disabled={!canNext}
          aria-label="Next month"
        >
          <Icon name="chevron" size={14} />
        </button>
      </div>

      <div ref={grid} role="grid" className={styles.grid} onKeyDown={keys} onMouseLeave={() => setHover(null)}>
        <div role="row" className={styles.row}>
          {weekdays.map((w, i) => (
            <span key={i} role="columnheader" className={styles.weekday}>
              {w}
            </span>
          ))}
        </div>
        {weeks.map((week) => (
          <div role="row" key={ymd(week[0])} className={styles.row}>
            {week.map((d) => {
              const key = ymd(d)
              const edge = (from && key === ymd(from)) || (end2 && key === ymd(end2))
              const cls = [
                styles.day,
                !sameMonth(d, month) && styles.outside,
                inRange(d) && styles.inRange,
                edge && styles.edge,
                key === max && styles.today,
              ]
              return (
                <span role="gridcell" key={key} aria-selected={inRange(d) || !!edge}>
                  <button
                    type="button"
                    data-day={key}
                    className={cls.filter(Boolean).join(' ')}
                    tabIndex={key === ymd(focus) ? 0 : -1}
                    disabled={d > last}
                    aria-label={long(d)}
                    onClick={() => {
                      pick(d)
                      setFocus(d)
                    }}
                    onMouseEnter={() => setHover(d)}
                  >
                    {d.getDate()}
                  </button>
                </span>
              )
            })}
          </div>
        ))}
      </div>

      <p className={styles.summary} aria-live="polite">
        {from ? `${long(from)} – ${to ? long(to) : 'pick the last day'}` : 'Pick the first day'}
      </p>
      <div className={styles.actions}>
        <Button size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button
          size="sm"
          variant="primary"
          disabled={!from}
          onClick={() => from && onApply(ymd(from), ymd(to ?? from))}
        >
          Apply
        </Button>
      </div>
    </div>
  )
}
