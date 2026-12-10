import { useState, type ReactNode } from 'react'
import { useCheckBot, useSaveBot, type BotView } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { ConnectionSection, IdentitySection, LoginSection, NetworkSection, type SectionProps } from './BotSections'
import { ChannelsSection, CommandsSection } from './ChannelsEditor'
import { CheckReport } from './CheckReport'
import type { Draft } from './draft'
import styles from './BotForm.module.css'

const sections: { id: string; title: string; render: (p: SectionProps) => ReactNode }[] = [
  { id: 'network', title: 'Network', render: (p) => <NetworkSection {...p} /> },
  { id: 'identity', title: 'Identity', render: (p) => <IdentitySection {...p} /> },
  { id: 'login', title: 'Login', render: (p) => <LoginSection {...p} /> },
  { id: 'connection', title: 'Connection', render: (p) => <ConnectionSection {...p} /> },
  { id: 'channels', title: 'Channels and alerts', render: (p) => <ChannelsSection {...p} /> },
  { id: 'commands', title: 'Commands', render: (p) => <CommandsSection {...p} /> },
]

const outcomes: Record<string, string> = {
  applied: 'Saved. The bot took the change without reconnecting.',
  reconnecting: 'Saved. The bot is reconnecting to apply it.',
  started: 'Saved, and the bot is connecting.',
  stopped: 'Saved. The bot quit IRC.',
}

/**
 * A bot's settings. guided walks a new bot through the sections one at a
 * time; otherwise every section shows at once. onSaved gets the saved bot.
 */
export function BotForm({
  bot,
  initial,
  guided,
  onSaved,
  onCancel,
}: {
  bot?: BotView
  initial: Draft
  guided?: boolean
  onSaved: (b: BotView) => void
  onCancel?: () => void
}) {
  const [draft, setDraft] = useState(initial)
  const [step, setStep] = useState(0)
  const [message, setMessage] = useState('')
  const save = useSaveBot()
  const check = useCheckBot()
  const props: SectionProps = { draft, set: setDraft }
  const last = step === sections.length - 1

  const runCheck = () => check.mutate({ id: bot?.id, config: draft.config, secrets: draft.secrets })
  const submit = () =>
    save.mutate(
      { id: bot?.id, body: { name: draft.name, enabled: draft.enabled, config: draft.config, secrets: draft.secrets } },
      {
        onSuccess: (r) => {
          setMessage(outcomes[r.outcome] ?? 'Saved.')
          setDraft({ ...draft, secrets: {}, saved: r.bot.secrets })
          onSaved(r.bot)
        },
      },
    )
  useHotkeys([
    { keys: 'mod+s', label: 'Save the bot', group: 'IRC bots', global: true, run: (e) => (e.preventDefault(), submit()) },
    { keys: 't', label: 'Test the connection', group: 'IRC bots', run: runCheck },
  ])

  const shown = guided ? [sections[step]] : sections
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault()
        if (guided && !last) setStep(step + 1)
        else submit()
      }}
    >
      {guided && (
        <ol className={styles.progress} aria-label="Setup steps">
          {sections.map((s, i) => (
            <li key={s.id} aria-current={i === step ? 'step' : undefined} className={i === step ? styles.here : undefined}>
              {i + 1}. {s.title}
            </li>
          ))}
        </ol>
      )}
      {shown.map((s) => (
        <section key={s.id} className={styles.section} aria-labelledby={`irc-${s.id}`}>
          <h2 id={`irc-${s.id}`} className={styles.title}>
            {s.title}
          </h2>
          {s.render(props)}
        </section>
      ))}
      {check.data && <CheckReport result={check.data} />}
      {(save.error || check.error) && (
        <p role="alert" className={dialog.error}>
          {(save.error ?? check.error)?.message}
        </p>
      )}
      {message && !save.isPending && <p role="status">{message}</p>}
      <div className={dialog.actions}>
        {onCancel && (
          <Button type="button" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        )}
        {guided && step > 0 && (
          <Button type="button" onClick={() => setStep(step - 1)}>
            Back
          </Button>
        )}
        <Button type="button" shortcut="t" onClick={runCheck} disabled={check.isPending || draft.config.servers.length === 0}>
          {check.isPending ? 'Testing…' : 'Test connection'}
        </Button>
        {guided && !last ? (
          <Button type="submit" variant="primary">
            Next
          </Button>
        ) : (
          <Button type="submit" variant="primary" shortcut="mod+s" disabled={save.isPending}>
            {save.isPending ? 'Saving…' : bot ? 'Save' : 'Add bot'}
          </Button>
        )}
      </div>
    </form>
  )
}
