import { BackupsPage } from '../features/backups/BackupsPage'
import { createRootRoute, createRoute, createRouter } from '@tanstack/react-router'
import { useAuthStatus } from '../api/queries'
import { AppShell } from '../components/layout/AppShell'
import { AppDetailPage } from '../features/apps/AppDetailPage'
import { AppsPage } from '../features/apps/AppsPage'
import { AuthPage } from '../features/auth/AuthPage'
import { AddPage } from '../features/add/AddPage'
import { CalendarPage } from '../features/calendar/CalendarPage'
import { DownloadsPage } from '../features/downloads/DownloadsPage'
import { validateDownloadsSearch } from '../features/downloads/search'
import { IrcPage, validateIrcSearch } from '../features/irc/IrcPage'
import { LogsPage } from '../features/logs/LogsPage'
import { EventsPage } from '../features/events/EventsPage'
import { RequestsPage } from '../features/requests/RequestsPage'
import { OverviewPage } from '../features/overview/OverviewPage'
import { AccountPage, accountSections, type AccountSection } from '../features/account/AccountPage'
import { UsersPage } from '../features/account/UsersPage'
import { SettingsPage } from '../features/setup/SettingsPage'
import { StackPage } from '../features/stack/StackPage'
import { validateStatsSearch } from '../features/stats/search'
import { StatsPage } from '../features/stats/StatsPage'
import { StoragePage } from '../features/storage/StoragePage'

/** Auth gate: first-run setup, sign-in, or the app. */
function Root() {
  const { data, error, isLoading } = useAuthStatus()
  if (isLoading) return null
  if (error)
    return (
      <p className="muted" style={{ padding: 24 }}>
        Cannot reach dockarr: {error.message}
      </p>
    )
  if (data?.setupRequired) return <AuthPage setup />
  if (!data?.user) return <AuthPage setup={false} />
  return <AppShell />
}

const root = createRootRoute({ component: Root })

const routes = [
  createRoute({
    getParentRoute: () => root,
    path: '/',
    component: OverviewPage,
    // ?setup=done shows the "setup complete" message after the wizard's last step.
    validateSearch: (s: Record<string, unknown>): { setup?: 'done' } => (s.setup === 'done' ? { setup: 'done' } : {}),
  }),
  createRoute({ getParentRoute: () => root, path: '/apps', component: AppsPage }),
  createRoute({ getParentRoute: () => root, path: '/requests', component: RequestsPage }),
  createRoute({ getParentRoute: () => root, path: '/calendar', component: CalendarPage }),
  createRoute({ getParentRoute: () => root, path: '/add', component: AddPage }),
  createRoute({
    getParentRoute: () => root,
    path: '/apps/$name',
    component: AppDetailPage,
    validateSearch: (s: Record<string, unknown>): { tab?: 'info' | 'settings' } =>
      s.tab === 'info' || s.tab === 'settings' ? { tab: s.tab } : {},
  }),
  createRoute({
    getParentRoute: () => root,
    path: '/downloads',
    component: DownloadsPage,
    validateSearch: validateDownloadsSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: '/stats',
    component: StatsPage,
    validateSearch: validateStatsSearch,
  }),
  createRoute({
    getParentRoute: () => root,
    path: '/settings',
    component: SettingsPage,
    // step picks a section; guided walks through every step in order again.
    validateSearch: (s: Record<string, unknown>): { step?: string; guided?: true } => ({
      ...(typeof s.step === 'string' ? { step: s.step } : {}),
      ...(s.guided === true || s.guided === 'true' ? { guided: true as const } : {}),
    }),
  }),
  createRoute({
    getParentRoute: () => root,
    path: '/stack',
    component: StackPage,
    validateSearch: (s: Record<string, unknown>): { cat?: string } => (typeof s.cat === 'string' ? { cat: s.cat } : {}),
  }),
  createRoute({ getParentRoute: () => root, path: '/irc', component: IrcPage, validateSearch: validateIrcSearch }),
  createRoute({ getParentRoute: () => root, path: '/storage', component: StoragePage }),
  createRoute({ getParentRoute: () => root, path: '/logs', component: LogsPage }),
  createRoute({ getParentRoute: () => root, path: '/events', component: EventsPage }),
  createRoute({ getParentRoute: () => root, path: '/backups', component: BackupsPage }),
  createRoute({
    getParentRoute: () => root,
    path: '/account',
    component: AccountPage,
    validateSearch: (s: Record<string, unknown>): { section?: AccountSection } =>
      accountSections.some((a) => a.id === s.section) ? { section: s.section as AccountSection } : {},
  }),
  createRoute({ getParentRoute: () => root, path: '/users', component: UsersPage }),
] as const

export const router = createRouter({ routeTree: root.addChildren(routes), defaultPreload: 'intent' })

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}
