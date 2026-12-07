import { themePref, themes, useMode } from '../../lib/theme'
import styles from './ThemePicker.module.css'

// The colours each card previews, from its theme's current mode.
const swatches = ['accent', 'series-1', 'series-3', 'ok', 'text']

/** Cards for each theme, previewed in the mode in use; the chosen one is ringed. */
export function ThemePicker() {
  const [theme, setTheme] = themePref.use()
  const mode = useMode()
  return (
    <div role="radiogroup" aria-label="Theme" className={styles.grid}>
      {themes.map((t) => {
        const p = t[mode]
        return (
          <label key={t.id} className={styles.card} style={{ background: p.panel, borderColor: p['line-strong'] }}>
            <input
              type="radio"
              name="theme"
              className="sr-only"
              value={t.id}
              checked={theme === t.id}
              onChange={() => setTheme(t.id)}
            />
            <span className={styles.preview} style={{ background: p.bg }} aria-hidden="true">
              <span className={styles.bar} style={{ background: p.accent }} />
              <span className={styles.line} style={{ background: p['text-2'] }} />
              <span className={styles.line} style={{ background: p.muted, width: '40%' }} />
            </span>
            <span className={styles.name} style={{ color: p.text }}>
              {t.name}
            </span>
            <span className={styles.desc} style={{ color: p.muted }}>
              {t.description}
            </span>
            <span className={styles.swatches} aria-hidden="true">
              {swatches.map((k) => (
                <span key={k} style={{ background: p[k] }} />
              ))}
            </span>
          </label>
        )
      })}
    </div>
  )
}
