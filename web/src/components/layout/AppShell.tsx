import { Outlet, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { useNavItems } from '../../app/useNavItems'
import { MediaProvider } from '../../features/media/MediaProvider'
import { CommandPalette } from '../../features/palette/CommandPalette'
import { ShortcutsDialog } from '../../features/shortcuts/ShortcutsDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { toggleSidebar } from '../../lib/prefs'
import { toggleMode } from '../../lib/theme'
import { Kbd } from '../ui/Kbd'
import { BottomNav } from './BottomNav'
import { Sidebar } from './Sidebar'
import { TopBar } from './TopBar'
import styles from './AppShell.module.css'

/** Signed-in layout: navigation, header, page outlet, palette and global shortcuts. */
export function AppShell() {
  const navigate = useNavigate()
  const navItems = useNavItems()
  const [palette, setPalette] = useState(false)
  const [help, setHelp] = useState(false)

  useHotkeys(
    [
      { keys: 'mod+k', label: 'Command palette', group: 'General', global: true, run: () => setPalette((o) => !o) },
      { keys: '?', label: 'Keyboard shortcuts', group: 'General', run: () => setHelp(true) },
      {
        keys: '[',
        label: 'Collapse or expand sidebar',
        group: 'General',
        run: toggleSidebar,
      },
      { keys: 'L', label: 'Switch light or dark mode', group: 'General', run: toggleMode },
      ...navItems.map((n) => ({
        keys: n.keys,
        label: `Go to ${n.label}`,
        group: 'Navigation',
        run: () => navigate({ to: n.to }),
      })),
      ...[1, 2, 3, 4, 5, 6, 7, 8, 9].map((i) => ({
        keys: String(i),
        label: `Focus panel ${i}`,
        group: 'Navigation',
        run: () => document.querySelector<HTMLElement>(`[data-panel="${i}"]`)?.focus(),
      })),
    ],
    { fallback: true },
  )

  return (
    <div className={styles.shell}>
      <Sidebar />
      <div className={styles.content}>
        <TopBar onSearch={() => setPalette(true)} onShortcuts={() => setHelp(true)} />
        <main className={styles.main}>
          <MediaProvider>
            <Outlet />
          </MediaProvider>
        </main>
        <footer className={`${styles.hints} shortcut`}>
          <span>
            <Kbd keys="mod+k" /> command
          </span>
          <span>
            <Kbd keys="j" /> <Kbd keys="k" /> move
          </span>
          <span>
            <Kbd keys="Enter" /> open
          </span>
          <span>
            <Kbd keys="[" /> sidebar
          </span>
          <span>
            <Kbd keys="?" /> all shortcuts
          </span>
        </footer>
      </div>
      <BottomNav onSearch={() => setPalette(true)} />
      <CommandPalette open={palette} onClose={() => setPalette(false)} onShowShortcuts={() => setHelp(true)} />
      <ShortcutsDialog open={help} onClose={() => setHelp(false)} />
    </div>
  )
}
