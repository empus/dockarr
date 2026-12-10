import { useState } from 'react'
import { useBotUsers, useDeleteUser, type BotUser } from '../../api/irc'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { ListPanel, listStyles as styles } from '../../components/ui/ListPanel'
import { useHotkeys } from '../../lib/hotkeys'
import { UserDialog } from './UserDialog'

/** A bot's users, with their accounts, roles and Seerr links. */
export function UsersPanel({ bot, channels }: { bot: number; channels: string[] }) {
  const { data: users = [], error, isLoading } = useBotUsers(bot)
  const remove = useDeleteUser(bot)
  const { canAdmin } = useRole()
  const [editing, setEditing] = useState<BotUser | null | undefined>(undefined)
  const [removing, setRemoving] = useState<BotUser | null>(null)
  useHotkeys(canAdmin ? [{ keys: 'a', label: 'Add a bot user', group: 'IRC bots', run: () => setEditing(null) }] : [])

  return (
    <ListPanel
      title="Users"
      action={
        canAdmin && (
          <Button variant="primary" shortcut="a" onClick={() => setEditing(null)}>
            Add user
          </Button>
        )
      }
    >
      {error ? (
        <p role="alert" className={styles.error}>
          {error.message}
        </p>
      ) : isLoading ? (
        <p className="muted">Loading…</p>
      ) : users.length === 0 ? (
        <p className="muted">
          No users yet. Without users, the bot answers only the commands anyone may use. Add yourself as owner first.
        </p>
      ) : (
        <ul className={styles.list}>
          {users.map((u) => (
            <li key={u.id} className={styles.item}>
              <span className={styles.name}>{u.handle}</span>
              <Badge tone={u.role === 'owner' || u.role === 'admin' ? 'accent' : 'default'}>{u.role}</Badge>
              {u.accounts.map((a) => (
                <Badge key={a}>{a}</Badge>
              ))}
              {u.mask && <Badge tone="info">{u.mask}</Badge>}
              {u.seerrMissing ? (
                <span className={styles.error}>Seerr user {u.seerrName || u.seerrId} no longer exists: link another</span>
              ) : (
                <span className={styles.result}>Seerr: {u.seerrName}</span>
              )}
              {canAdmin && (
                <span className={styles.actions}>
                  <Button size="sm" onClick={() => setEditing(u)}>
                    Edit
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => setRemoving(u)}>
                    Remove
                  </Button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {remove.error && (
        <p role="alert" className={styles.error}>
          {remove.error.message}
        </p>
      )}
      <UserDialog
        bot={bot}
        channels={channels}
        user={editing ?? null}
        open={editing !== undefined}
        onClose={() => setEditing(undefined)}
      />
      <ConfirmDialog
        open={removing !== null}
        title={`Remove ${removing?.handle ?? ''}`}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() => removing && remove.mutate(removing.id)}
        onClose={() => setRemoving(null)}
      >
        <p className="muted">The bot stops recognising them. Their requests in Seerr stay.</p>
      </ConfirmDialog>
    </ListPanel>
  )
}
