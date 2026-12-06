import type { IconName } from '../components/ui/Icon'

/** Top-level destinations, shared by the sidebar, bottom bar and palette. */
export const navItems: { to: '/' | '/apps' | '/stack' | '/settings'; label: string; icon: IconName; keys: string }[] = [
  { to: '/', label: 'Overview', icon: 'overview', keys: 'g o' },
  { to: '/apps', label: 'Apps', icon: 'apps', keys: 'g a' },
  { to: '/stack', label: 'Stack', icon: 'stack', keys: 'g t' },
  { to: '/settings', label: 'Settings', icon: 'settings', keys: 'g s' },
]
