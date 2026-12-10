import { PageHeader } from '../../components/layout/PageHeader'
import { RoleNote } from '../../components/ui/RoleNote'
import { useRole } from '../../api/useRole'
import { UsersPanel } from './UsersPanel'

/** Admins manage dockarr's accounts: add them, change their roles, reset
 *  their passwords and remove them. */
export function UsersPage() {
  const { canAdmin } = useRole()
  return (
    <>
      <PageHeader eyebrow="dockarr" title="Users" />
      {canAdmin ? <UsersPanel index={1} /> : <RoleNote>manage users</RoleNote>}
    </>
  )
}
