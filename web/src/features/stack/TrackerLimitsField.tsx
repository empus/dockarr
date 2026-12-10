import { useEffect, useId, useMemo, useState } from 'react'
import { useDownloads } from '../../api/downloads'
import { useIndexers } from '../../api/indexers'
import type { SettingView } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { Input } from '../../components/ui/Field'
import { Icon } from '../../components/ui/Icon'
import styles from './TrackerLimitsField.module.css'

/** One override as edited: numbers stay text while they're typed. */
type Row = { tracker: string; minDays: string; ratio: string; maxDays: string }

type Limit = { tracker: string; minDays?: number; ratio?: number; maxDays?: number }

function parse(value: string): Row[] {
  if (!value) return []
  try {
    return (JSON.parse(value) as Limit[]).map((l) => ({
      tracker: l.tracker,
      minDays: l.minDays ? String(l.minDays) : '',
      ratio: l.ratio === undefined ? '' : String(l.ratio),
      maxDays: l.maxDays === undefined ? '' : String(l.maxDays),
    }))
  } catch {
    return []
  }
}

/** The setting's value: rows with a tracker, empty numbers left out. */
function serialize(rows: Row[]): string {
  const list = rows
    .filter((r) => r.tracker.trim())
    .map((r) => {
      const l: Limit = { tracker: r.tracker.trim().toLowerCase() }
      if (r.minDays.trim()) l.minDays = Number(r.minDays)
      if (r.ratio.trim()) l.ratio = Number(r.ratio)
      if (r.maxDays.trim()) l.maxDays = Number(r.maxDays)
      return l
    })
  return list.length ? JSON.stringify(list) : ''
}

/**
 * Per-tracker seeding limits that win over the preset. Hidden behind a
 * small disclosure that starts open only when there are overrides. Adding
 * one suggests the trackers dockarr knows: Prowlarr's torrent indexers and
 * the trackers of qBittorrent's torrents; any other can be typed.
 */
export function TrackerLimitsField({
  s,
  value,
  onChange,
}: {
  s: SettingView
  value: string
  onChange: (v: string) => void
}) {
  const [rows, setRows] = useState(() => parse(value))
  const [open, setOpen] = useState(() => rows.length > 0)
  const [adding, setAdding] = useState('')
  const id = useId()
  // Follow the saved value (e.g. Discard), but not our own edits of it.
  useEffect(() => {
    if (serialize(rows) !== value) setRows(parse(value))
  }, [value])

  const update = (next: Row[]) => {
    setRows(next)
    onChange(serialize(next))
  }
  const set = (i: number, k: keyof Row, v: string) => update(rows.map((r, j) => (j === i ? { ...r, [k]: v } : r)))
  const add = () => {
    const t = adding.trim().toLowerCase()
    if (!t || rows.some((r) => r.tracker === t)) return
    update([...rows, { tracker: t, minDays: '', ratio: '', maxDays: '' }])
    setAdding('')
  }

  return (
    <div className={styles.box}>
      <button
        type="button"
        className={styles.toggle}
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
      >
        <span className={open ? styles.chevronOpen : styles.chevron}>
          <Icon name="chevron" size={12} />
        </span>
        {s.label}
        {rows.length > 0 && <span className="muted"> · {rows.length}</span>}
      </button>
      <div id={id} hidden={!open} className={styles.body}>
        {s.help && <p className={styles.help}>{s.help} Leave a limit empty for none.</p>}
        {rows.length > 0 && (
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col">Tracker</th>
                <th scope="col">Seed at least (days)</th>
                <th scope="col">Stop at ratio</th>
                <th scope="col">Stop after (days)</th>
                <th scope="col">
                  <span className="sr-only">Remove</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={i}>
                  <td>
                    <Input
                      className={styles.input}
                      aria-label="Tracker"
                      value={r.tracker}
                      spellCheck={false}
                      onChange={(e) => set(i, 'tracker', e.target.value)}
                    />
                  </td>
                  <NumberCell
                    label={`${r.tracker}: seed at least (days)`}
                    value={r.minDays}
                    placeholder="0"
                    onChange={(v) => set(i, 'minDays', v)}
                  />
                  <NumberCell
                    label={`${r.tracker}: stop at ratio`}
                    value={r.ratio}
                    step="0.1"
                    placeholder="none"
                    onChange={(v) => set(i, 'ratio', v)}
                  />
                  <NumberCell
                    label={`${r.tracker}: stop after (days)`}
                    value={r.maxDays}
                    placeholder="none"
                    onChange={(v) => set(i, 'maxDays', v)}
                  />
                  <td>
                    <Button size="sm" variant="ghost" onClick={() => update(rows.filter((_, j) => j !== i))}>
                      Remove
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {open && <AddTracker value={adding} onChange={setAdding} onAdd={add} taken={rows.map((r) => r.tracker)} />}
      </div>
    </div>
  )
}

function NumberCell({
  label,
  value,
  step = '1',
  placeholder,
  onChange,
}: {
  label: string
  value: string
  step?: string
  placeholder: string
  onChange: (v: string) => void
}) {
  return (
    <td>
      <Input
        className={styles.input}
        type="number"
        min="0"
        step={step}
        aria-label={label}
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    </td>
  )
}

/** A tracker to add: typed, or picked from the ones dockarr knows. */
function AddTracker({
  value,
  onChange,
  onAdd,
  taken,
}: {
  value: string
  onChange: (v: string) => void
  onAdd: () => void
  taken: string[]
}) {
  const { data: indexers = [], error } = useIndexers()
  const downloads = useDownloads()
  const listId = useId()
  const known = useMemo(() => {
    const out = new Map<string, string>()
    for (const ix of indexers) {
      if (ix.protocol === 'torrent' && ix.host) out.set(ix.host, `${ix.name} in Prowlarr`)
    }
    for (const d of downloads?.items ?? []) {
      if (d.client === 'qbittorrent' && d.tracker && !out.has(d.tracker)) out.set(d.tracker, 'a tracker in qBittorrent')
    }
    return [...out].filter(([t]) => !taken.includes(t)).sort(([a], [b]) => a.localeCompare(b))
  }, [indexers, downloads, taken])

  return (
    <div className={styles.add}>
      <Input
        className={styles.input}
        list={listId}
        aria-label="Tracker to add"
        placeholder="Tracker, e.g. torrentleech.org"
        value={value}
        spellCheck={false}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            onAdd()
          }
        }}
      />
      <datalist id={listId}>
        {known.map(([t, from]) => (
          <option key={t} value={t}>
            {from}
          </option>
        ))}
      </datalist>
      <Button size="sm" onClick={onAdd} disabled={!value.trim()}>
        Add override
      </Button>
      {error && <span className={styles.help}>No suggestions from Prowlarr: {error.message}</span>}
    </div>
  )
}
