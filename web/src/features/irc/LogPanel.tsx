import { useEffect, useRef, useState } from 'react'
import { useAudit, useRawLog } from '../../api/irc'
import { useRole } from '../../api/useRole'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import table from '../../components/ui/Table.module.css'
import { formatClock, formatDate } from '../../lib/format'
import styles from './IrcPage.module.css'

/** The commands that changed something, and the raw IRC lines (read only, secrets hidden). */
export function LogPanel({ bot }: { bot: number }) {
  const { canOperate } = useRole()
  const [view, setView] = useState<'audit' | 'raw'>('audit')
  if (!canOperate) return <p className="muted">Operators and admins can see the bot's logs.</p>
  return (
    <div className={styles.stack}>
      <Segmented
        label="Log"
        value={view}
        options={[
          { value: 'audit', label: 'Commands' },
          { value: 'raw', label: 'Raw IRC' },
        ]}
        onChange={setView}
      />
      {view === 'audit' ? <Audit bot={bot} /> : <Raw bot={bot} />}
    </div>
  )
}

function Audit({ bot }: { bot: number }) {
  const { data = [], error } = useAudit(bot)
  if (error) return <p className={styles.err}>{error.message}</p>
  if (data.length === 0) return <p className="muted">No commands have changed anything yet.</p>
  return (
    <div className={styles.tableWrap}>
      <table className={`${table.table} ${styles.wrapTable}`}>
        <thead>
          <tr>
            <th scope="col">When</th>
            <th scope="col">Who</th>
            <th scope="col">Command</th>
            <th scope="col">Result</th>
          </tr>
        </thead>
        <tbody>
          {data.map((a) => (
            <tr key={a.id}>
              <td>{formatDate(a.time)}</td>
              <td>{a.who}</td>
              <td className={styles.mono}>{a.command}</td>
              <td>{a.result}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** The raw lines. Following live keeps the newest in view; scrolling up
 *  pauses it, and scrolling back to the end resumes it. */
function Raw({ bot }: { bot: number }) {
  const [live, setLive] = useState(true)
  const { data = [], error } = useRawLog(bot, live)
  const box = useRef<HTMLPreElement>(null)
  const newest = data.at(-1)?.time
  useEffect(() => {
    const el = box.current
    if (live && el) el.scrollTop = el.scrollHeight
  }, [live, data.length, newest])
  const onScroll = () => {
    const el = box.current
    if (el) setLive(el.scrollHeight - el.scrollTop - el.clientHeight < 24)
  }
  return (
    <>
      <Switch
        label="Follow live"
        help={live ? 'Shows new lines as they come' : 'Paused: scroll to the end, or turn on, to follow again'}
        checked={live}
        onChange={(e) => setLive(e.target.checked)}
      />
      <p className="muted">
        The last 500 lines: → sent, ← received, • what the connection did. Passwords and keys are hidden, and so are
        colours and formatting. You can't send from here.
      </p>
      {error ? (
        <p className={styles.err}>{error.message}</p>
      ) : (
        <pre ref={box} className={styles.raw} tabIndex={0} aria-label="Raw IRC lines" onScroll={onScroll}>
          {data.length === 0 && (
            <span className="muted">Nothing yet. Lines show here once the bot tries to connect.</span>
          )}
          {data.map((l, i) => (
            <div key={i} className={l.note ? styles.rawNote : l.out ? styles.out : undefined}>
              <span className="muted">{formatClock(l.time)}</span> {l.note ? '•' : l.out ? '→' : '←'} {l.line}
            </div>
          ))}
        </pre>
      )}
    </>
  )
}
