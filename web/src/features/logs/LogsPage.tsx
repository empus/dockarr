import { PageHeader } from '../../components/layout/PageHeader'
import { RoleNote } from '../../components/ui/RoleNote'
import { useRole } from '../../api/useRole'
import { LogViewer } from '../apps/LogViewer'

/** Every app's log in one place, live and in time order: the stack's
 *  containers and dockarr's own, filterable by app, level and text. */
export function LogsPage() {
  const { canOperate } = useRole()
  return (
    <>
      <PageHeader eyebrow="All apps" title="Logs" />
      {canOperate ? (
        <>
          <p className="muted">
            The last 200 lines of each app, then new ones as they come. Apps started after you opened this page join
            when you reload it.
          </p>
          <LogViewer url="/api/stream/logs?tail=200" file="dockarr-apps.log" />
        </>
      ) : (
        <RoleNote>read app logs</RoleNote>
      )}
    </>
  )
}
