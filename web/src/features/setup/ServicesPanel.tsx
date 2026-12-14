import { useState } from 'react'
import { useSaveService, type StackView } from '../../api/stack'
import { Notice } from '../../components/ui/Notice'
import { Switch } from '../../components/ui/Switch'
import { CategorySwitch } from '../stack/CategorySwitch'
import { categoryLabels, groupedCategories } from '../stack/categories'
import { useRole } from '../../api/useRole'
import { Locked } from '../../components/ui/Locked'
import styles from './ServicesPanel.module.css'

/** Every catalog service with an on/off switch, grouped by category. A switch
 *  shows its new state at once while it's saved; the others stay as they are.
 *  Calls onChange after a switch is saved, so the step re-checks. */
export function ServicesPanel({ stack, onChange }: { stack: StackView; onChange: () => void }) {
  const save = useSaveService()
  const [saving, setSaving] = useState<Record<string, boolean>>({})
  const [groupError, setGroupError] = useState<Error | null>(null)
  const { canAdmin } = useRole()
  const categories = stack.categories.filter((c) => stack.services.some((s) => s.category === c))

  const toggle = (id: string, enabled: boolean) => {
    setSaving((p) => ({ ...p, [id]: enabled }))
    save
      .mutateAsync({ id, enabled })
      .then(onChange, () => {}) // the error is shown above the switches
      .finally(() =>
        setSaving((p) => {
          const { [id]: _, ...rest } = p
          return rest
        }),
      )
  }

  return (
    <Locked locked={!canAdmin}>
      <div className={styles.groups}>
        {(save.error ?? groupError) && (
          <Notice tone="err">
            <p>{(save.error ?? groupError)?.message}</p>
          </Notice>
        )}
        {categories.map((cat) => (
          <fieldset key={cat} className={styles.group}>
            <legend className={styles.legend}>{categoryLabels[cat] ?? cat}</legend>
            {groupedCategories.has(cat) && (
              <div className={styles.all}>
                <CategorySwitch
                  category={cat}
                  services={stack.services.filter((s) => s.category === cat)}
                  onChange={onChange}
                  onError={setGroupError}
                />
              </div>
            )}
            {stack.services
              .filter((s) => s.category === cat)
              .map((s) => (
                <div key={s.id} className={styles.item}>
                  <Switch
                    label={<span className={styles.name}>{s.name}</span>}
                    checked={saving[s.id] ?? s.enabled}
                    aria-busy={s.id in saving}
                    onChange={(e) => s.id in saving || toggle(s.id, e.target.checked)}
                  />
                  <p className={styles.desc}>{s.description}</p>
                </div>
              ))}
          </fieldset>
        ))}
      </div>
    </Locked>
  )
}
