import { useState, type FormEvent } from 'react'
import { useAuthStatus, usePasskeySignIn, useSignIn } from '../../api/queries'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { passkeysSupported } from '../../lib/passkey'
import styles from './AuthPage.module.css'

/** First-run admin creation (`setup`) or sign-in. */
export function AuthPage({ setup }: { setup: boolean }) {
  const signIn = useSignIn(setup)
  const passkey = usePasskeySignIn()
  const passkeys = useAuthStatus().data?.passkeys && passkeysSupported && !setup
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const mismatch = setup && confirm !== '' && confirm !== password
  const error = mismatch ? 'Passwords do not match.' : (signIn.error ?? passkey.error)?.message

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!mismatch) signIn.mutate({ username, password })
  }

  return (
    <main className={styles.page}>
      <form className={styles.card} onSubmit={submit}>
        <div className={styles.logo} aria-hidden="true">
          D
        </div>
        <h1 className={styles.title}>{setup ? 'Create your admin account' : 'Sign in to dockarr'}</h1>
        {setup && <p className="muted">This is the first run. The account you create here manages the whole stack.</p>}

        {passkeys && (
          <>
            <Button variant="primary" disabled={passkey.isPending} onClick={() => passkey.mutate()}>
              {passkey.isPending ? 'Waiting for your device…' : 'Sign in with a passkey'}
            </Button>
            <div className={styles.divider}>or use your password</div>
          </>
        )}

        <Field label="Username">
          <Input
            autoComplete="username"
            autoFocus={!passkeys}
            required
            minLength={3}
            pattern="[A-Za-z0-9._\-]+"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </Field>
        <Field label={<>Password {setup && <span className="muted">· at least 10 characters</span>}</>}>
          <Input
            type="password"
            autoComplete={setup ? 'new-password' : 'current-password'}
            required
            minLength={setup ? 10 : 1}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        {setup && (
          <Field label="Confirm password">
            <Input
              type="password"
              autoComplete="new-password"
              required
              aria-invalid={mismatch}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
            />
          </Field>
        )}

        {error && (
          <p role="alert" className={styles.error}>
            {error}
          </p>
        )}

        <Button type="submit" variant={passkeys ? 'default' : 'primary'} disabled={signIn.isPending}>
          {signIn.isPending ? 'Working…' : setup ? 'Create account' : 'Sign in'}
        </Button>
      </form>
    </main>
  )
}
