import type { IconName } from '../components/ui/Icon'

export type NavItem = {
  to:
    | '/'
    | '/apps'
    | '/downloads'
    | '/calendar'
    | '/add'
    | '/stats'
    | '/requests'
    | '/storage'
    | '/backups'
    | '/stack'
    | '/logs'
    | '/events'
    | '/irc'
    | '/settings'
    | '/account'
    | '/users'
  label: string
  /** For the phone's bottom bar, when label is too long. */
  short?: string
  icon: IconName
  keys: string
  /** Shown only while one of these services is turned on. */
  services?: string[]
  /** Left off the phone's bottom bar, which has room for few; Search finds it. */
  notOnPhone?: boolean
  /** Only for admins. */
  admin?: boolean
  /** At the bottom of the sidebar, apart from the pages. */
  bottom?: boolean
}

/** Top-level destinations, shared by the sidebar, bottom bar and palette.
 *  Use useNavItems, which leaves out pages for services that are off. */
export const navItems: NavItem[] = [
  { to: '/', label: 'Overview', icon: 'overview', keys: 'g o' },
  { to: '/apps', label: 'Apps', icon: 'apps', keys: 'g a' },
  {
    to: '/downloads',
    label: 'Downloads',
    short: 'Queue',
    icon: 'download',
    keys: 'g q',
    services: ['qbittorrent', 'sabnzbd', 'sonarr', 'radarr'],
  },
  {
    to: '/calendar',
    label: 'Calendar',
    icon: 'calendar',
    keys: 'g k',
    services: ['sonarr', 'radarr'],
    notOnPhone: true,
  },
  {
    to: '/add',
    label: 'Add',
    icon: 'plus',
    keys: 'g n',
    services: ['sonarr', 'radarr'],
    notOnPhone: true,
  },
  { to: '/stats', label: 'Statistics', short: 'Stats', icon: 'chart', keys: 'g c', services: ['tautulli'] },
  { to: '/requests', label: 'Requests', icon: 'inbox', keys: 'g r', services: ['seerr'] },
  { to: '/storage', label: 'Storage', icon: 'disk', keys: 'g d', notOnPhone: true },
  { to: '/backups', label: 'Backups', icon: 'archive', keys: 'g b', notOnPhone: true },
  { to: '/stack', label: 'Stack', icon: 'stack', keys: 'g t', notOnPhone: true },
  { to: '/logs', label: 'Logs', icon: 'logs', keys: 'g l', notOnPhone: true },
  { to: '/events', label: 'Events', icon: 'bell', keys: 'g e', notOnPhone: true },
  { to: '/irc', label: 'IRC Bots', icon: 'chat', keys: 'g i', notOnPhone: true },
  { to: '/settings', label: 'Settings', icon: 'settings', keys: 'g s' },
  { to: '/users', label: 'Users', icon: 'users', keys: 'g p', notOnPhone: true, admin: true, bottom: true },
  { to: '/account', label: 'Account', icon: 'user', keys: 'g u', notOnPhone: true, bottom: true },
]
