import { useState } from 'react'
import { useSaveService, type ServiceView } from '../../api/stack'
import { Switch } from '../../components/ui/Switch'
import { categoryLabels } from './categories'
import { useRole } from '../../api/useRole'

/**
 * Turns every service of a category on or off at once: on when any is off,
 * else off. Calls onChange after saving, and onError with what failed.
 */
export function CategorySwitch({
  category,
  services,
  onChange,
  onError,
}: {
  category: string
  services: ServiceView[]
  onChange?: () => void
  onError: (e: Error | null) => void
}) {
  const save = useSaveService()
  const [pending, setPending] = useState<boolean>()
  const { canAdmin } = useRole()
  const all = services.every((s) => s.enabled)
  const name = categoryLabels[category] ?? category

  const toggle = async (on: boolean) => {
    setPending(on)
    onError(null)
    try {
      for (const s of services.filter((s) => s.enabled !== on)) await save.mutateAsync({ id: s.id, enabled: on })
      onChange?.()
    } catch (e) {
      onError(e as Error)
    } finally {
      setPending(undefined)
    }
  }

  return (
    <Switch
      label={`All of ${name}`}
      checked={pending ?? all}
      aria-busy={pending !== undefined}
      disabled={!canAdmin}
      onChange={(e) => pending === undefined && toggle(e.target.checked)}
    />
  )
}
