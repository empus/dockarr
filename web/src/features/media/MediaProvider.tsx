import { useCallback, useState, type ReactNode } from 'react'
import type { MediaPreview, MediaRef } from '../../api/media'
import { Modal } from '../../components/ui/Modal'
import { MediaPanel } from './MediaPanel'
import { MediaContext } from './useOpenMedia'

/** Holds the one details panel every page opens with useOpenMedia. */
export function MediaProvider({ children }: { children: ReactNode }) {
  const [shown, setShown] = useState<{ item: MediaRef; preview: MediaPreview }>()
  const open = useCallback((item: MediaRef, preview: MediaPreview) => setShown({ item, preview }), [])
  const close = () => setShown(undefined)
  return (
    <MediaContext.Provider value={open}>
      {children}
      <Modal open={!!shown} onClose={close} label={shown ? `${shown.preview.title}: details` : 'Details'} width={720}>
        {shown && <MediaPanel item={shown.item} preview={shown.preview} onClose={close} />}
      </Modal>
    </MediaContext.Provider>
  )
}
