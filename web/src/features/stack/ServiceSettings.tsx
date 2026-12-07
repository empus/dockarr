import { useSaveService, useStack, type ServiceView } from '../../api/stack'
import { SettingsForm } from './SettingsForm'
import { VpnProviderNote } from './VpnProviderNote'
import styles from './ServiceSettings.module.css'

/** A service's notes and settings form, on the Stack page and the app's own page. */
export function ServiceSettings({ svc }: { svc: ServiceView }) {
  const save = useSaveService()
  const providers = useStack().data?.vpnProviders
  const vpn = svc.settings.some((s) => s.key === 'vpn_provider')
  return (
    <div>
      {svc.notes && <p className={styles.notes}>{svc.notes}</p>}
      {svc.settings.length > 0 ? (
        <SettingsForm
          settings={svc.settings}
          saving={save.isPending}
          error={save.error?.message}
          onSave={(values) => save.mutate({ id: svc.id, values })}
          note={vpn ? (values) => <VpnProviderNote providers={providers} values={values} /> : undefined}
        />
      ) : (
        <p className="muted">It has no settings of its own.</p>
      )}
    </div>
  )
}
