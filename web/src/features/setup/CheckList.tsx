import type { SetupCheck } from '../../api/setup'
import { Led, type Tone } from '../../components/ui/Led'
import styles from './CheckList.module.css'

const tones: Record<SetupCheck['status'], Tone> = { ok: 'ok', warn: 'warn', fail: 'err', skip: 'off' }

/** Results of a step's checks. */
export function CheckList({ checks }: { checks: SetupCheck[] }) {
  return (
    <ul className={styles.list}>
      {checks.map((c) => (
        <li key={c.id} className={styles.item}>
          <Led tone={tones[c.status]} label={c.status} />
          <div>
            <div className={styles.label}>{c.label}</div>
            {c.detail && <div className={styles.detail}>{c.detail}</div>}
          </div>
        </li>
      ))}
    </ul>
  )
}
