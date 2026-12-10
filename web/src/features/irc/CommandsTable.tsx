import { useCommands } from '../../api/irc'
import table from '../../components/ui/Table.module.css'
import styles from './IrcPage.module.css'

/** Every command, who may use it, and where. */
export function CommandsTable({ commandChar, anyoneMay }: { commandChar: string; anyoneMay: string[] }) {
  const { data = [], error } = useCommands()
  if (error) return <p className={styles.err}>{error.message}</p>
  return (
    <table className={table.table}>
      <caption className={styles.caption}>Commands</caption>
      <thead>
        <tr>
          <th scope="col">Command</th>
          <th scope="col">Who</th>
          <th scope="col">What it does</th>
        </tr>
      </thead>
      <tbody>
        {data.map((c) => (
          <tr key={c.name}>
            <td className={styles.mono}>
              {commandChar}
              {c.name}
              {c.usage && ` ${c.usage}`}
              {c.aliases.length > 0 && <span className="muted"> ({c.aliases.join(', ')})</span>}
            </td>
            <td>
              {anyoneMay.includes(c.name) ? 'anyone' : c.role}
              {c.private && <span className="muted"> · private only</span>}
            </td>
            <td>{c.summary}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
