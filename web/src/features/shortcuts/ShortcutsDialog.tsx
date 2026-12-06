import { Kbd } from '../../components/ui/Kbd'
import { Modal } from '../../components/ui/Modal'
import { allHotkeys } from '../../lib/hotkeys'
import styles from './ShortcutsDialog.module.css'

/** `?` overlay listing every shortcut active on the current screen. */
export function ShortcutsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const groups = new Map<string, Map<string, string>>()
  if (open) {
    for (const h of allHotkeys()) {
      if (h.keys.startsWith('Arrow') || /^[2-9]$/.test(h.keys)) continue // documented by j/k and 1
      const g = groups.get(h.group) ?? new Map()
      g.set(h.keys, h.label.replace('Focus panel 1', 'Focus panel 1–9'))
      groups.set(h.group, g)
    }
  }

  return (
    <Modal open={open} onClose={onClose} label="Keyboard shortcuts" width={720}>
      <div className={styles.body}>
        <h2 className={styles.title}>Keyboard shortcuts</h2>
        <div className={styles.grid}>
          {[...groups].map(([group, items]) => (
            <section key={group}>
              <h3 className="label">{group}</h3>
              <dl className={styles.list}>
                {[...items].map(([keys, label]) => (
                  <div key={keys} className={styles.row}>
                    <dt>{label}</dt>
                    <dd>
                      <Kbd keys={keys} />
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      </div>
    </Modal>
  )
}
