import { useState, type FormEvent } from 'react'
import { useNfsExports, type SetupInput } from '../../api/setup'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { useRole } from '../../api/useRole'
import { Locked } from '../../components/ui/Locked'
import { Notice } from '../../components/ui/Notice'
import styles from './SettingsPage.module.css'

const defaultOptions = '_netdev,nofail,noatime'

/** NAS details for mounting the share on the host, over the chosen protocol. */
export function NasMountForm({
  target,
  mac,
  smb,
  busy,
  onMount,
}: {
  target: string
  mac: boolean
  /** Mount over SMB, with the saved username and password, instead of NFS. */
  smb: boolean
  busy: boolean
  onMount: (input: SetupInput) => void
}) {
  if (smb) return <SmbMountForm target={target} mac={mac} busy={busy} onMount={onMount} />
  return <NfsMountForm target={target} mac={mac} busy={busy} onMount={onMount} />
}

type FormProps = { target: string; mac: boolean; busy: boolean; onMount: (input: SetupInput) => void }

function SmbMountForm({ target, mac, busy, onMount }: FormProps) {
  const [server, setServer] = useState('')
  const [share, setShare] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    onMount({ protocol: 'smb', server: server.trim(), share: share.trim() })
  }

  return (
    <form className={styles.mount} onSubmit={submit}>
      <h3 className={styles.subhead}>{mac ? 'Mount the share from your NAS' : `Mount the share at ${target}`}</h3>
      <p className="muted">
        dockarr signs in with the SMB username and password above. Enter the NAS's address and the share's name as the
        NAS shows it, like <span className="mono">media</span>.
      </p>
      <div className={styles.fields}>
        <Field label="NAS address">
          <Input value={server} onChange={(e) => setServer(e.target.value)} placeholder="192.168.1.20" required />
        </Field>
        <Field label="Share name">
          <Input
            className="mono"
            value={share}
            onChange={(e) => setShare(e.target.value)}
            placeholder="media"
            required
          />
        </Field>
      </div>
      <div className={styles.row}>
        <Button type="submit" variant="primary" disabled={busy}>
          {mac ? 'Mount' : 'Mount and add to fstab'}
        </Button>
      </div>
      <p className="muted">
        {mac
          ? 'dockarr keeps the password in the System keychain, mounts the share at /Volumes/<share name> as you, and adds a launch daemon so macOS mounts it again at startup. macOS asks for your password once.'
          : 'dockarr installs the SMB client if needed, saves the login in a file only root can read, test-mounts the share, backs up /etc/fstab, adds the entry with the files owned by PUID/PGID, makes Docker start after the share at boot, and mounts it.'}
      </p>
    </form>
  )
}

function NfsMountForm({ target, mac, busy, onMount }: FormProps) {
  const [server, setServer] = useState('')
  const [exportPath, setExportPath] = useState('')
  const [options, setOptions] = useState(defaultOptions)
  const exports = useNfsExports()
  const { canAdmin } = useRole()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    onMount({ protocol: 'nfs', server: server.trim(), export: exportPath.trim(), options: options.trim() })
  }

  return (
    <form className={styles.mount} onSubmit={submit}>
      <Locked locked={!canAdmin}>
        <h3 className={styles.subhead}>{mac ? 'Mount the share from your NAS' : `Mount the share at ${target}`}</h3>
        <p className="muted">
          NFS has no username or password: the NAS allows or refuses each machine by IP. Turn on NFS for the share on
          your NAS and allow this {mac ? 'Mac' : 'machine'}'s IP (on a UniFi UNAS: UniFi Drive → the drive → NFS). Then
          use <strong>Find exports</strong> and pick the share; on a UNAS it ends in the drive's name, like{' '}
          <span className="mono">/var/nfs/shared/media</span>.
        </p>
        <div className={styles.fields}>
          <Field label="NAS address">
            <Input value={server} onChange={(e) => setServer(e.target.value)} placeholder="192.168.1.20" required />
          </Field>
          <Field label="Export path">
            <Input
              className="mono"
              value={exportPath}
              onChange={(e) => setExportPath(e.target.value)}
              placeholder="/var/nfs/shared/media"
              required
            />
          </Field>
          {!mac && (
            <Field label="Mount options">
              <Input className="mono" value={options} onChange={(e) => setOptions(e.target.value)} />
            </Field>
          )}
        </div>
        {exports.data && (
          <div className={styles.exports}>
            {exports.data.length === 0 ? (
              <span className="muted">The NAS exports nothing over NFS. Turn on NFS for the share first.</span>
            ) : (
              exports.data.map((x) => (
                <Button
                  key={x.path}
                  size="sm"
                  variant="ghost"
                  onClick={() => setExportPath(x.path)}
                  title={`Use ${x.path}`}
                >
                  <span className="mono">{x.path}</span>
                  <span className="muted">
                    {x.allowed.length ? `allows ${x.allowed.join(', ')}` : 'allows everyone'}
                  </span>
                </Button>
              ))
            )}
          </div>
        )}
        {exports.error && (
          <Notice tone="err">
            <p>{exports.error.message}</p>
          </Notice>
        )}
        <div className={styles.row}>
          <Button disabled={!server.trim() || exports.isPending} onClick={() => exports.mutate(server.trim())}>
            {exports.isPending ? 'Looking…' : 'Find exports'}
          </Button>
          <Button type="submit" variant="primary" disabled={busy}>
            {mac ? 'Mount' : 'Mount and add to fstab'}
          </Button>
        </div>
        <p className="muted">
          {mac
            ? 'dockarr mounts the share at /Volumes/<share name> and uses it as the data share. It also adds a launch daemon so macOS mounts it again at startup. macOS asks for your password once, because NAS NFS servers only accept privileged ports.'
            : 'dockarr installs the NFS client if needed, test-mounts the share, backs up /etc/fstab, adds the entry, makes Docker start after network shares at boot, and mounts it.'}
        </p>
      </Locked>
    </form>
  )
}
