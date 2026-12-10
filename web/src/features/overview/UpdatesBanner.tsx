import { Link } from '@tanstack/react-router'
import { useUpdates } from '../../api/updates'
import { Notice } from '../../components/ui/Notice'
import { UpdateDockarr } from '../apps/SelfUpdate'
import { UpdateAll } from '../apps/UpdateAll'
import styles from './OverviewPage.module.css'

/** Newer versions the last check found, of the apps and of dockarr, with
 *  Update all and Update dockarr for admins; nothing when there are none. */
export function UpdatesBanner() {
  const { data } = useUpdates()
  const apps = data?.updates ?? []
  const self = data?.dockarr
  if (apps.length === 0 && !self) return null
  const names = apps.map((u) => u.app).join(', ')
  return (
    <div className={styles.banner}>
      <Notice
        action={
          <span className={styles.bannerActions}>
            <UpdateAll />
            {self && <UpdateDockarr self={self} />}
            <Link to="/apps">Apps page</Link>
          </span>
        }
      >
        <p>
          <strong>Updates available:</strong>{' '}
          {apps.length > 0 && `${apps.length} app${apps.length === 1 ? '' : 's'} (${names})`}
          {apps.length > 0 && self && ' and '}
          {self && `dockarr ${self.latest} (you have ${self.current})`}. dockarr backs each app up before updating it.
        </p>
      </Notice>
    </div>
  )
}
