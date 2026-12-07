import type { ReactNode } from 'react'
import type { MediaPreview, MediaRef } from '../../api/media'
import { Icon } from '../../components/ui/Icon'
import { useOpenMedia } from './useOpenMedia'
import styles from './MediaButton.module.css'

/**
 * Opens an item's details panel: wrap a title, or a poster and its title.
 * Put a MediaEye inside to show the hover cue. Without a className it lays
 * out its children in a row. A decorative button (a poster
 * beside a title that's already a button) is left out of the tab order.
 */
export function MediaButton({
  item,
  preview,
  className,
  decorative = false,
  children,
}: {
  item: MediaRef
  preview: MediaPreview
  className?: string
  decorative?: boolean
  children: ReactNode
}) {
  const open = useOpenMedia()
  return (
    <button
      type="button"
      className={`${styles.trigger} ${className ?? styles.inline}`}
      title="Show details"
      onClick={() => open(item, preview)}
      {...(decorative ? { tabIndex: -1, 'aria-hidden': true } : {})}
    >
      {children}
    </button>
  )
}

/** The eye that appears on hover or focus: beside a title, or over a poster. */
export function MediaEye({ overlay = false }: { overlay?: boolean }) {
  return overlay ? (
    <span className={styles.overlay} aria-hidden="true">
      <Icon name="eye" size={18} />
      Details
    </span>
  ) : (
    <span className={styles.eye} aria-hidden="true">
      <Icon name="eye" size={13} />
    </span>
  )
}

/** A poster with the eye over it. */
export function PosterEye({ children }: { children: ReactNode }) {
  return (
    <span className={styles.poster}>
      {children}
      <MediaEye overlay />
    </span>
  )
}
