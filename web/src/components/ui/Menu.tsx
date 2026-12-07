import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useDismiss } from '../../lib/useDismiss'
import { Icon, type IconName } from './Icon'
import { Kbd } from './Kbd'
import styles from './Menu.module.css'

export type MenuItem = {
  label: string
  icon?: IconName
  /** Shown before the label instead of an icon, e.g. a status light. */
  lead?: ReactNode
  /** Quiet text at the end, e.g. "skipped". */
  note?: ReactNode
  keys?: string
  /** The chosen one, when the menu picks between options; it gets focus on opening. */
  current?: boolean
  onSelect: () => void
}

/**
 * A button that opens a list of actions. Arrow keys move through them,
 * Enter picks one, Escape or a click outside closes it. With fill, the list
 * is as wide as the button (for a picker that spans its row).
 */
export function Menu({
  label,
  button,
  buttonClass,
  header,
  items,
  fill,
}: {
  label: string
  button: ReactNode
  buttonClass?: string
  /** Shown above the actions, e.g. who is signed in. */
  header?: ReactNode
  items: MenuItem[]
  fill?: boolean
}) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const close = (refocus: boolean) => {
    setOpen(false)
    if (refocus) trigger.current?.focus()
  }
  useDismiss(open, box, close)

  useEffect(() => {
    if (!open) return
    const first =
      list.current?.querySelector<HTMLButtonElement>('[aria-current="true"]') ?? list.current?.querySelector('button')
    first?.focus()
    first?.scrollIntoView({ block: 'nearest' })
  }, [open])

  const move = (e: KeyboardEvent) => {
    const buttons = [...(list.current?.querySelectorAll('button') ?? [])]
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement)
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[e.key]
    if (e.key === 'Tab') close(false)
    if (e.key === 'Escape') {
      // Closes only the menu, not a dialog it's in.
      e.preventDefault()
      e.stopPropagation()
      close(true)
    }
    if (to === undefined) return
    e.preventDefault()
    buttons[(to + buttons.length) % buttons.length]?.focus()
  }

  return (
    <div ref={box} className={styles.menu}>
      <button
        ref={trigger}
        type="button"
        className={buttonClass}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        {button}
      </button>
      {open && (
        <div
          ref={list}
          role="menu"
          aria-label={label}
          className={fill ? `${styles.list} ${styles.fill}` : styles.list}
          onKeyDown={move}
        >
          {header && <div className={styles.header}>{header}</div>}
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              tabIndex={-1}
              aria-current={item.current || undefined}
              className={styles.item}
              onClick={() => {
                close(true)
                item.onSelect()
              }}
            >
              {item.lead ?? (item.icon && <Icon name={item.icon} size={14} />)}
              <span>{item.label}</span>
              {item.note && <span className={styles.note}>{item.note}</span>}
              {item.keys && <Kbd keys={item.keys} />}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
