import { useEffect, useMemo, useState, type FormEvent } from 'react'
import {
  useAddIndexer,
  useIndexerDefs,
  useIndexerForm,
  useIndexerSettings,
  useUpdateIndexer,
  type IndexerField,
  type IndexerForm,
} from '../../api/indexers'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import styles from './IndexerDialog.module.css'

export type Protocol = 'torrent' | 'usenet'

const protocols: { value: Protocol; label: string }[] = [
  { value: 'torrent', label: 'Torrent trackers' },
  { value: 'usenet', label: 'Usenet indexers (NZB)' },
]

/**
 * Adds an indexer (pick torrent or Usenet, pick one from Prowlarr's list,
 * fill in its fields) or edits one (editing is the given indexer ID).
 */
export function IndexerDialog({
  open,
  editing,
  protocol: initial,
  onClose,
  onDone,
}: {
  open: boolean
  editing: number | null
  /** The kind to list first when adding. */
  protocol: Protocol
  onClose: () => void
  onDone: () => void
}) {
  const [picked, setPicked] = useState<string | null>(null)
  const [protocol, setProtocol] = useState<Protocol>(initial)
  useEffect(() => setProtocol(initial), [initial, open])
  const close = () => {
    setPicked(null)
    onClose()
  }
  const done = () => {
    setPicked(null)
    onDone()
  }
  return (
    <Modal open={open} onClose={close} label={editing !== null ? 'Edit indexer' : 'Add indexer'} width={640}>
      {editing !== null ? (
        <EditForm id={editing} onBack={close} onDone={done} />
      ) : picked ? (
        <AddForm id={picked} onBack={() => setPicked(null)} onDone={done} />
      ) : (
        <Picker protocol={protocol} onProtocol={setProtocol} onPick={setPicked} onCancel={close} />
      )}
    </Modal>
  )
}

