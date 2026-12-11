import { useEffect, useState } from 'react'
import { useDomainRecords, type DnsRecord, type SetupInput } from '../../api/setup'
import { Button } from '../../components/ui/Button'
import { Collapsible } from '../../components/ui/Collapsible'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Led, type Tone } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import { useHotkeys } from '../../lib/hotkeys'
import { useRole } from '../../api/useRole'
import styles from './DomainRecords.module.css'

const status: Record<DnsRecord['state'], [Tone, string]> = {
  ok: ['ok', 'set'],
  missing: ['warn', 'missing'],
  stale: ['warn', 'out of date'],
  taken: ['err', 'in the way'],
  waiting: ['off', 'waits for the tunnel'],
  unused: ['warn', 'no app uses it'],
}

/**
 * The names on the LAN or the public ones (or both, or one app's): what each
 * record is now and what dockarr sets, folded into a summary unless a record
 * is in the way. dockarr's own records that no app uses any more are listed
 * too; setting up the names removes them. Records dockarr didn't create are
 * left alone unless you select them and replace them (with action), after a
 * confirmation that lists every change. stamp changes after every check, so
 * the records are read again.
 */
export function DomainRecords({
  public: isPublic,
  app,
  action,
  keys,
  busy,
  stamp,
  open,
  onRun,
}: {
  /** Only the public names, or only the LAN ones; both when left out. */
  public?: boolean
  /** Only this app's names (its service ID). */
  app?: string
  /** The domain step's action that sets up these names. */
  action: string
  /** Shortcut for replacing the selected records; none registers no shortcut. */
  keys?: string
  busy: boolean
  stamp?: string
  /** Start unfolded. */
  open?: boolean
  onRun: (action: string, input?: SetupInput) => void
}) {
  const { data, error, refetch } = useDomainRecords()
  const [picked, setPicked] = useState<string[]>([])
  const [confirm, setConfirm] = useState(false)

  useEffect(() => {
    refetch()
    setPicked([])
  }, [stamp, refetch])

  const records =
    data?.records.filter((r) => (isPublic === undefined || r.public === isPublic) && (!app || r.id === app)) ?? []
  const unused = records.filter((r) => r.state === 'unused').length
  const taken = records.filter((r) => r.state === 'taken')
  const set = records.filter((r) => r.state === 'ok').length
  const { canAdmin } = useRole()
  const toggle = (host: string, on: boolean) => setPicked((p) => (on ? [...p, host] : p.filter((h) => h !== host)))
  useHotkeys(
    keys && canAdmin && taken.length > 0
      ? [
          {
            keys,
            label: 'Replace the selected DNS records',
            group: 'Settings',
            run: () => !busy && picked.length > 0 && setConfirm(true),
          },
        ]
      : [],
  )

  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data || (records.length === 0 && !data.error)) return null
  if (data.error)
    return (
      <Notice tone="err">
        <p>{data.error}</p>
      </Notice>
    )
  return (
    // Folded unless a record is in the way; it opens when one appears.
    <Collapsible
      key={taken.length > 0 ? 'in the way' : 'fine'}
      title="DNS records"
      summary={[
        `${set} of ${records.length - unused} set`,
        taken.length > 0 && `${taken.length} in the way`,
        unused > 0 && `${unused} no longer used`,
      ]
        .filter(Boolean)
        .join(' · ')}
      defaultOpen={open || taken.length > 0}
    >
      <div className={styles.records}>
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col">
                  {taken.length > 0 && (
                    <input
                      type="checkbox"
                      aria-label="Select every record in the way"
                      checked={picked.length === taken.length}
                      onChange={(e) => setPicked(e.target.checked ? taken.map((r) => r.host) : [])}
                    />
                  )}
                </th>
                <th scope="col">Name</th>
                <th scope="col">Now</th>
                <th scope="col">dockarr sets</th>
                <th scope="col">Status</th>
              </tr>
            </thead>
            <tbody>
              {records.map((r) => {
                const [tone, label] = status[r.state]
                return (
                  <tr key={r.host}>
                    <td>
                      {r.state === 'taken' && (
                        <input
                          type="checkbox"
                          aria-label={`Replace the records of ${r.host}`}
                          checked={picked.includes(r.host)}
                          onChange={(e) => toggle(r.host, e.target.checked)}
                        />
                      )}
                    </td>
                    <td>
                      <span className={styles.host}>{r.host}</span>
                      <span className={styles.app}>{r.app}</span>
                    </td>
                    <td className={styles.mono} data-label="Now">
                      {r.have.length ? r.have.join(', ') : '—'}
                    </td>
                    <td className={styles.mono} data-label="dockarr sets">
                      {r.want}
                    </td>
                    <td>
                      <span className={styles.status}>
                        <Led tone={tone} label={label} /> {label}
                      </span>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {taken.length > 0 && (
          <div className={styles.replace}>
            <p className="muted">
              {taken.length === 1 ? 'One name has' : `${taken.length} names have`} records dockarr didn't create, so it
              leaves {taken.length === 1 ? 'it' : 'them'} alone. If they're old records you no longer need, select them
              and replace them.
            </p>
            <Button
              variant="warn"
              shortcut={keys}
              disabled={busy || picked.length === 0 || !canAdmin}
              onClick={() => setConfirm(true)}
            >
              Replace {picked.length || ''} {picked.length === 1 ? 'record' : 'records'}
            </Button>
          </div>
        )}
        <ConfirmDialog
          open={confirm}
          title="Replace DNS records"
          confirmLabel="Replace"
          tone="warn"
          onConfirm={() => onRun(action, { replace: picked })}
          onClose={() => setConfirm(false)}
        >
          <p className="muted">
            These records change in Cloudflare. Anything still using the old addresses stops reaching them by these
            names. The task's output lists the old values, so you can put them back.
          </p>
          <ul className={styles.changes}>
            {taken
              .filter((r) => picked.includes(r.host))
              .map((r) => (
                <li key={r.host}>
                  <strong>{r.host}</strong>: {r.have.join(', ')} → {r.want}
                </li>
              ))}
          </ul>
        </ConfirmDialog>
      </div>
    </Collapsible>
  )
}
