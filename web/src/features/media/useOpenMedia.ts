import { createContext, useContext } from 'react'
import type { MediaPreview, MediaRef } from '../../api/media'

export type OpenMedia = (item: MediaRef, preview: MediaPreview) => void

export const MediaContext = createContext<OpenMedia>(() => {})

/** Opens an item's details panel. */
export function useOpenMedia() {
  return useContext(MediaContext)
}