function Picker({
  protocol,
  onProtocol,
  onPick,
  onCancel,
}: {
  protocol: Protocol
  onProtocol: (p: Protocol) => void
  onPick: (id: string) => void
  onCancel: () => void
}) {
  const { data: defs = [], error, isLoading } = useIndexerDefs(true)
  const [q, setQ] = useState('')
  const custom = defs.find((d) => d.custom && d.protocol === protocol)
  const shown = useMemo(() => {
    const s = q.trim().toLowerCase()
    return defs.filter(
      (d) =>
        !d.custom &&
        d.protocol === protocol &&
        (!s || d.name.toLowerCase().includes(s) || d.description.toLowerCase().includes(s)),
    )
  }, [defs, q, protocol])

  return (
    <div className={dialog.body}>
      <h2 className={dialog.title}>Add an indexer</h2>
      <Segmented label="Kind of indexer" value={protocol} options={protocols} onChange={onProtocol} />
      <p className={styles.desc}>
        {protocol === 'torrent'
          ? 'Private trackers you have an account with. Downloads go through qBittorrent, behind the VPN.'
          : 'Usenet indexers you have an account with. Downloads go through SABnzbd and your Usenet provider.'}
      </p>
      {custom && (
        <button type="button" className={styles.custom} onClick={() => onPick(custom.id)}>
          <span className={styles.name}>+ Add your own {protocol === 'torrent' ? 'tracker' : 'Usenet indexer'}</span>
          <span className={styles.desc}>
            Not in Prowlarr's list? Add any site with a {protocol === 'torrent' ? 'Torznab' : 'Newznab'} API by its
            name, address and API key.
          </span>
        </button>
      )}
      <Field label={protocol === 'torrent' ? "Or search Prowlarr's trackers" : "Or search Prowlarr's Usenet indexers"}>
        <Input
          autoFocus
          data-autofocus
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
        <ul className={styles.list} aria-label="Indexers">
          {shown.slice(0, 100).map((d) => (
            <li key={d.id}>
              <button type="button" className={styles.option} onClick={() => onPick(d.id)}>
                <span className={styles.name}>{d.name}</span>
                <span className={styles.desc}>{[d.language, d.description].filter(Boolean).join(' · ')}</span>
              </button>
            </li>
          ))}
          {shown.length > 100 && <li className="muted">{shown.length - 100} more; type to narrow the list.</li>}
          {shown.length === 0 && <li className="muted">Nothing matches “{q}”.</li>}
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

function AddForm({ id, onBack, onDone }: { id: string; onBack: () => void; onDone: () => void }) {
  const { data: form, error } = useIndexerForm(id)
  const add = useAddIndexer()
  return (
    <IndexerFields
      form={form}
      loadError={error?.message}
      saving={add.isPending}
      saveError={add.error?.message}
      submitLabel="Add and test"
      onBack={onBack}
      onSubmit={(values) => form && add.mutate({ definition: form.id, values }, { onSuccess: onDone })}
    />
  )
}

function EditForm({ id, onBack, onDone }: { id: number; onBack: () => void; onDone: () => void }) {
  const { data: form, error } = useIndexerSettings(id)
  const update = useUpdateIndexer()
  return (
    <IndexerFields
      form={form}
      loadError={error?.message}
      saving={update.isPending}
      saveError={update.error?.message}
      submitLabel="Save and test"
      onBack={onBack}
      onSubmit={(values) => update.mutate({ id, values }, { onSuccess: onDone })}
    />
  )
}

/** An indexer's fields, for adding or editing. */
function IndexerFields({
  form,
  loadError,
  saving,
  saveError,
  submitLabel,
  onBack,
  onSubmit,
}: {
  form?: IndexerForm
  loadError?: string
  saving: boolean
  saveError?: string
  submitLabel: string
  onBack: () => void
  onSubmit: (values: Record<string, unknown>) => void
}) {
  const [values, setValues] = useState<Record<string, unknown>>({})
  useEffect(() => {
    if (form) setValues(Object.fromEntries(form.fields.filter((f) => f.type !== 'info').map((f) => [f.name, f.value])))
  }, [form])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    onSubmit(values)
  }
  if (loadError) {
    return (
      <div className={dialog.body}>
        <p role="alert" className={styles.error}>
          {loadError}
        </p>
        <div className={dialog.actions}>
          <Button onClick={onBack}>Back</Button>
        </div>
      </div>
    )
  }
  if (!form) return <div className={dialog.body}>Loading…</div>

  const usenet = form.protocol === 'usenet'
  return (
    <form className={dialog.body} onSubmit={submit}>
      <h2 className={dialog.title}>{form.name}</h2>
      {form.description && <p className={styles.desc}>{form.description}</p>}
      <p className={styles.info}>
        {usenet
          ? 'Copy the API key from your account on the indexer’s site, usually under your profile or API settings.'
          : 'Check the values before saving: each try signs in to the site, and trackers lock you out after a few failed logins.'}
        {!usenet &&
          form.fields.some((f) => f.type === 'secret' && !/password/i.test(f.label)) &&
          " A pass key, API key or RSS key isn't your password. Copy it from your account on the site, usually your profile or security settings."}
      </p>
      {form.unsupported ? (
        <p role="alert" className={styles.error}>
          {form.unsupported}
        </p>
      ) : (
        <div className={styles.fields}>
          {form.fields.map((f) => (
            <IndexerInput
              key={f.name}
              f={f}
              value={values[f.name]}
              onChange={(v) => setValues((cur) => ({ ...cur, [f.name]: v }))}
            />
          ))}
        </div>
      )}
      {saveError && (
        <p role="alert" className={styles.error}>
          {saveError}
        </p>
      )}
      {saving && (
        <p className="muted">
          Prowlarr is testing {form.name}, then syncing it to Sonarr and Radarr. This can take a minute.
        </p>
      )}
      <div className={dialog.actions}>
        <Button variant="ghost" onClick={onBack} disabled={saving}>
          Back
        </Button>
        {!form.unsupported && (
          <Button variant="primary" type="submit" disabled={saving}>
            {saving ? 'Testing…' : submitLabel}
          </Button>
        )}
      </div>
    </form>
  )
}

/** One field of an indexer, typed by Prowlarr's definition. Select values are sent back as Prowlarr gave them. */
function IndexerInput({ f, value, onChange }: { f: IndexerField; value: unknown; onChange: (v: unknown) => void }) {
  const options = f.options ?? []
  const label = (
    <>
      {f.label}
      {f.saved && <span className="muted"> · saved</span>}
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
            {...(f.name === '_priority' ? { min: 1, max: 25, step: 1 } : { step: 'any' })}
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
            placeholder={f.saved ? 'Saved. Type to replace it' : undefined}
            value={typeof value === 'string' ? value : ''}
            onChange={(e) => onChange(e.target.value)}
          />
        </Field>
      )
  }
}
