import { Link } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useVpnProxy } from '../../api/irc'
import { useApply, usePlan, useSaveService, useStack } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Led } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import { Switch } from '../../components/ui/Switch'
import { TaskDialog } from '../tasks/TaskDialog'
import styles from './BotForm.module.css'

/**
 * Gluetun's proxy for IRC Bots, for a bot that connects through the VPN:
 * turn it on, apply Gluetun (only when asked), and whether it's ready.
 */
export function VpnProxy() {
  const { data: stack } = useStack()
  const { data: plan } = usePlan()
  const save = useSaveService()
  const apply = useApply()
  const qc = useQueryClient()
  const [task, setTask] = useState<string | null>(null)
  const gluetun = stack?.services.find((s) => s.id === 'gluetun')
  const on = gluetun?.settings.find((s) => s.key === 'http_proxy')?.value === 'true'
  const pending = !!plan?.changes.some((c) => c.service === 'gluetun')
  const proxy = useVpnProxy(on && !pending)

  if (!gluetun) return <p className={dialog.help}>Checking the VPN…</p>
  if (!gluetun.enabled)
    return (
      <Notice
        tone="warn"
        action={
          <Link to="/settings" search={{ step: 'vpn' }}>
            Set up the VPN
          </Link>
        }
      >
        <p>The VPN (Gluetun) is turned off, so there's no VPN to connect through.</p>
      </Notice>
    )
  return (
    <div className={styles.proxy}>
      <Switch
        label="Gluetun's proxy for IRC Bots"
        help="Runs on the stack's network only, never published, with a generated password."
        checked={on}
        disabled={save.isPending}
        onChange={(e) => save.mutate({ id: 'gluetun', values: { http_proxy: String(e.target.checked) } })}
      />
      {save.error && <p className={dialog.error}>{save.error.message}</p>}
      {!on && <p className={dialog.help}>Turn it on to connect through the VPN, so IRC sees the VPN's address.</p>}
      {on && pending && (
        <Notice
          action={
            <Button
              disabled={apply.isPending || !stack?.compose.available}
              onClick={() => apply.mutate({ services: ['gluetun'] }, { onSuccess: setTask })}
            >
              Apply Gluetun
            </Button>
          }
        >
          <p>
            Apply Gluetun to start the proxy. Its container is recreated, so downloads through the VPN pause for a
            moment.
          </p>
        </Notice>
      )}
      {on && !pending && proxy.data && (
        <p className={styles.state}>
          <Led tone={proxy.data.ready ? 'ok' : 'warn'} label={proxy.data.ready ? 'ready' : 'not ready'} />
          {proxy.data.ready ? 'The proxy is ready.' : proxy.data.problem}
        </p>
      )}
      <p className={dialog.help}>
        When the VPN reconnects, so does the bot. Some networks refuse VPN addresses without SASL.
      </p>
      <TaskDialog
        taskId={task}
        title="Applying Gluetun"
        onClose={() => setTask(null)}
        onDone={() => qc.invalidateQueries()}
      />
    </div>
  )
}
