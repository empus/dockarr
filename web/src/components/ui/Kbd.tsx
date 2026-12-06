import { displayKeys } from '../../lib/hotkeys'
import styles from './Kbd.module.css'

/** Renders a keyboard shortcut hint, e.g. <Kbd keys="mod+k" /> → ⌘K. */
export function Kbd({ keys, onAccent }: { keys: string; onAccent?: boolean }) {
  return (
    <kbd className={onAccent ? `${styles.kbd} ${styles.onAccent}` : styles.kbd}>
      {displayKeys(keys)}
    </kbd>
  )
}
