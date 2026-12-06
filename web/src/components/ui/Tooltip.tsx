import * as RT from '@radix-ui/react-tooltip'
import type { ReactNode } from 'react'
import { displayKeys } from '../../lib/hotkeys'
import styles from './Tooltip.module.css'

export const TooltipProvider = RT.Provider

/** Hover/focus tooltip that can show a shortcut next to its text. */
export function Tooltip({
  content,
  keys,
  children,
}: {
  content: ReactNode
  keys?: string
  children: ReactNode
}) {
  return (
    <RT.Root>
      <RT.Trigger asChild>{children}</RT.Trigger>
      <RT.Portal>
        <RT.Content className={styles.tip} sideOffset={6}>
          {content}
          {keys && <span className={styles.key}>{displayKeys(keys)}</span>}
        </RT.Content>
      </RT.Portal>
    </RT.Root>
  )
}
