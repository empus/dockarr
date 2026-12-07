import { useSaveService, type ServiceView } from '../../api/stack'
import { SettingsForm } from './SettingsForm'
import styles from './ServiceSettings.module.css'

/** A service's notes and settings form, on the Stack page and the app's own page. */
export function ServiceSettings({ svc }: { svc: ServiceView }) {
  const save = useSaveService()
  return (
    <div>
      {svc.notes && <p className={styles.notes}>{svc.notes}</p>}
      {svc.settings.length > 0 ? (
        <SettingsForm
          settings={svc.settings}
          saving={save.isPending}
          error={save.error?.message}
          onSave={(values) => save.mutate({ id: svc.id, values })}
        />
      ) : (
        <p className="muted">It has no settings of its own.</p>
      )}
    </div>
  )
}
