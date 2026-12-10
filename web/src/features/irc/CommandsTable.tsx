import { useCommands, type CommandInfo } from '../../api/irc'
import { Badge } from '../../components/ui/Badge'
import styles from './IrcPage.module.css'

const groups: { role: string; title: string }[] = [
  { role: 'anyone', title: 'Anyone' },
  { role: 'user', title: 'Users' },
  { role: 'operator', title: 'Operators' },
  { role: 'admin', title: 'Admins' },
  { role: 'owner', title: 'Owners' },
]

/** Every command, grouped by who may use it. Wraps on narrow screens rather than scrolling. */
export function CommandsTable({ commandChar, anyoneMay }: { commandChar: string; anyoneMay: string[] }) {
  const { data = [], error } = useCommands()
  if (error) return <p className={styles.err}>{error.message}</p>
  const who = (c: CommandInfo) => (anyoneMay.includes(c.name) ? 'anyone' : c.role)
  return (
    <section aria-labelledby="irc-commands" className={styles.stack}>
      <div>
        <h3 id="irc-commands" className={styles.caption}>
          Commands
        </h3>
        <p className="muted">
          Each role may also use the commands listed before it. In a channel, start a command with {commandChar}, as in{' '}
          {commandChar}status; in a private message, no character is needed.
        </p>
      </div>
      {groups.map((g) => {
        const list = data.filter((c) => who(c) === g.role)
        if (!list.length) return null
        return (
          <div key={g.role} className={styles.cmdGroup}>
            <h4 className={styles.cmdRole}>{g.title}</h4>
            <ul className={styles.cmds}>
              {list.map((c) => (
                <li key={c.name} className={styles.cmd}>
                  <code className={styles.usage}>
                    {c.name}
                    {c.usage && <span className={styles.args}> {c.usage}</span>}
                  </code>
                  <span className={styles.what}>
                    {c.summary}
                    {(c.aliases.length > 0 || c.private) && (
                      <span className={styles.tags}>
                        {c.aliases.length > 0 && <span className="muted">also {c.aliases.join(', ')}</span>}
                        {c.private && <Badge>private only</Badge>}
                      </span>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )
      })}
    </section>
  )
}
