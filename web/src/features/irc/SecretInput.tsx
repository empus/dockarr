import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, TextArea } from '../../components/ui/Field'

/**
 * A secret's field. A saved secret is never sent back: the field says it's
 * set, typing replaces it, and Clear removes it on save.
 */
export function SecretInput({
  label,
  help,
  saved,
  value,
  onChange,
  multiline,
}: {
  label: string
  help?: string
  saved: boolean
  /** undefined keeps the saved value, null clears it */
  value: string | null | undefined
  onChange: (v: string | null | undefined) => void
  multiline?: boolean
}) {
  const placeholder = saved ? 'Saved; type to replace' : ''
  return (
    <div>
      <Field label={label}>
        {value === null ? (
          <span className="muted">Cleared when you save.</span>
        ) : multiline ? (
          <TextArea
            rows={4}
            value={value ?? ''}
            placeholder={placeholder}
            spellCheck={false}
            onChange={(e) => onChange(e.target.value || undefined)}
          />
        ) : (
          <Input
            type="password"
            autoComplete="new-password"
            value={value ?? ''}
            placeholder={placeholder}
            onChange={(e) => onChange(e.target.value || undefined)}
          />
        )}
      </Field>
      {help && <span className={dialog.help}>{help}</span>}
      {saved && (
        <Button size="sm" variant="ghost" onClick={() => onChange(value === null ? undefined : null)}>
          {value === null ? 'Keep it' : 'Clear'}
        </Button>
      )}
    </div>
  )
}
