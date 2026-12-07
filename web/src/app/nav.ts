import type { IconName } from '../components/ui/Icon'

export type NavItem = {
  to: '/' | '/setup' | '/apps' | '/stats' | '/stack' | '/settings'
  label: string
  /** For the phone's bottom bar, when label is too long. */
  short?: string
  icon: IconName
  keys: string
  /** Shown only while this service is turned on. */
  service?: string
}

/** Top-level destinations, shared by the sidebar, bottom bar and palette.
 *  Use useNavItems, which leaves out pages for services that are off. */
export const navItems: NavItem[] = [
  { to: '/', label: 'Overview', icon: 'overview', keys: 'g o' },
  { to: '/setup', label: 'Setup', icon: 'setup', keys: 'g w' },
  { to: '/apps', label: 'Apps', icon: 'apps', keys: 'g a' },
  { to: '/stats', label: 'Statistics', short: 'Stats', icon: 'chart', keys: 'g c', service: 'tautulli' },
  { to: '/stack', label: 'Stack', icon: 'stack', keys: 'g t' },
  { to: '/settings', label: 'Settings', icon: 'settings', keys: 'g s' },
]
