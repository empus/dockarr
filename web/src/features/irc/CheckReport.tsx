import type { CheckResult } from '../../api/irc'
import { Led } from '../../components/ui/Led'
import styles from './BotForm.module.css'

/** What a connection test found, step by step. */
export function CheckReport({ result }: { result: CheckResult }) {
  return (
    <div className={styles.report} role="status">
      <p className={styles.reportHead}>
        <Led tone={result.ok ? 'ok' : 'err'} label={result.ok ? 'passed' : 'failed'} />
        {result.ok ? 'The connection works.' : 'The connection test found a problem.'}
      </p>
      <ul className={styles.steps}>
        {result.steps.map((s) => (
          <li key={s.name}>
            <Led tone={s.ok ? 'ok' : 'err'} label={s.ok ? 'ok' : 'failed'} />
            <strong>{s.name}</strong> <span className="muted">{s.detail}</span>
          </li>
        ))}
      </ul>
      {result.notes.map((n) => (
        <p key={n} className="muted">
          {n}
        </p>
      ))}
    </div>
  )
}
