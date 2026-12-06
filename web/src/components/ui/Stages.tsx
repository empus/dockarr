import type { ReactNode } from 'react'
import styles from './Stages.module.css'

export type StageState = 'done' | 'current' | 'todo'

/** A numbered list of stages: what to do, in order. */
export function Stages({ children }: { children: ReactNode }) {
  return <ol className={styles.stages}>{children}</ol>
}

/** One stage: done ones show a tick, the current one is highlighted. Later
 *  stages stay usable, just quieter. */
export function Stage({ title, state, children }: { title: ReactNode; state: StageState; children?: ReactNode }) {
  return (
    <li className={styles.stage} data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
      <h3 className={styles.title}>
        {title}
        {state === 'done' && <span className="sr-only"> (done)</span>}
      </h3>
      {children}
    </li>
  )
}

/** The state of each stage, given whether it's done: the first one not done
 *  is current. */
export function stageStates(done: boolean[]): StageState[] {
  const current = done.indexOf(false)
  return done.map((d, i) => (d ? 'done' : i === current ? 'current' : 'todo'))
}
