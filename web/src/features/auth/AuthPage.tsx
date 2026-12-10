import { useNavigate } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useAuthStatus, usePasskeySignIn, useSignIn } from '../../api/queries'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { atPasskeyOrigin, passkeysSupported } from '../../lib/passkey'
import styles from './AuthPage.module.css'

/** First-run admin creation (`setup`), which then opens the setup wizard, or sign-in. */
export function AuthPage({ setup }: { setup: boolean }) {
  const signIn = useSignIn(setup)
  const navigate = useNavigate()
  const passkey = usePasskeySignIn()
  const status = useAuthStatus().data
  const passkeys = status?.passkeys && atPasskeyOrigin(status.passkeyOrigin) && passkeysSupported && !setup
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [setupCode, setSetupCode] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const mismatch = setup && confirm !== '' && confirm !== password
  const error = problem ?? (mismatch ? 'Passwords do not match.' : (signIn.error ?? passkey.error)?.message)

  // Checked here rather than by the browser, whose validation popups some browsers never show.
  const check = (): string | null => {
    if (!/^[A-Za-z0-9._-]{3,}$/.test(username))
      return 'Username must be at least 3 characters: letters, digits, dot, dash or underscore.'
    if (setup && password.length < 8) return `Password must be at least 8 characters (it has ${password.length}).`
    if (!password) return 'Enter your password.'
    if (setup && confirm !== password) return 'Passwords do not match.'
    if (setup && !setupCode.trim()) return 'Enter the setup code.'
    return null
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const p = check()
    setProblem(p)
    if (!p)
      signIn.mutate({ username, password, setupCode }, { onSuccess: () => setup && navigate({ to: '/settings' }) })
  }

  return (
    <main className={styles.page}>
      <form className={styles.card} onSubmit={submit} noValidate>
        <div className={styles.logo} aria-hidden="true">
          D
        </div>
        <h1 className={styles.title}>{setup ? 'Create your admin account' : 'Sign in to dockarr'}</h1>
        {setup && <p className="muted">This is the first run. The account you create here manages the whole stack.</p>}

        {setup && (
          <Field
            label={
              <>
                Setup code <span className="muted">· printed by the installer and in dockarr's log</span>
              </>
            }
          >
            <Input
              autoFocus
              autoComplete="off"
              spellCheck={false}
              required
              value={setupCode}
              onChange={(e) => setSetupCode(e.target.value)}
            />
          </Field>
        )}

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
            autoFocus={!passkeys && !setup}
            required
            minLength={3}
            pattern="[A-Za-z0-9._\-]+"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </Field>
        <Field label={<>Password {setup && <span className="muted">· at least 8 characters</span>}</>}>
          <Input
            type="password"
            autoComplete={setup ? 'new-password' : 'current-password'}
            required
            minLength={setup ? 8 : 1}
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
