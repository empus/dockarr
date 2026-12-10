import { useAuthStatus } from './queries'
import type { UserInfo } from './client'

export type Role = UserInfo['role']

/** Roles, from least to most access. */
export const roles: Role[] = ['viewer', 'operator', 'admin']

/**
 * What the signed-in account may do. The server enforces it; the UI hides or
 * disables what the role can't use. Operators act day to day (requests,
 * downloads, start and stop, checks, backups); admins also change settings,
 * the stack, updates, restores and users.
 */
export function useRole() {
  const role = useAuthStatus().data?.user?.role ?? 'viewer'
  const rank = roles.indexOf(role)
  return { role, canOperate: rank >= 1, canAdmin: rank >= 2 }
}
