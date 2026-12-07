import { useNavigate } from '@tanstack/react-router'
import { Command } from 'cmdk'
import { useContainers, useSignOut } from '../../api/queries'
import { useNavItems } from '../../app/useNavItems'
import { Icon } from '../../components/ui/Icon'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { Modal } from '../../components/ui/Modal'
import { densityPref, toggleSidebar } from '../../lib/prefs'
import { themePref, themes, toggleMode } from '../../lib/theme'
import { containerStatus } from '../apps/status'
import styles from './CommandPalette.module.css'

/** ⌘K palette: navigate, open an app, change preferences, sign out. */
export function CommandPalette({
  open,
  onClose,
  onShowShortcuts,
}: {
  open: boolean
  onClose: () => void
  onShowShortcuts: () => void
}) {
  const navigate = useNavigate()
  const navItems = useNavItems()
  const { data: containers = [] } = useContainers()
  const signOut = useSignOut()

  const run = (fn: () => void) => () => {
    onClose()
    fn()
  }

  return (
    <Modal open={open} onClose={onClose} label="Command palette">
      <Command className={styles.root} loop>
        <div className={styles.inputRow}>
          <span className={styles.prompt} aria-hidden="true">
            ›
          </span>
          <Command.Input data-autofocus placeholder="Type a command or app name…" className={styles.input} />
          <Kbd keys="Escape" />
        </div>
        <Command.List className={styles.list}>
          <Command.Empty className={styles.empty}>No matches.</Command.Empty>

          <Command.Group heading="Apps" className={styles.group}>
            {containers.map((c) => {
              const s = containerStatus(c)
              return (
                <Command.Item
                  key={c.id}
                  value={`app ${c.name}`}
                  className={styles.item}
                  onSelect={run(() => navigate({ to: '/apps/$name', params: { name: c.name } }))}
                >
                  <Led tone={s.tone} label={s.label} />
                  <span className="mono">{c.name}</span>
                  <span className={styles.hint}>{c.status}</span>
                </Command.Item>
              )
            })}
          </Command.Group>

          <Command.Group heading="Go to" className={styles.group}>
            {navItems.map((n) => (
              <Command.Item
                key={n.to}
                value={`go ${n.label}`}
                className={styles.item}
                onSelect={run(() => navigate({ to: n.to }))}
              >
                <Icon name={n.icon} />
                {n.label}
                <span className={styles.hint}>
                  <Kbd keys={n.keys} />
                </span>
              </Command.Item>
            ))}
          </Command.Group>

          <Command.Group heading="Preferences" className={styles.group}>
            <Command.Item
              className={styles.item}
              onSelect={run(() => densityPref.set(densityPref.get() === 'compact' ? 'comfortable' : 'compact'))}
            >
              Toggle compact density
            </Command.Item>
            <Command.Item className={styles.item} onSelect={run(toggleSidebar)}>
              <Icon name="sidebar" />
              Collapse or expand sidebar
              <span className={styles.hint}>
                <Kbd keys="[" />
              </span>
            </Command.Item>
            <Command.Item className={styles.item} onSelect={run(toggleMode)}>
              <Icon name="sun" />
              Switch light or dark mode
              <span className={styles.hint}>
                <Kbd keys="L" />
              </span>
            </Command.Item>
            {themes.map((t) => (
              <Command.Item
                key={t.id}
                value={`Theme ${t.name}`}
                className={styles.item}
                onSelect={run(() => themePref.set(t.id))}
              >
                Theme: {t.name}
              </Command.Item>
            ))}
            <Command.Item className={styles.item} onSelect={run(onShowShortcuts)}>
              Keyboard shortcuts
              <span className={styles.hint}>
                <Kbd keys="?" />
              </span>
            </Command.Item>
            <Command.Item className={styles.item} onSelect={run(() => signOut.mutate())}>
              Sign out
            </Command.Item>
          </Command.Group>
        </Command.List>
      </Command>
    </Modal>
  )
}
