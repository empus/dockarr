import { useState } from 'react'
import { useAddPasskey, usePasskeys, useRemovePasskey } from '../../api/queries'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { Panel } from '../../components/ui/Panel'
import { formatDate } from '../../lib/format'
import { deviceName, passkeysSupported } from '../../lib/passkey'
import styles from './AccountPage.module.css'

/** List, add and remove the signed-in user's passkeys. */
export function PasskeysPanel({ index, available }: { index: number; available: boolean }) {
  const passkeys = usePasskeys()
  const add = useAddPasskey()
  const remove = useRemovePasskey()
  const [name, setName] = useState(deviceName)
  const [confirming, setConfirming] = useState<string | null>(null)
  const error = add.error ?? remove.error ?? passkeys.error

  return (
    <Panel index={index} title="Passkeys">
      <div className={styles.rows}>
        <p className={`muted ${styles.note}`}>
          Sign in with Touch ID, Face ID, Windows Hello, your phone or a security key. Add one for each device you use.
          Your password keeps working.
        </p>

        {passkeys.data?.length === 0 && <p className={`muted ${styles.note}`}>No passkeys yet.</p>}
        {!!passkeys.data?.length && (
          <ul className={styles.list}>
            {passkeys.data.map((p) => (
              <li key={p.id} className={styles.row}>
                <div>
                  <div className={styles.name}>{p.name}</div>
                  <div className="muted mono">
                    added {formatDate(p.createdAt)} ·{' '}
                    {p.lastUsedAt ? `last used ${formatDate(p.lastUsedAt)}` : 'never used'}
                  </div>
                </div>
                {confirming === p.id ? (
                  <div className={styles.actions}>
                    <Button
                      size="sm"
                      variant="warn"
                      autoFocus
                      disabled={remove.isPending}
                      onClick={() => remove.mutate(p.id, { onSettled: () => setConfirming(null) })}
                    >
                      Remove “{p.name}”
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setConfirming(null)}>
                      Cancel
                    </Button>
                  </div>
                ) : (
                  <Button size="sm" variant="ghost" aria-label={`Remove ${p.name}`} onClick={() => setConfirming(p.id)}>
                    Remove
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}

        {available && passkeysSupported ? (
          <form
            className={styles.add}
            onSubmit={(e) => {
              e.preventDefault()
              add.mutate(name.trim())
            }}
          >
            <Field label="Name for a new passkey">
              <Input required maxLength={64} value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Button type="submit" variant="primary" disabled={add.isPending}>
              {add.isPending ? 'Waiting for your device…' : 'Add passkey'}
            </Button>
          </form>
        ) : (
          <p className={`muted ${styles.note}`}>
            {available ? (
              'This browser does not support passkeys.'
            ) : (
              <>
                Passkeys need dockarr at an HTTPS address with a host name. Set{' '}
                <code className="mono">DOCKARR_URL</code> (see the installation guide).
              </>
            )}
          </p>
        )}

        {error && (
          <p role="alert" className={styles.error}>
            {error.message}
          </p>
        )}
      </div>
    </Panel>
  )
}
