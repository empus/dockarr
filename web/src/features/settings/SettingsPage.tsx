import { useAuthStatus, useSignOut } from '../../api/queries'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Panel } from '../../components/ui/Panel'
import { densityPref, sidebarPref } from '../../lib/prefs'
import { PasskeysPanel } from './PasskeysPanel'
import { Segmented } from '../../components/ui/Segmented'
import styles from './SettingsPage.module.css'

export function SettingsPage() {
  const [density, setDensity] = densityPref.use()
  const [sidebar, setSidebar] = sidebarPref.use()
  const { data } = useAuthStatus()
  const signOut = useSignOut()

  return (
    <>
      <PageHeader eyebrow="Settings" title="Settings" />

      <Panel index={1} title="Appearance">
        <div className={styles.rows}>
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
                Collapse to icons. Shortcut: <kbd className="mono">[</kbd>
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
        <div className={styles.row}>
          <div>
            <div className={styles.name}>{data?.user?.username}</div>
            <div className="muted">{data?.user?.role}</div>
          </div>
          <Button onClick={() => signOut.mutate()} disabled={signOut.isPending}>
            Sign out
          </Button>
        </div>
      </Panel>

      <PasskeysPanel index={3} available={!!data?.passkeys} />
    </>
  )
}
