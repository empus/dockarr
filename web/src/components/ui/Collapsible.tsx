import { type ReactNode, useId, useState } from 'react'
import { useHotkeys } from '../../lib/hotkeys'
import { Icon } from './Icon'
import { Kbd } from './Kbd'
import styles from './Collapsible.module.css'

function remembered(key: string | undefined, fallback: boolean) {
  if (!key) return fallback
  try {
    const v = localStorage.getItem(key)
    return v === null ? fallback : v === '1'
  } catch {
    return fallback
  }
}

/** A bordered section whose body opens and closes from its header, which
 *  says Show or Hide. `storeKey` remembers the state in this browser;
 *  `shortcut` toggles it from the keyboard. */
export function Collapsible({
  title,
  summary,
  defaultOpen = false,
  storeKey,
  shortcut,
  children,
}: {
  title: ReactNode
  /** Shown beside the title while closed. */
  summary?: ReactNode
  defaultOpen?: boolean
  storeKey?: string
  shortcut?: string
  children: ReactNode
}) {
  const [open, setOpen] = useState(() => remembered(storeKey, defaultOpen))
  const id = useId()
  const toggle = () => {
    setOpen(!open)
    try {
      if (storeKey) localStorage.setItem(storeKey, open ? '0' : '1')
    } catch {
      // private mode: remembered for this page only
    }
  }
  useHotkeys(
    shortcut
      ? [
          {
            keys: shortcut,
            label: `${open ? 'Hide' : 'Show'} ${typeof title === 'string' ? title.toLowerCase() : 'section'}`,
            group: 'Page',
            run: toggle,
          },
        ]
      : [],
  )
  return (
    <section className={open ? `${styles.box} ${styles.boxOpen}` : styles.box}>
      <button type="button" className={styles.head} aria-expanded={open} aria-controls={id} onClick={toggle}>
        <span className={open ? `${styles.chevron} ${styles.open}` : styles.chevron}>
          <Icon name="chevron" size={14} />
        </span>
        <span className={styles.title}>{title}</span>
        {!open && summary && <span className={styles.summary}>{summary}</span>}
        <span className={styles.action}>
          {open ? 'Hide' : 'Show'}
          {shortcut && <Kbd keys={shortcut} />}
        </span>
      </button>
      <div id={id} hidden={!open} className={styles.body}>
        {children}
      </div>
    </section>
  )
}
