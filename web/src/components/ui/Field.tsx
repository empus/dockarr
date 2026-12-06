import type { InputHTMLAttributes, ReactNode } from 'react'
import styles from './Field.module.css'

/** A labelled form control: the label wraps its input, so clicking it focuses the input. */
export function Field({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <label className={styles.field}>
      <span>{label}</span>
      {children}
    </label>
  )
}

export function Input({ className, ...rest }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={[styles.input, className].filter(Boolean).join(' ')} {...rest} />
}
