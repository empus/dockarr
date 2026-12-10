import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useAuthStatus, useSignOut, useSignOutOthers } from '../../api/queries'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Panel } from '../../components/ui/Panel'
import { densityPref, sidebarPref } from '../../lib/prefs'
import { modePref } from '../../lib/theme'
import { PasskeysPanel } from './PasskeysPanel'
import { PasswordPanel } from './PasswordPanel'
import { Segmented } from '../../components/ui/Segmented'
import { Select } from '../../components/ui/Field'
import { ThemePicker } from './ThemePicker'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import styles from './AccountPage.module.css'

export const accountSections = [
  { id: 'profile', label: 'Profile', about: 'Who you are signed in as, and your sessions' },
  { id: 'appearance', label: 'Appearance', about: 'Mode, theme, density and sidebar, saved in this browser' },
  { id: 'password', label: 'Password', about: 'Change your password' },
  { id: 'passkeys', label: 'Passkeys', about: 'Sign in with a fingerprint, face or security key' },
] as const

export type AccountSection = (typeof accountSections)[number]['id']

/** Your account, a section at a time: profile and sessions, appearance,
 *  password and passkeys. Sections are picked from the side, or from a
 *  list on a phone. */
export function AccountPage() {
  const { section = 'profile' } = useSearch({ from: '/account' })
  const navigate = useNavigate({ from: '/account' })
  const current = accountSections.find((s) => s.id === section) ?? accountSections[0]
  const { data } = useAuthStatus()

  return (
    <>
      <PageHeader eyebrow="Account" title={current.label} />
      <div className={styles.layout}>
        <nav aria-label="Account sections">
          <div className={styles.pick}>
            <Select
              label="Section"
              value={current.id}
              options={accountSections.map((s) => ({ value: s.id, label: s.label }))}
              onChange={(v) => navigate({ search: { section: v as AccountSection } })}
            />
          </div>
          <ul className={styles.sections}>
            {accountSections.map((s) => (
              <li key={s.id}>
                <Link
                  to="/account"
                  search={{ section: s.id }}
                  className={[styles.sectionLink, s.id === current.id && styles.active].filter(Boolean).join(' ')}
                  aria-current={s.id === current.id ? 'page' : undefined}
                  title={s.about}
                >
                  {s.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        <div className={styles.content}>
          {current.id === 'profile' && <Profile />}
          {current.id === 'appearance' && <Appearance />}
          {current.id === 'password' && <PasswordPanel index={1} />}
          {current.id === 'passkeys' && (
            <PasskeysPanel index={1} origin={data?.passkeys ? data.passkeyOrigin : undefined} />
          )}
        </div>
      </div>
    </>
  )
}

function Appearance() {
  const [density, setDensity] = densityPref.use()
  const [sidebar, setSidebar] = sidebarPref.use()
  const [mode, setMode] = modePref.use()
  return (
    <Panel index={1} title="Appearance">
      <div className={styles.rows}>
        <div className={styles.row}>
          <div>
            <div className={styles.name}>Mode</div>
            <div className="muted">
              Light, dark, or whichever your system uses.{' '}
              <span className="shortcut">
                Shortcut: <kbd className="mono">L</kbd>
              </span>
            </div>
          </div>
          <Segmented
            label="Mode"
            value={mode}
            onChange={setMode}
            options={[
              { value: 'system', label: 'System' },
              { value: 'light', label: 'Light' },
              { value: 'dark', label: 'Dark' },
            ]}
          />
        </div>
        <div className={styles.theme}>
          <div>
            <div className={styles.name}>Theme</div>
            <div className="muted">Each comes in light and dark. Saved in this browser.</div>
          </div>
          <ThemePicker />
        </div>
        <div className={styles.row}>
          <div>
            <div className={styles.name}>Density</div>
            <div className="muted">Compact fits more on screen. Saved in this browser.</div>
          </div>
          <Segmented
            label="Density"
            value={density}
            onChange={setDensity}
            options={[
              { value: 'comfortable', label: 'Comfortable' },
              { value: 'compact', label: 'Compact' },
            ]}
          />
        </div>
        <div className={styles.row}>
          <div>
            <div className={styles.name}>Sidebar</div>
            <div className="muted">
              Collapse to icons.{' '}
              <span className="shortcut">
                Shortcut: <kbd className="mono">[</kbd>
              </span>
            </div>
          </div>
          <Segmented
            label="Sidebar"
            value={sidebar}
            onChange={setSidebar}
            options={[
              { value: 'open', label: 'Expanded' },
              { value: 'collapsed', label: 'Icons only' },
            ]}
          />
        </div>
      </div>
    </Panel>
  )
}

function Profile() {
  const { data } = useAuthStatus()
  const { role, canAdmin } = useRole()
  const signOut = useSignOut()
  const others = useSignOutOthers()
  return (
    <Panel index={1} title="Profile">
      <div className={styles.rows}>
        <div className={styles.row}>
          <div>
            <div className={styles.name}>
              {data?.user?.username} <Badge tone={canAdmin ? 'accent' : 'default'}>{role}</Badge>
            </div>
            <div className="muted">Signed in on this browser.</div>
          </div>
          <Button onClick={() => signOut.mutate()} disabled={signOut.isPending}>
            Sign out
          </Button>
        </div>
        <div className={styles.row}>
          <div>
            <div className={styles.name}>Other sessions</div>
            <div className="muted" role="status">
              {others.isSuccess
                ? `Signed out ${others.data} other ${others.data === 1 ? 'session' : 'sessions'}.`
                : 'Every other browser and device signed in as you. This one stays signed in.'}
            </div>
          </div>
          <Button onClick={() => others.mutate()} disabled={others.isPending}>
            Sign out other sessions
          </Button>
        </div>
        {others.error && (
          <p role="alert" className={styles.error}>
            {others.error.message}
          </p>
        )}
      </div>
    </Panel>
  )
}
