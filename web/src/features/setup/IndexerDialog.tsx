import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import {
  useAddIndexer,
  useIndexerDefs,
  useIndexerForm,
  useIndexerSettings,
  useUpdateIndexer,
  type IndexerDef,
  type IndexerField,
  type IndexerForm,
} from '../../api/indexers'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { Notice } from '../../components/ui/Notice'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import styles from './IndexerDialog.module.css'

/** The kinds of indexer to pick from: private or public torrent trackers, or Usenet indexers. */
export type Kind = 'private' | 'public' | 'usenet'

const kinds: { value: Kind; label: string }[] = [
  { value: 'private', label: 'Private trackers' },
  { value: 'public', label: 'Public trackers' },
  { value: 'usenet', label: 'Usenet indexers (NZB)' },
]

const kindOf = (d: IndexerDef): Kind => (d.protocol === 'usenet' ? 'usenet' : d.public ? 'public' : 'private')

/**
 * Adds an indexer (pick a kind, pick one from Prowlarr's list, fill in its
 * fields) or edits one (editing is the given indexer ID). vpn says
 * qBittorrent goes through the VPN; public trackers warn when it doesn't.
 */
export function IndexerDialog({
  open,
  editing,
  kind: initial,
  vpn,
  onClose,
  onDone,
}: {
  open: boolean
  editing: number | null
  /** The kind to list first when adding. */
  kind: Kind
  vpn: boolean
  onClose: () => void
  onDone: () => void
}) {
  const [picked, setPicked] = useState<string | null>(null)
  const [kind, setKind] = useState<Kind>(initial)
  useEffect(() => setKind(initial), [initial, open])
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
        <AddForm id={picked} vpn={vpn} onBack={() => setPicked(null)} onDone={done} />
      ) : (
        <Picker kind={kind} vpn={vpn} onKind={setKind} onPick={setPicked} onCancel={close} />
      )}
    </Modal>
  )
}

/** Warns, before a public tracker is added, that qBittorrent isn't behind the VPN. */
function NoVpnWarning() {
  return (
    <Notice tone="warn">
      <p>
        qBittorrent doesn't go through the VPN, so everyone sharing a public torrent sees your own IP address. Route it
        through the VPN in the VPN step before adding a public tracker.
      </p>
    </Notice>
  )
}

function Picker({
  kind,
  vpn,
  onKind,
  onPick,
  onCancel,
}: {
  kind: Kind
  vpn: boolean
  onKind: (k: Kind) => void
  onPick: (id: string) => void
  onCancel: () => void
}) {
  const { data: defs = [], error, isLoading } = useIndexerDefs(true)
  const [q, setQ] = useState('')
  const protocol = kind === 'usenet' ? 'usenet' : 'torrent'
  const custom = kind !== 'public' ? defs.find((d) => d.custom && d.protocol === protocol) : undefined
  const shown = useMemo(() => {
    const s = q.trim().toLowerCase()
    return defs.filter(
      (d) =>
        !d.custom &&
        kindOf(d) === kind &&
        (!s || d.name.toLowerCase().includes(s) || d.description.toLowerCase().includes(s)),
    )
  }, [defs, q, kind])

  return (
    <div className={dialog.body}>
      <h2 className={dialog.title}>Add an indexer</h2>
      <Segmented label="Kind of indexer" value={kind} options={kinds} onChange={onKind} />
      <p className={styles.desc}>
        {kind === 'private'
          ? 'Private trackers you have an account with. Downloads go through qBittorrent, behind the VPN.'
          : kind === 'public'
            ? 'Open to anyone, no account needed. They have more fakes and malware than private trackers, so prefer those when they have the release; Sonarr and Radarr pick them last. That’s fine while qBittorrent goes through the VPN, which hides your IP address.'
            : 'Usenet indexers you have an account with. Downloads go through SABnzbd and your Usenet provider.'}
      </p>
      {kind === 'public' && !vpn && <NoVpnWarning />}
      {custom && (
        <button type="button" className={styles.custom} onClick={() => onPick(custom.id)}>
          <span className={styles.name}>+ Add your own {protocol === 'torrent' ? 'tracker' : 'Usenet indexer'}</span>
          <span className={styles.desc}>
            Not in Prowlarr's list? Add any site with a {protocol === 'torrent' ? 'Torznab' : 'Newznab'} API by its
            name, address and API key.
          </span>
        </button>
      )}
      <Field
        label={
          kind === 'usenet'
            ? "Or search Prowlarr's Usenet indexers"
            : kind === 'public'
              ? "Search Prowlarr's public trackers"
              : "Or search Prowlarr's trackers"
        }
      >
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
        <p role="alert" className={dialog.error}>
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

function AddForm({ id, vpn, onBack, onDone }: { id: string; vpn: boolean; onBack: () => void; onDone: () => void }) {
  const { data: form, error } = useIndexerForm(id)
  const add = useAddIndexer()
  return (
    <IndexerFields
      form={form}
      warning={form?.public && !vpn ? <NoVpnWarning /> : undefined}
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
  warning,
  loadError,
  saving,
  saveError,
  submitLabel,
  onBack,
  onSubmit,
}: {
  form?: IndexerForm
  /** Shown above the fields, e.g. that a public tracker isn't behind the VPN. */
  warning?: ReactNode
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
        <p role="alert" className={dialog.error}>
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
      <p className={dialog.info}>
        {usenet
          ? 'Copy the API key from your account on the indexer’s site, usually under your profile or API settings.'
          : form.public
            ? 'A public tracker needs no account. Prowlarr tests that it answers before adding it.'
            : 'Check the values before saving: each try signs in to the site, and trackers lock you out after a few failed logins.'}
        {!usenet &&
          form.fields.some((f) => f.type === 'secret' && !/password/i.test(f.label)) &&
          " A pass key, API key or RSS key isn't your password. Copy it from your account on the site, usually your profile or security settings."}
      </p>
      {warning}
      {form.unsupported ? (
        <p role="alert" className={dialog.error}>
          {form.unsupported}
        </p>
      ) : (
        <div className={dialog.fields}>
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
        <p role="alert" className={dialog.error}>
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
      {f.help && <span className={dialog.help}>{f.help}</span>}
    </>
  )
  switch (f.type) {
    case 'info':
      return <p className={dialog.info}>{String(f.value ?? '')}</p>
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
            label={f.label}
            value={String(options.findIndex((o) => o.value === value))}
            options={options.map((o, i) => ({ value: String(i), label: o.name }))}
            onChange={(i) => onChange(options[Number(i)]?.value)}
          />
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
