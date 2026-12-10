import styles from './DiffView.module.css'

/** A unified diff with added, removed and hunk lines coloured. */
export function DiffView({ diff, label = 'Changes to compose.yaml' }: { diff: string; label?: string }) {
  const tone = (l: string) =>
    l.startsWith('+++') || l.startsWith('---')
      ? styles.file
      : l.startsWith('+')
        ? styles.add
        : l.startsWith('-')
          ? styles.del
          : l.startsWith('@@')
            ? styles.hunk
            : undefined
  return (
    <pre className={styles.diff} tabIndex={0} aria-label={label}>
      {diff.split('\n').map((l, i) => (
        <span key={i} className={tone(l)}>
          {l + '\n'}
        </span>
      ))}
    </pre>
  )
}
