import { useEffect, useState, type FormEvent } from 'react'
import { useSaveUser, useSeerrUsers, type BotUser, type UserInput } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select, TextArea } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { lines } from './draft'
import styles from './BotForm.module.css'

const blank: UserInput = { handle: '', accounts: [], role: 'user', seerrId: 0, autoOp: [], autoVoice: [] }

const roleHelp: Record<UserInput['role'], string> = {
  user: 'Status, downloads, search and requests.',
  operator: 'Also restarts apps, approves requests and moderates channels.',
  admin: 'Also manages users below admin and makes the bot speak.',
  owner: 'Everything. Owners are only added here, never from IRC.',
}

/** Adds or edits a bot user. Every user is linked to a Seerr user. */
export function UserDialog({
  bot,
  channels,
  user,
  open,
  onClose,
}: {
  bot: number
  channels: string[]
  user: BotUser | null
  open: boolean
  onClose: () => void
}) {
  const [form, setForm] = useState<UserInput>(blank)
  const save = useSaveUser(bot)
  const seerr = useSeerrUsers(open)
  useEffect(() => {
    if (open) setForm(user ? { ...blank, ...user } : blank)
  }, [open, user])
  const set = (patch: Partial<UserInput>) => setForm({ ...form, ...patch })
  const toggle = (field: 'autoOp' | 'autoVoice', ch: string, on: boolean) =>
    set({ [field]: on ? [...form[field], ch] : form[field].filter((x) => x !== ch) })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate({ id: user?.id, body: form }, { onSuccess: onClose })
  }
  const seerrOptions = [
    { value: '0', label: seerr.isLoading ? 'Loading Seerr users…' : 'Pick a Seerr user' },
    ...(seerr.data ?? []).map((u) => ({
      value: String(u.id),
      label: u.displayName + (u.plexUsername && u.plexUsername !== u.displayName ? ` (${u.plexUsername})` : ''),
    })),
  ]
  return (
    <Modal open={open} onClose={onClose} label={user ? `Edit ${user.handle}` : 'Add a user'} width={560}>
      <form className={dialog.body} onSubmit={submit}>
        <h2 className={dialog.title}>{user ? `Edit ${user.handle}` : 'Add a user'}</h2>
        <div className={dialog.fields}>
          <Field label="Handle">
            <Input
              value={form.handle}
              maxLength={32}
              required
              onChange={(e) => set({ handle: e.target.value.trim() })}
            />
          </Field>
          <Field label="Services accounts">
            <TextArea
              rows={2}
              value={form.accounts.join('\n')}
              placeholder="One per line"
              onChange={(e) => set({ accounts: lines(e.target.value) })}
            />
          </Field>
          <span className={dialog.help}>
            Their account on this network, so the bot knows them whatever their nick. On networks without account names,
            their registered nick.
          </span>
          <Field label="Host mask (no services)">
            <Input
              value={form.mask ?? ''}
              placeholder="*!*@their.host"
              onChange={(e) => set({ mask: e.target.value.trim() })}
            />
          </Field>
          <span className={dialog.help}>Weaker than an account, so a mask match never counts above operator.</span>
          <Select
            label="Role"
            value={form.role}
            options={(['user', 'operator', 'admin', 'owner'] as const).map((r) => ({ value: r, label: r }))}
            onChange={(v) => set({ role: v as UserInput['role'] })}
          />
          <span className={dialog.help}>{roleHelp[form.role]}</span>
          <Select
            label="Seerr user"
            value={String(form.seerrId)}
            options={seerrOptions}
            onChange={(v) => set({ seerrId: Number(v) })}
          />
          <span className={dialog.help}>
            Their requests are made as this Seerr user, with its permissions and limits.
          </span>
          {seerr.error && <p className={dialog.error}>{seerr.error.message}</p>}
          {channels.length > 0 && (
            <div className={styles.grid} role="group" aria-label="Automatic channel status">
              {channels.map((ch) => (
                <div key={ch}>
                  <span className="label">{ch}</span>
                  <label className={styles.check}>
                    <input
                      type="checkbox"
                      checked={form.autoOp.includes(ch)}
                      onChange={(e) => toggle('autoOp', ch, e.target.checked)}
                    />
                    Auto-op
                  </label>
                  <label className={styles.check}>
                    <input
                      type="checkbox"
                      checked={form.autoVoice.includes(ch)}
                      onChange={(e) => toggle('autoVoice', ch, e.target.checked)}
                    />
                    Auto-voice
                  </label>
                </div>
              ))}
            </div>
          )}
        </div>
        {save.error && (
          <p role="alert" className={dialog.error}>
            {save.error.message}
          </p>
        )}
        <div className={dialog.actions}>
          <Button type="button" variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" disabled={save.isPending || form.seerrId === 0 || !form.handle}>
            {user ? 'Save' : 'Add user'}
          </Button>
        </div>
      </form>
    </Modal>
  )
}
