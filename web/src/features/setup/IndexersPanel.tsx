import { useState } from 'react'
import { useIndexers, useTestIndexer } from '../../api/indexers'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { useHotkeys } from '../../lib/hotkeys'
import { AddIndexerDialog } from './AddIndexerDialog'
import styles from './IndexersPanel.module.css'

/** Prowlarr's indexers, with adding and testing. Calls onChange after an indexer is added. */
export function IndexersPanel({ onChange }: { onChange: () => void }) {
  const { data: indexers = [], error, isLoading } = useIndexers()
  const test = useTestIndexer()
  const [adding, setAdding] = useState(false)
  const [results, setResults] = useState<Record<number, string>>({})

  useHotkeys([{ keys: 'a', label: 'Add indexer', group: 'Setup', run: () => setAdding(true) }])

  const runTest = (id: number) => {
    setResults((r) => ({ ...r, [id]: 'Testing…' }))
    test.mutate(id, {
      onSuccess: () => setResults((r) => ({ ...r, [id]: 'Works' })),
      onError: (e) => setResults((r) => ({ ...r, [id]: e.message })),
    })
  }

  return (
    <section className={styles.panel} aria-labelledby="indexers-title">
      <div className={styles.head}>
        <h3 id="indexers-title" className={styles.title}>
          Indexers in Prowlarr
        </h3>
        <Button variant="primary" shortcut="a" onClick={() => setAdding(true)}>
          Add indexer
        </Button>
      </div>
      {error ? (
        <p role="alert" className={styles.error}>
          {error.message}
        </p>
      ) : isLoading ? (
        <p className="muted">Loading…</p>
      ) : indexers.length === 0 ? (
        <p className="muted">None yet. Add the private trackers you have accounts with.</p>
      ) : (
        <ul className={styles.list}>
          {indexers.map((ix) => (
            <li key={ix.id} className={styles.item}>
              <span className={styles.name}>{ix.name}</span>
              {!ix.enabled && <Badge tone="warn">off</Badge>}
              {ix.flaresolverr && <Badge tone="info">via FlareSolverr</Badge>}
              {ix.problem && <span className={styles.error}>{ix.problem}</span>}
              {results[ix.id] && (
                <span className={resultClass(results[ix.id])} role="status">
                  {results[ix.id]}
                </span>
              )}
              <Button size="sm" onClick={() => runTest(ix.id)} disabled={test.isPending && test.variables === ix.id}>
                Test
              </Button>
            </li>
          ))}
        </ul>
      )}
      <AddIndexerDialog
        open={adding}
        onClose={() => setAdding(false)}
        onAdded={() => {
          setAdding(false)
          onChange()
        }}
      />
    </section>
  )
}

function resultClass(r: string) {
  if (r === 'Works') return styles.ok
  return r === 'Testing…' ? styles.result : styles.error
}
