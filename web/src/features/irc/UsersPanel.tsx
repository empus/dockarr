import { useState } from 'react'
import { useBotUsers, useDeleteUser, type BotUser, type UserView } from '../../api/irc'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Icon } from '../../components/ui/Icon'
import { ListPanel, listStyles } from '../../components/ui/ListPanel'
import { useHotkeys } from '../../lib/hotkeys'
import { UserDialog } from './UserDialog'
import styles from './IrcPage.module.css'

const roleTone = (role: string) => (role === 'owner' || role === 'admin' ? 'accent' : 'default')

/** A bot's users as cards: their accounts, role, Seerr link and channel modes, with edit and remove. */
export function UsersPanel({ bot, channels }: { bot: number; channels: string[] }) {
  const { data: users = [], error, isLoading } = useBotUsers(bot)
  const remove = useDeleteUser(bot)
  const { canAdmin } = useRole()
  const [editing, setEditing] = useState<BotUser | null | undefined>(undefined)
  const [removing, setRemoving] = useState<BotUser | null>(null)
  useHotkeys(canAdmin ? [{ keys: 'a', label: 'Add a bot user', group: 'IRC Bots', run: () => setEditing(null) }] : [])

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
        <p role="alert" className={listStyles.error}>
          {error.message}
        </p>
      ) : isLoading ? (
        <p className="muted">Loading…</p>
      ) : users.length === 0 ? (
        <p className="muted">
          No users yet. Without users, the bot answers only the commands anyone may use. Add yourself as owner first.
        </p>
      ) : (
        <ul className={styles.cards}>
          {users.map((u) => (
            <UserCard
              key={u.id}
              user={u}
              canEdit={canAdmin}
              onEdit={() => setEditing(u)}
              onRemove={() => setRemoving(u)}
            />
          ))}
        </ul>
      )}
      {remove.error && (
        <p role="alert" className={listStyles.error}>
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

function UserCard({
  user: u,
  canEdit,
  onEdit,
  onRemove,
}: {
  user: UserView
  canEdit: boolean
  onEdit: () => void
  onRemove: () => void
}) {
  const modes = [
    ...u.autoOp.map((c) => `op in ${c}`),
    ...u.autoVoice.filter((c) => !u.autoOp.includes(c)).map((c) => `voice in ${c}`),
  ]
  return (
    <li className={styles.card}>
      <div className={styles.cardHead}>
        <span className={styles.avatar} aria-hidden="true">
          <Icon name="user" size={16} />
        </span>
        <strong className={styles.cardName}>{u.handle}</strong>
        <Badge tone={roleTone(u.role)}>{u.role}</Badge>
        {canEdit && (
          <span className={styles.cardActions}>
            <Button size="sm" variant="ghost" aria-label={`Edit ${u.handle}`} tip={`Edit ${u.handle}`} onClick={onEdit}>
              <Icon name="edit" size={14} />
            </Button>
            <Button
              size="sm"
              variant="ghost"
              aria-label={`Remove ${u.handle}`}
              tip={`Remove ${u.handle}…`}
              onClick={onRemove}
            >
              <Icon name="trash" size={14} />
            </Button>
          </span>
        )}
      </div>
      <dl className={styles.cardFacts}>
        {u.accounts.length > 0 && (
          <>
            <dt>{u.accounts.length === 1 ? 'Account' : 'Accounts'}</dt>
            <dd className={styles.mono}>{u.accounts.join(', ')}</dd>
          </>
        )}
        {u.mask && (
          <>
            <dt>Mask</dt>
            <dd className={styles.mono}>{u.mask}</dd>
          </>
        )}
        <dt>Seerr</dt>
        <dd>
          {u.seerrMissing ? (
            <span className={styles.err}>{u.seerrName || `user ${u.seerrId}`} no longer exists: link another</span>
          ) : (
            u.seerrName
          )}
        </dd>
        {modes.length > 0 && (
          <>
            <dt>Modes</dt>
            <dd>{modes.join(', ')}</dd>
          </>
        )}
      </dl>
    </li>
  )
}
