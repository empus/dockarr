import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { useAddIndexer, useIndexerDefs, useIndexerForm, type IndexerField } from '../../api/indexers'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { Switch } from '../../components/ui/Switch'
import styles from './AddIndexerDialog.module.css'

/** Pick a private tracker from Prowlarr's list, fill in its fields, and add it. */
export function AddIndexerDialog({ open, onClose, onAdded }: { open: boolean; onClose: () => void; onAdded: () => void }) {
  const [picked, setPicked] = useState<string | null>(null)
  const close = () => {
    setPicked(null)
    onClose()
  }
  return (
    <Modal open={open} onClose={close} label="Add indexer" width={640}>
      {picked ? (
        <TrackerForm
          id={picked}
          onBack={() => setPicked(null)}
          onAdded={() => {
            setPicked(null)
            onAdded()
          }}
        />
      ) : (
        <TrackerPicker onPick={setPicked} onCancel={close} />
      )}
    </Modal>
  )
}

function TrackerPicker({ onPick, onCancel }: { onPick: (id: string) => void; onCancel: () => void }) {
  const { data: defs = [], error, isLoading } = useIndexerDefs(true)
  const [q, setQ] = useState('')
  const shown = useMemo(() => {
    const s = q.trim().toLowerCase()
    return defs.filter((d) => !s || d.name.toLowerCase().includes(s) || d.description.toLowerCase().includes(s))
  }, [defs, q])

  return (
    <div className={dialog.body}>
      <h2 className={dialog.title}>Add a private tracker</h2>
      <Field label="Search Prowlarr's trackers">
        <Input
          autoFocus
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && shown.length === 1 && onPick(shown[0].id)}
          placeholder="Name or description"
        />
      </Field>
      {error ? (
        <p role="alert" className={styles.error}>
          {error.message}
        </p>
      ) : isLoading ? (
        <p className="muted">Loading Prowlarr's list…</p>
      ) : (
        <ul className={styles.list} aria-label="Trackers">
          {shown.slice(0, 100).map((d) => (
            <li key={d.id}>
              <button type="button" className={styles.option} onClick={() => onPick(d.id)}>
                <span className={styles.name}>{d.name}</span>
                <span className={styles.desc}>
                  {d.language} · {d.description}
                </span>
              </button>
            </li>
          ))}
          {shown.length > 100 && <li className="muted">{shown.length - 100} more; type to narrow the list.</li>}
          {shown.length === 0 && <li className="muted">No tracker matches “{q}”.</li>}
        </ul>
      )}
      <div className={dialog.actions}>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </div>
  )
}

function TrackerForm({ id, onBack, onAdded }: { id: string; onBack: () => void; onAdded: () => void }) {
  const { data: form, error } = useIndexerForm(id)
  const add = useAddIndexer()
  const [values, setValues] = useState<Record<string, unknown>>({})
  useEffect(() => {
    if (form) setValues(Object.fromEntries(form.fields.filter((f) => f.type !== 'info').map((f) => [f.name, f.value])))
  }, [form])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (form) add.mutate({ definition: form.id, values }, { onSuccess: onAdded })
  }
  if (error) {
    return (
      <div className={dialog.body}>
        <p role="alert" className={styles.error}>
          {error.message}
        </p>
        <div className={dialog.actions}>
          <Button onClick={onBack}>Back</Button>
        </div>
      </div>
    )
  }
  if (!form) return <div className={dialog.body}>Loading…</div>

  return (
    <form className={dialog.body} onSubmit={submit}>
      <h2 className={dialog.title}>{form.name}</h2>
      <p className={styles.desc}>{form.description}</p>
      <p className={styles.info}>
        Check the values before adding: each try signs in to the site, and trackers lock you out after a few failed
        logins.
        {form.fields.some((f) => f.type === 'secret' && !/password/i.test(f.label)) &&
          " A pass key, API key or RSS key isn't your password. Copy it from your account on the site, usually your profile or security settings."}
      </p>
      {form.unsupported ? (
        <p role="alert" className={styles.error}>
          {form.unsupported}
        </p>
      ) : (
        <div className={styles.fields}>
          {form.fields.map((f) => (
            <TrackerField
              key={f.name}
              f={f}
              value={values[f.name]}
              onChange={(v) => setValues((cur) => ({ ...cur, [f.name]: v }))}
            />
          ))}
        </div>
      )}
      {add.error && (
        <p role="alert" className={styles.error}>
          {add.error.message}
        </p>
      )}
      {add.isPending && (
        <p className="muted">
          Prowlarr is signing in to {form.name} to test it, then syncing it to Sonarr and Radarr. This can take a minute.
        </p>
      )}
      <div className={dialog.actions}>
        <Button variant="ghost" onClick={onBack} disabled={add.isPending}>
          Back
        </Button>
        {!form.unsupported && (
          <Button variant="primary" type="submit" disabled={add.isPending}>
            {add.isPending ? 'Testing…' : 'Add and test'}
          </Button>
        )}
      </div>
    </form>
  )
}

/** One field of a tracker, typed by Prowlarr's definition. Select values are sent back as Prowlarr gave them. */
function TrackerField({ f, value, onChange }: { f: IndexerField; value: unknown; onChange: (v: unknown) => void }) {
  const options = f.options ?? []
  const label = (
    <>
      {f.label}
      {f.help && <span className={styles.help}>{f.help}</span>}
    </>
  )
  switch (f.type) {
    case 'info':
      return <p className={styles.info}>{String(f.value ?? '')}</p>
    case 'checkbox':
      return <Switch label={f.label} checked={value === true} onChange={(e) => onChange(e.target.checked)} />
    case 'number':
      return (
        <Field label={label}>
          <Input
            type="number"
            step="any"
            value={typeof value === 'number' ? value : ''}
            onChange={(e) => onChange(e.target.value === '' ? null : Number(e.target.value))}
          />
        </Field>
      )
    case 'select':
      return (
        <Field label={label}>
          <Select
            value={String(options.findIndex((o) => o.value === value))}
            onChange={(e) => onChange(options[Number(e.target.value)]?.value)}
          >
            {options.map((o, i) => (
              <option key={i} value={i}>
                {o.name}
              </option>
            ))}
          </Select>
        </Field>
      )
    case 'multiselect': {
      const chosen = Array.isArray(value) ? value : []
      return (
        <fieldset className={styles.multi}>
          <legend>{label}</legend>
          {options.map((o, i) => (
            <Switch
              key={i}
              label={o.name}
              checked={chosen.includes(o.value)}
              onChange={(e) => onChange(e.target.checked ? [...chosen, o.value] : chosen.filter((x) => x !== o.value))}
            />
          ))}
        </fieldset>
      )
    }
    default:
      return (
        <Field label={label}>
          <Input
            type={f.type === 'secret' ? 'password' : 'text'}
            autoComplete="off"
            value={typeof value === 'string' ? value : ''}
            onChange={(e) => onChange(e.target.value)}
          />
        </Field>
      )
  }
}
