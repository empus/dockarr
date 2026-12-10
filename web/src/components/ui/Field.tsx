import type { InputHTMLAttributes, ReactNode, TextareaHTMLAttributes } from 'react'
import { Icon } from './Icon'
import { Menu } from './Menu'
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

/** A multi-line Input, e.g. one entry per line. */
export function TextArea({ className, ...rest }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={[styles.input, styles.textarea, className].filter(Boolean).join(' ')} {...rest} />
}

export type Option = { value: string; label: string }

/**
 * A themed drop-down, the size of an Input: a button showing the choice that
 * opens the options (not the browser's own select, so it follows the theme).
 * label names it for screen readers.
 */
export function Select({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: string
  options: Option[]
  onChange: (value: string) => void
}) {
  const current = options.find((o) => o.value === value)?.label ?? value
  return (
    <Menu
      label={`${label}: ${current}`}
      fill
      buttonClass={`${styles.input} ${styles.select}`}
      button={
        <>
          <span className={styles.value}>{current}</span>
          <Icon name="chevron" size={14} />
        </>
      }
      items={options.map((o) => ({ label: o.label, current: o.value === value, onSelect: () => onChange(o.value) }))}
    />
  )
}
