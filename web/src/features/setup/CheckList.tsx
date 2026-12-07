import type { ReactNode } from 'react'
import type { SetupCheck } from '../../api/setup'
import { Led, type Tone } from '../../components/ui/Led'
import styles from './CheckList.module.css'

const tones: Record<SetupCheck['status'], Tone> = { ok: 'ok', warn: 'warn', fail: 'err', skip: 'off' }

/** Results of a step's checks, each with fix(check): the button that fixes it, if any. */
export function CheckList({ checks, fix }: { checks: SetupCheck[]; fix?: (c: SetupCheck) => ReactNode }) {
  return (
    <ul className={styles.list}>
      {checks.map((c) => {
        const button = c.status !== 'ok' && fix?.(c)
        return (
          <li key={c.id} className={styles.item}>
            <Led tone={tones[c.status]} label={c.status} />
            <div>
              <div className={styles.label}>{c.label}</div>
              {c.detail && <Detail text={c.detail} />}
              {button && <div className={styles.fix}>{button}</div>}
            </div>
          </li>
        )
      })}
    </ul>
  )
}

/** A check's detail: what works on the first line, then one line per problem. */
function Detail({ text }: { text: string }) {
  const [first, ...rest] = text.split('\n')
  return (
    <>
      <div className={styles.detail}>{first}</div>
      {rest.length > 0 && (
        <ul className={styles.notes}>
          {rest.map((line, i) => (
            <li key={i}>{line}</li>
          ))}
        </ul>
      )}
    </>
  )
}
