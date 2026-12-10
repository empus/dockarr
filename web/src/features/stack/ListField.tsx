import { useId, useState } from 'react'
import type { SettingView } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Field'
import styles from './ListField.module.css'

/**
 * An ordered choice of a setting's options (a "list" setting), e.g.
 * subtitle languages: the chosen ones in order, each movable and removable,
 * and a search box that adds another. The value is the codes, comma-separated.
 */
export function ListField({ s, value, onChange }: { s: SettingView; value: string; onChange: (v: string) => void }) {
  const chosen = (value || s.default || '').split(',').filter(Boolean)
  const [q, setQ] = useState('')
  const listId = useId()
  const label = (o: string) => s.optionLabels?.[o] ?? o
  const rest = (s.options ?? []).filter((o) => !chosen.includes(o))
  const set = (next: string[]) => onChange(next.join(','))
  const move = (i: number, by: number) => {
    const next = [...chosen]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    set(next)
  }
  const add = () => {
    const t = q.trim().toLowerCase()
    const o = rest.find((o) => o === t || label(o).toLowerCase() === t)
    if (!o) return
    set([...chosen, o])
    setQ('')
  }

  return (
    <div className={styles.box}>
      <span className={styles.label}>{s.label}</span>
      <ol className={styles.list} aria-label={s.label}>
        {chosen.map((o, i) => (
          <li key={o} className={styles.item}>
            <span className={styles.name}>
              {label(o)}
              {i === 0 && chosen.length > 1 && <span className="muted"> · preferred</span>}
            </span>
            <Button
              size="sm"
              variant="ghost"
              disabled={i === 0}
              onClick={() => move(i, -1)}
              aria-label={`Move ${label(o)} up`}
            >
              Up
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={i === chosen.length - 1}
              onClick={() => move(i, 1)}
              aria-label={`Move ${label(o)} down`}
            >
              Down
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={chosen.length === 1}
              onClick={() => set(chosen.filter((x) => x !== o))}
              aria-label={`Remove ${label(o)}`}
            >
              Remove
            </Button>
          </li>
        ))}
      </ol>
      <div className={styles.add}>
        <Input
          className={styles.input}
          list={listId}
          aria-label={`Add to ${s.label.toLowerCase()}`}
          placeholder="Search to add, e.g. Spanish"
          value={q}
          spellCheck={false}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
        />
        <datalist id={listId}>
          {rest.map((o) => (
            <option key={o} value={label(o)} />
          ))}
        </datalist>
        <Button size="sm" onClick={add} disabled={!q.trim()}>
          Add
        </Button>
      </div>
      {s.help && <p className={styles.help}>{s.help}</p>}
    </div>
  )
}
