import type { ReactNode } from 'react'
import { Button } from './Button'
import { Modal } from './Modal'
import styles from './Dialog.module.css'

/** Asks before a disruptive action. The confirm button has focus, so Enter confirms and Esc cancels. */
export function ConfirmDialog({
  open,
  title,
  children,
  confirmLabel,
  tone = 'primary',
  onConfirm,
  onClose,
}: {
  open: boolean
  title: string
  children?: ReactNode
  confirmLabel: string
  tone?: 'primary' | 'warn'
  onConfirm: () => void
  onClose: () => void
}) {
  return (
    <Modal open={open} onClose={onClose} label={title} width={460}>
      <div className={styles.body}>
        <h2 className={styles.title}>{title}</h2>
        {children}
        <div className={styles.actions}>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant={tone}
            data-autofocus
            onClick={() => {
              onConfirm()
              onClose()
            }}
          >
            {confirmLabel}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
