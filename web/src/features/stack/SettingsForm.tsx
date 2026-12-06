import { useEffect, useMemo, useState, type FormEvent } from 'react'
import type { SettingView } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { Field, Input, Select } from '../../components/ui/Field'
import { Switch } from '../../components/ui/Switch'
import styles from './SettingsForm.module.css'

/**
 * Edits catalog settings of any type. Only changed values are saved; an empty
 * value resets to the default. Secrets are never shown: typing replaces one.
 */
export function SettingsForm({
  settings,
  onSave,
  saving,
  error,
}: {
  settings: SettingView[]
  onSave: (values: Record<string, string>) => void
  saving: boolean
  error?: string
}) {
  const serverState = JSON.stringify(settings.map((s) => [s.key, s.value, s.isSet]))
  const initial = useMemo(
    () => Object.fromEntries(settings.map((s) => [s.key, s.type === 'secret' ? '' : s.value])),
    // Reset only when the saved values change, not on every refetch.
    [serverState],
  )
  const [draft, setDraft] = useState(initial)
  useEffect(() => setDraft(initial), [initial])

  const changed = Object.fromEntries(Object.entries(draft).filter(([k, v]) => v !== initial[k]))
  const dirty = Object.keys(changed).length > 0
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (dirty) onSave(changed)
  }

  return (
    <form className={styles.form} onSubmit={submit}>
      <div className={styles.grid}>
        {settings.map((s) => (
          <SettingField
            key={s.key}
            s={s}
            value={draft[s.key] ?? ''}
            onChange={(v) => setDraft((d) => ({ ...d, [s.key]: v }))}
            onClear={() => onSave({ [s.key]: '' })}
          />
        ))}
      </div>
      {error && (
        <p role="alert" className={styles.error}>
          {error}
        </p>
      )}
      <div className={styles.actions}>
        {dirty && (
          <Button variant="ghost" onClick={() => setDraft(initial)}>
            Discard
          </Button>
        )}
        <Button type="submit" variant={dirty ? 'primary' : 'default'} disabled={!dirty || saving}>
          {saving ? 'Saving…' : 'Save'}
        </Button>
      </div>
    </form>
  )
}

function SettingField({
  s,
  value,
  onChange,
  onClear,
}: {
  s: SettingView
  value: string
  onChange: (v: string) => void
  onClear: () => void
}) {
  if (s.generate) {
    return (
      <div className={styles.field}>
        <span className={styles.static}>{s.label}</span>
        <span className="muted">Generated automatically and kept secret.</span>
      </div>
    )
  }
  if (s.type === 'bool') {
    return (
      <div className={styles.field}>
        <Switch label={s.label} checked={value === 'true'} onChange={(e) => onChange(String(e.target.checked))} />
        {s.help && <p className={styles.help}>{s.help}</p>}
      </div>
    )
  }
  const secret = s.type === 'secret'
  const label = (
    <>
      {s.label}
      {s.required && <span className="muted"> · required</span>}
      {secret && s.isSet && <span className={styles.saved}> · saved</span>}
    </>
  )
  return (
    <div className={styles.field}>
      <Field label={label}>
        {s.type === 'enum' ? (
          <Select value={value} onChange={(e) => onChange(e.target.value)}>
            {(s.options ?? []).map((o) => (
              <option key={o}>{o}</option>
            ))}
          </Select>
        ) : (
          <Input
            type={secret ? 'password' : s.type === 'int' ? 'number' : 'text'}
            value={value}
            placeholder={secret ? (s.isSet ? 'Type to replace the saved value' : '') : s.default}
            autoComplete={secret ? 'new-password' : 'off'}
            spellCheck={false}
            onChange={(e) => onChange(e.target.value)}
          />
        )}
      </Field>
      {s.help && <p className={styles.help}>{s.help}</p>}
      {secret && s.isSet && !s.required && (
        <Button size="sm" variant="ghost" className={styles.clear} onClick={onClear}>
          Clear saved value
        </Button>
      )}
    </div>
  )
}
