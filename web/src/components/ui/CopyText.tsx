import { useState, type ReactNode } from 'react'
import { Button } from './Button'
import { Icon } from './Icon'
import styles from './CopyText.module.css'

/** Copies text, also where the clipboard API is missing: a plain-HTTP page
 *  on the LAN isn't a secure context. */
async function copy(text: string) {
  if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text)
  const el = document.createElement('textarea')
  el.value = text
  el.setAttribute('readonly', '')
  el.style.position = 'fixed'
  el.style.opacity = '0'
  document.body.append(el)
  el.select()
  const ok = document.execCommand('copy')
  el.remove()
  if (!ok) throw new Error('copy failed')
}

/** A value to paste elsewhere, with a Copy button. `shown` replaces the text
 *  on screen, e.g. to mark where a password goes. */
export function CopyText({ label, text, shown }: { label: string; text: string; shown?: ReactNode }) {
  const [state, setState] = useState<'copied' | 'failed'>()
  const run = () =>
    copy(text).then(
      () => setState('copied'),
      () => setState('failed'),
    )
  return (
    <div className={styles.row}>
      <span className={styles.label}>{label}</span>
      <code className={styles.value}>{shown ?? text}</code>
      <Button size="sm" aria-label={`Copy ${label}`} tip="Copy" onClick={run} onBlur={() => setState(undefined)}>
        <Icon name="copy" size={14} />
        <span role="status" className={styles.state}>
          {state === 'copied' ? 'Copied' : state === 'failed' ? 'Select and copy it' : 'Copy'}
        </span>
      </Button>
    </div>
  )
}
