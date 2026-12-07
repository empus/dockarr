import { useRef, type KeyboardEvent } from 'react'
import styles from './Segmented.module.css'

/** Segmented control: a radio group styled as joined buttons. The chosen one
 *  is filled (none when value matches no option); arrow keys move between them. */
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  className,
}: {
  label: string
  value: T
  options: { value: T; label: string }[]
  onChange: (v: T) => void
  className?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const move = (e: KeyboardEvent) => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]
    if (!step) return
    e.preventDefault()
    const at = options.findIndex((o) => o.value === value)
    const i = at < 0 ? 0 : (at + step + options.length) % options.length
    onChange(options[i].value)
    ref.current?.querySelectorAll('button')[i]?.focus()
  }
  return (
    <div
      ref={ref}
      role="radiogroup"
      aria-label={label}
      className={className ? `${styles.group} ${className}` : styles.group}
      onKeyDown={move}
    >
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          tabIndex={value === o.value || (i === 0 && !options.some((x) => x.value === value)) ? 0 : -1}
          className={styles.option}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}
