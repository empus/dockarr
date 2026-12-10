import { useState, type FormEvent } from 'react'
import { useNfsExports, type SetupInput } from '../../api/setup'
import { Button } from '../../components/ui/Button'
import { Field, Input } from '../../components/ui/Field'
import { useRole } from '../../api/useRole'
import { Locked } from '../../components/ui/Locked'
import styles from './SettingsPage.module.css'

const defaultOptions = '_netdev,nofail,noatime'

/** NAS details for mounting the share on the host. */
export function NasMountForm({
  target,
  mac,
  busy,
  onMount,
}: {
  target: string
  mac: boolean
  busy: boolean
  onMount: (input: SetupInput) => void
}) {
  const [server, setServer] = useState('')
  const [exportPath, setExportPath] = useState('')
  const [options, setOptions] = useState(defaultOptions)
  const exports = useNfsExports()
  const { canAdmin } = useRole()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    onMount({ server: server.trim(), export: exportPath.trim(), options: options.trim() })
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
          <p role="alert" className="error">
            {exports.error.message}
          </p>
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
