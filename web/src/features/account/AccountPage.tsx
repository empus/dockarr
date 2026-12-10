import { useAuthStatus, useSignOut, useSignOutOthers } from '../../api/queries'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Panel } from '../../components/ui/Panel'
import { densityPref, sidebarPref } from '../../lib/prefs'
import { modePref } from '../../lib/theme'
import { PasskeysPanel } from './PasskeysPanel'
import { PasswordPanel } from './PasswordPanel'
import { Segmented } from '../../components/ui/Segmented'
import { ThemePicker } from './ThemePicker'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import { UsersPanel } from './UsersPanel'
import styles from './AccountPage.module.css'

export function AccountPage() {
  const [density, setDensity] = densityPref.use()
  const [sidebar, setSidebar] = sidebarPref.use()
  const [mode, setMode] = modePref.use()
  const { data } = useAuthStatus()
  const { role, canAdmin } = useRole()
  const signOut = useSignOut()
  const others = useSignOutOthers()

  return (
    <>
      <PageHeader eyebrow="Account" title="Account" />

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

      <Panel index={2} title="Account">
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

      <PasswordPanel index={3} />

      <PasskeysPanel index={4} origin={data?.passkeys ? data.passkeyOrigin : undefined} />

      {canAdmin && <UsersPanel index={5} />}
    </>
  )
}
