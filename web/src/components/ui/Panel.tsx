import type { HTMLAttributes, ReactNode } from 'react'
import styles from './Panel.module.css'

type Props = Omit<HTMLAttributes<HTMLElement>, 'title'> & {
  title: ReactNode
  /** Panel number shown before the title; also its focus shortcut. */
  index?: number
  tone?: 'default' | 'accent'
}

/** Bordered section with its title set into the top border. */
export function Panel({ title, index, tone = 'default', className, children, ...rest }: Props) {
  return (
    <section
      className={[styles.panel, tone === 'accent' && styles.accent, className].filter(Boolean).join(' ')}
      tabIndex={index ? -1 : undefined}
      data-panel={index}
      {...rest}
    >
      <h2 className={styles.title}>
        {index && <b>{index}</b>}
        {title}
      </h2>
      {children}
    </section>
  )
}
