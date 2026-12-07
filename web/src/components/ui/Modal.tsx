import { useEffect, useRef, type ReactNode } from 'react'
import styles from './Modal.module.css'

/** Native <dialog> modal: focus trapping, Escape and backdrop click to close.
 *  An element marked data-autofocus gets focus when it opens. */
export function Modal({
  open,
  onClose,
  label,
  children,
  width = 640,
}: {
  open: boolean
  onClose: () => void
  label: string
  children: ReactNode
  width?: number
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) {
      d.showModal()
      // React's autoFocus runs before the dialog is shown, when nothing in it
      // can take focus, so focus the marked element once it's open.
      d.querySelector<HTMLElement>('[data-autofocus]')?.focus()
    }
    if (!open && d.open) d.close()
  }, [open])

  return (
    <dialog
      ref={ref}
      className={styles.dialog}
      style={{ width: `min(${width}px, calc(100vw - 32px))` }}
      aria-label={label}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && onClose()}
    >
      {open && children}
    </dialog>
  )
}
