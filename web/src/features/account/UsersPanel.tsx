import { useState } from 'react'
import {
  useAddUser,
  useRemoveUser,
  useResetUserPassword,
  useSetUserRole,
  useUsers,
  type Account,
} from '../../api/users'
import { roles, type Role } from '../../api/useRole'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { CopyText } from '../../components/ui/CopyText'
import { Field, Input, Select } from '../../components/ui/Field'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import styles from './AccountPage.module.css'

const roleOptions = roles.map((r) => ({ value: r, label: r }))

const roleHelp: Record<Role, string> = {
  admin: 'do everything, including settings, the stack, updates and users',
  operator: 'handle day-to-day work: requests, downloads, starting and stopping apps, app logs, checks and backups',
  viewer: 'see every page except app logs, and change nothing',
}

type Pending =
  { kind: 'role'; user: Account; role: Role } | { kind: 'reset'; user: Account } | { kind: 'remove'; user: Account }

/** Admins add accounts, change their roles, reset their passwords and remove them. */
export function UsersPanel({ index }: { index: number }) {
  const users = useUsers(true)
  const add = useAddUser()
  const setRole = useSetUserRole()
  const reset = useResetUserPassword()
  const remove = useRemoveUser()
  const [name, setName] = useState('')
  const [role, setNewRole] = useState<Role>('viewer')
  const [pending, setPending] = useState<Pending | null>(null)
  const [password, setPassword] = useState<{ username: string; password: string } | null>(null)
  const error = add.error ?? setRole.error ?? reset.error ?? remove.error ?? users.error
  const shown = (r: { user: Account; password: string }) =>
    setPassword({ username: r.user.username, password: r.password })

  const confirm = () => {
    if (!pending) return
    const { user } = pending
    if (pending.kind === 'role') setRole.mutate({ id: user.id, role: pending.role })
    if (pending.kind === 'reset') reset.mutate(user.id, { onSuccess: shown })
    if (pending.kind === 'remove') remove.mutate(user.id)
  }

  return (
    <Panel index={index} title="Users">
      <div className={styles.rows}>
        <p className={`muted ${styles.note}`}>
          An admin can {roleHelp.admin}. An operator can {roleHelp.operator}. A viewer can {roleHelp.viewer}.
        </p>

        {password && (
          <Notice
            action={
              <Button size="sm" variant="ghost" onClick={() => setPassword(null)}>
                Done
              </Button>
            }
          >
            <p>
              The one-time password for <strong>{password.username}</strong>, shown only now. Give it to them; they
              change it under Account → Password after signing in.
            </p>
            <CopyText label="Password" text={password.password} />
          </Notice>
        )}

        <ul className={styles.list}>
          {users.data?.map((u) => (
            <li key={u.id} className={styles.row}>
              <div>
                <div className={styles.name}>
                  {u.username}
                  {u.self && <span className="muted"> (you)</span>}
                </div>
                {u.self && <div className="muted">{u.role}</div>}
              </div>
              {!u.self && (
                <div className={styles.actions}>
                  <Select
                    label={`Role of ${u.username}`}
                    value={u.role}
                    options={roleOptions}
                    onChange={(r) => r !== u.role && setPending({ kind: 'role', user: u, role: r as Role })}
                  />
                  <Button size="sm" onClick={() => setPending({ kind: 'reset', user: u })}>
                    Reset password
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => setPending({ kind: 'remove', user: u })}>
                    Remove
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>

        <form
          className={styles.add}
          onSubmit={(e) => {
            e.preventDefault()
            add.mutate(
              { username: name.trim(), role },
              {
                onSuccess: (r) => {
                  shown(r)
                  setName('')
                },
              },
            )
          }}
        >
          <Field label="Username">
            <Input
              required
              minLength={3}
              maxLength={64}
              pattern="[A-Za-z0-9._\-]+"
              title="Letters, digits, dots, dashes and underscores"
              autoComplete="off"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label="Role">
            <Select label="Role" value={role} options={roleOptions} onChange={(r) => setNewRole(r as Role)} />
          </Field>
          <Button type="submit" variant="primary" disabled={add.isPending}>
            Add user
          </Button>
        </form>

        {error && (
          <p role="alert" className={styles.error}>
            {error.message}
          </p>
        )}
      </div>

      <ConfirmDialog
        open={pending !== null}
        title={
          pending?.kind === 'role'
            ? `Make ${pending.user.username} ${pending.role === 'admin' ? 'an' : 'a'} ${pending.role}?`
            : pending?.kind === 'reset'
              ? `Reset ${pending.user.username}'s password?`
              : `Remove ${pending?.user.username ?? ''}?`
        }
        confirmLabel={pending?.kind === 'role' ? 'Change role' : pending?.kind === 'reset' ? 'Reset' : 'Remove'}
        tone={pending?.kind === 'role' ? 'primary' : 'warn'}
        onConfirm={confirm}
        onClose={() => setPending(null)}
      >
        <p className="muted">
          {pending?.kind === 'role'
            ? `${pending.role[0].toUpperCase() + pending.role.slice(1)}s can ${roleHelp[pending.role]}. They're signed out everywhere and sign in again.`
            : pending?.kind === 'reset'
              ? 'They get a new one-time password, shown once, and are signed out everywhere.'
              : 'Their account, sessions and passkeys are deleted. You can add them again later.'}
        </p>
      </ConfirmDialog>
    </Panel>
  )
}
