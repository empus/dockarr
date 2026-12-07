import { useEffect, useRef, useState } from 'react'
import { Button } from '../../components/ui/Button'
import { DateRangePicker, ymd } from '../../components/ui/DateRangePicker'
import { Icon } from '../../components/ui/Icon'
import { Segmented } from '../../components/ui/Segmented'
import { useHotkeys } from '../../lib/hotkeys'
import { formatDay } from '../../lib/format'
import type { StatsSearch } from './search'
import styles from './StatsPage.module.css'

const presets = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
  { value: '0', label: 'All time' },
]

/** The range buttons, plus a calendar for a custom range (shortcut d). */
export function RangePicker({
  search,
  onChange,
}: {
  search: StatsSearch
  onChange: (r: Pick<StatsSearch, 'days' | 'start' | 'end'>) => void
}) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const custom = !!search.start
  const close = () => {
    setOpen(false)
    trigger.current?.focus()
  }

  useHotkeys([{ keys: 'd', label: 'Choose dates', group: 'Statistics', run: () => setOpen((o) => !o) }])

  useEffect(() => {
    if (!open) return
    const outside = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && close()
    document.addEventListener('mousedown', outside)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('keydown', esc)
    }
  }, [open])

  const sameYear = search.start?.slice(0, 4) === (search.end ?? ymd(new Date())).slice(0, 4)
  const label = custom
    ? `${formatDay(search.start!, !sameYear)} – ${search.end ? formatDay(search.end, true) : 'today'}`
    : 'Custom'

  return (
    <div className={styles.range}>
      <Segmented
        label="Range"
        value={custom ? '' : String(search.days ?? 30)}
        options={presets}
        onChange={(v) => onChange({ days: Number(v) === 30 ? undefined : Number(v) })}
      />
      <div ref={box} className={styles.custom}>
        <Button
          ref={trigger}
          size="sm"
          variant={custom ? 'primary' : 'default'}
          shortcut="d"
          aria-expanded={open}
          aria-haspopup="dialog"
          onClick={() => setOpen((o) => !o)}
        >
          <Icon name="calendar" size={14} />
          {label}
        </Button>
        {open && (
          <div className={styles.popover}>
            <DateRangePicker
              start={search.start}
              end={search.end}
              max={ymd(new Date())}
              onCancel={close}
              onApply={(start, end) => {
                onChange({ start, end: end === ymd(new Date()) ? undefined : end })
                close()
              }}
            />
          </div>
        )}
      </div>
    </div>
  )
}
