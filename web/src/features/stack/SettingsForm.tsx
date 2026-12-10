import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import type { SettingView } from '../../api/stack'
import { useRole } from '../../api/useRole'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Field, Input, Select } from '../../components/ui/Field'
import { Locked } from '../../components/ui/Locked'
import { Notice } from '../../components/ui/Notice'
import { Switch } from '../../components/ui/Switch'
import { ListField } from './ListField'
import { savedValues, visible, warnsOff } from './settings'
import { TrackerLimitsField } from './TrackerLimitsField'
import styles from './SettingsForm.module.css'

/**
 * Edits catalog settings of any type. Only changed values are saved; an empty
 * value resets to the default. Secrets are never shown: typing replaces one.
 * Settings that don't apply to the values chosen (their `when`) are hidden;
 * all is the service's whole set, when the form shows only some of them.
 * A switch with a confirmOff asks before turning off, and warns while off.
 * note shows under the fields, given the values being edited. Only admins
 * may change settings; others see them read-only.
 */
export function SettingsForm({
  settings,
  all = settings,
  onSave,
  saving,
  error,
  note,
}: {
  settings: SettingView[]
  all?: SettingView[]
  onSave: (values: Record<string, string>) => void
  saving: boolean
  error?: string
  note?: (values: Record<string, string>) => ReactNode
}) {
  const serverState = JSON.stringify(settings.map((s) => [s.key, s.value, s.isSet]))
  const initial = useMemo(
    () => Object.fromEntries(settings.map((s) => [s.key, s.type === 'secret' ? '' : s.value])),
    // Reset only when the saved values change, not on every refetch.
    [serverState],
  )
  const [draft, setDraft] = useState(initial)
  useEffect(() => setDraft(initial), [initial])
  const [confirm, setConfirm] = useState<SettingView | null>(null)
  const { canAdmin } = useRole()

  const values = { ...savedValues(all), ...draft }
  const shown = settings.filter((s) => visible(s, values))
  const changed = Object.fromEntries(Object.entries(draft).filter(([k, v]) => v !== initial[k]))
  const dirty = Object.keys(changed).length > 0
  const set = (k: string, v: string) => setDraft((d) => ({ ...d, [k]: v }))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (dirty) onSave(changed)
  }

  return (
    <form className={styles.form} onSubmit={submit}>
      <Locked locked={!canAdmin}>
        <div className={styles.grid}>
          {shown.map((s) => (
            <SettingField
              key={s.key}
              s={s}
              value={draft[s.key] ?? ''}
              onChange={(v) =>
                s.confirmOff && v === 'false' && draft[s.key] !== 'false' ? setConfirm(s) : set(s.key, v)
              }
              onClear={() => onSave({ [s.key]: '' })}
            />
          ))}
        </div>
      </Locked>
      {note?.(values)}
      {error && (
        <p role="alert" className={styles.error}>
          {error}
        </p>
      )}
      {canAdmin && (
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
      )}
      <ConfirmOff setting={confirm} onConfirm={(s) => set(s.key, 'false')} onClose={() => setConfirm(null)} />
    </form>
  )
}

/** Asks before turning off a switch that protects something. */
export function ConfirmOff({
  setting,
  title,
  onConfirm,
  onClose,
}: {
  setting: SettingView | null
  title?: string
  onConfirm: (s: SettingView) => void
  onClose: () => void
}) {
  return (
    <ConfirmDialog
      open={setting !== null}
      title={title || `Turn off “${setting?.label ?? ''}”?`}
      confirmLabel="Turn off"
      tone="warn"
      onConfirm={() => setting && onConfirm(setting)}
      onClose={onClose}
    >
      <p className="muted">{setting?.confirmOff}</p>
    </ConfirmDialog>
  )
}

/** The standing warning of a switch that's off. */
export function OffWarning({ s }: { s: SettingView }) {
  return (
    <Notice tone="warn">
      <p>{s.confirmOff}</p>
    </Notice>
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
  if (s.type === 'list') return <ListField s={s} value={value} onChange={onChange} />
  if (s.type === 'trackerlimits') return <TrackerLimitsField s={s} value={value} onChange={onChange} />
  if (s.type === 'bool') {
    return (
      <div className={styles.field}>
        <Switch label={s.label} checked={value === 'true'} onChange={(e) => onChange(String(e.target.checked))} />
        {s.help && <p className={styles.help}>{s.help}</p>}
        {warnsOff(s, value) && <OffWarning s={s} />}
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
          <Select
            label={s.label}
            value={value}
            options={(s.options ?? []).map((o) => ({ value: o, label: s.optionLabels?.[o] ?? o }))}
            onChange={onChange}
          />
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
