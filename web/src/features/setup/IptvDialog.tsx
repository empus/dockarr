import { useState, type FormEvent } from 'react'
import { useAddIptvSource, type NewIptvSource, type SourceKind } from '../../api/livetv'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input } from '../../components/ui/Field'
import { Modal } from '../../components/ui/Modal'
import { Segmented } from '../../components/ui/Segmented'

const kinds: { value: SourceKind; label: string }[] = [
  { value: 'm3u', label: 'M3U playlist' },
  { value: 'xtream', label: 'Xtream Codes' },
  { value: 'epg', label: 'Guide (XMLTV)' },
]

const about: Record<SourceKind, { url: string; help: string; placeholder: string }> = {
  m3u: {
    url: 'Playlist address',
    help: 'The M3U link your provider gave you. If it has your login in it, leave the fields below empty.',
    placeholder: 'http://provider.example/get.php?…',
  },
  xtream: {
    url: 'Server address',
    help: 'The server from your Xtream Codes details, with its port, e.g. http://provider.example:8080.',
    placeholder: 'http://provider.example:8080',
  },
  epg: {
    url: 'Guide address',
    help: 'An XMLTV guide for channels whose playlist has none. Dispatcharr matches it to the channels.',
    placeholder: 'https://example.com/guide.xml',
  },
}

const blank = { name: '', url: '', username: '', password: '', maxStreams: '1' }

/** Adds an M3U playlist, an Xtream Codes login or an XMLTV guide to Dispatcharr. */
export function IptvDialog({ open, onClose, onDone }: { open: boolean; onClose: () => void; onDone: () => void }) {
  return (
    <Modal open={open} onClose={onClose} label="Add an IPTV source" width={560}>
      {/* A fresh form each time it opens. */}
      <AddForm key={String(open)} onClose={onClose} onDone={onDone} />
    </Modal>
  )
}

function AddForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const add = useAddIptvSource()
  const [kind, setKind] = useState<SourceKind>('m3u')
  const [v, setV] = useState(blank)
  const set = (k: keyof typeof blank) => (e: { target: { value: string } }) =>
    setV((c) => ({ ...c, [k]: e.target.value }))
  const login = kind !== 'epg'

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const body: NewIptvSource = { kind, name: v.name.trim(), url: v.url.trim() }
    if (login) {
      body.username = v.username || undefined
      body.password = v.password || undefined
      body.maxStreams = Number(v.maxStreams) || 0
    }
    add.mutate(body, { onSuccess: onDone })
  }

  return (
    <form className={dialog.body} onSubmit={submit}>
      <h2 className={dialog.title}>Add an IPTV source</h2>
      <Segmented label="Kind of source" value={kind} options={kinds} onChange={setKind} />
      <div className={dialog.fields}>
        <Field label="Name">
          <Input
            data-autofocus
            required
            maxLength={100}
            value={v.name}
            onChange={set('name')}
            placeholder="My provider"
          />
        </Field>
        <Field
          label={
            <>
              {about[kind].url}
              <span className={dialog.help}>{about[kind].help}</span>
            </>
          }
        >
          <Input
            required
            type="url"
            autoComplete="off"
            value={v.url}
            onChange={set('url')}
            placeholder={about[kind].placeholder}
          />
        </Field>
        {login && (
          <>
            <Field label={kind === 'xtream' ? 'Username' : 'Username (if your playlist needs one)'}>
              <Input autoComplete="off" required={kind === 'xtream'} value={v.username} onChange={set('username')} />
            </Field>
            <Field label={kind === 'xtream' ? 'Password' : 'Password (if your playlist needs one)'}>
              <Input
                type="password"
                autoComplete="new-password"
                required={kind === 'xtream'}
                value={v.password}
                onChange={set('password')}
              />
            </Field>
            <Field
              label={
                <>
                  Channels at once
                  <span className={dialog.help}>
                    How many channels your plan lets you watch at the same time; 0 for no limit. Plex gets this many
                    tuners.
                  </span>
                </>
              }
            >
              <Input type="number" min={0} max={100} step={1} value={v.maxStreams} onChange={set('maxStreams')} />
            </Field>
          </>
        )}
      </div>
      <p className={dialog.info}>
        {login && 'Your login goes straight to Dispatcharr; dockarr never keeps or shows it. '}
        Dispatcharr reads it straight away. Then choose which channels to show in Dispatcharr, and register in Plex
        again.
      </p>
      {add.error && (
        <p role="alert" className={dialog.error}>
          {add.error.message}
        </p>
      )}
      <div className={dialog.actions}>
        <Button variant="ghost" onClick={onClose} disabled={add.isPending}>
          Cancel
        </Button>
        <Button variant="primary" type="submit" disabled={add.isPending}>
          {add.isPending ? 'Adding…' : 'Add source'}
        </Button>
      </div>
    </form>
  )
}
