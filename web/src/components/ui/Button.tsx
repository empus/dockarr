import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { Kbd } from './Kbd'
import { Tooltip } from './Tooltip'
import styles from './Button.module.css'

type Variant = 'default' | 'primary' | 'ghost' | 'warn'
type Size = 'md' | 'sm'

/** Class names for button styling, also usable on links. */
export function buttonClass(variant: Variant = 'default', size: Size = 'md', extra = '') {
  return [styles.button, styles[variant], styles[size], extra].filter(Boolean).join(' ')
}

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant
  size?: Size
  /** Shortcut shown on the button (e.g. 'r'); it is not bound here. */
  shortcut?: string
  /** Tooltip text; for icon-only buttons this should match aria-label. */
  tip?: string
  children?: ReactNode
}

export function Button({ variant, size, shortcut, tip, className, children, ...rest }: Props) {
  const button = (
    <button type="button" className={buttonClass(variant, size, className)} {...rest}>
      {children}
      {shortcut && !tip && <Kbd keys={shortcut} onAccent={variant === 'primary'} />}
    </button>
  )
  return tip ? (
    <Tooltip content={tip} keys={shortcut}>
      {button}
    </Tooltip>
  ) : (
    button
  )
}
