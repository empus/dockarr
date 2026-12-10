import { useStack } from '../api/stack'
import { useRole } from '../api/useRole'
import { navItems } from './nav'

/** The navigation, without pages for services that are turned off or
 *  that the signed-in role can't use. */
export function useNavItems() {
  const services = useStack().data?.services
  const { canAdmin } = useRole()
  return navItems.filter(
    (n) =>
      (!n.admin || canAdmin) && (!n.services || n.services.some((id) => services?.find((s) => s.id === id)?.enabled)),
  )
}
