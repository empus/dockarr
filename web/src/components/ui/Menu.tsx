import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useDismiss } from '../../lib/useDismiss'
import { Icon, type IconName } from './Icon'
import { Kbd } from './Kbd'
import styles from './Menu.module.css'

export type MenuItem = { label: string; icon?: IconName; keys?: string; onSelect: () => void }

/**
 * A button that opens a list of actions. Arrow keys move through them,
 * Enter picks one, Escape or a click outside closes it.
 */
export function Menu({
  label,
  button,
  buttonClass,
  header,
  items,
}: {
  label: string
  button: ReactNode
  buttonClass?: string
  /** Shown above the actions, e.g. who is signed in. */
  header?: ReactNode
  items: MenuItem[]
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
    if (open) list.current?.querySelector('button')?.focus()
  }, [open])

  const move = (e: KeyboardEvent) => {
    const buttons = [...(list.current?.querySelectorAll('button') ?? [])]
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement)
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[e.key]
    if (e.key === 'Tab') close(false)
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
        <div ref={list} role="menu" aria-label={label} className={styles.list} onKeyDown={move}>
          {header && <div className={styles.header}>{header}</div>}
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              tabIndex={-1}
              className={styles.item}
              onClick={() => {
                close(true)
                item.onSelect()
              }}
            >
              {item.icon && <Icon name={item.icon} size={14} />}
              <span>{item.label}</span>
              {item.keys && <Kbd keys={item.keys} />}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
