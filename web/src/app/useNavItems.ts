import { useStack } from '../api/stack'
import { navItems } from './nav'

/** The navigation, without pages for services that are turned off. */
export function useNavItems() {
  const services = useStack().data?.services
  return navItems.filter((n) => !n.services || n.services.some((id) => services?.find((s) => s.id === id)?.enabled))
}
