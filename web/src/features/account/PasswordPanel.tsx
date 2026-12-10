import { useState } from 'react'
import { useChangePassword } from '../../api/queries'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { Panel } from '../../components/ui/Panel'
import styles from './AccountPage.module.css'

/** Change the signed-in user's password. Other sessions are signed out. */
export function PasswordPanel({ index }: { index: number }) {
  const change = useChangePassword()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const mismatch = again !== '' && again !== next

  return (
    <Panel index={index} title="Password">
      <form
        className={styles.rows}
        onSubmit={(e) => {
          e.preventDefault()
          if (mismatch) return
          change.mutate(
            { current, new: next },
            {
              onSuccess: () => {
                setCurrent('')
                setNext('')
                setAgain('')
              },
            },
          )
        }}
      >
        <p className={`muted ${styles.note}`}>
          At least 8 characters. Changing it signs you out everywhere else; this browser stays signed in.
        </p>
        <div className={styles.add}>
          <Field label="Current password">
            <Input
              type="password"
              required
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
            />
          </Field>
          <Field label="New password">
            <Input
              type="password"
              required
              minLength={8}
              maxLength={256}
              autoComplete="new-password"
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
          </Field>
          <Field label="New password again">
            <Input
              type="password"
              required
              autoComplete="new-password"
              aria-invalid={mismatch}
              value={again}
              onChange={(e) => setAgain(e.target.value)}
            />
          </Field>
          <Button type="submit" variant="primary" disabled={change.isPending || mismatch}>
            {change.isPending ? 'Changing…' : 'Change password'}
          </Button>
        </div>
        {mismatch && (
          <p role="alert" className={styles.error}>
            The new passwords don't match.
          </p>
        )}
        {change.error && (
          <p role="alert" className={styles.error}>
            {change.error.message}
          </p>
        )}
        {change.isSuccess && (
          <p role="status" className={`muted ${styles.note}`}>
            Password changed. Other sessions were signed out.
          </p>
        )}
      </form>
    </Panel>
  )
}
