import { useState, type ReactNode } from 'react'
import { useCheckBot, useSaveBot, type BotView } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Switch } from '../../components/ui/Switch'
import { useHotkeys } from '../../lib/hotkeys'
import { ConnectionSection, IdentitySection, LoginSection, NetworkSection, type SectionProps } from './BotSections'
import { ChannelsSection, CommandsSection } from './ChannelsEditor'
import { CheckReport } from './CheckReport'
import { problems, type Draft } from './draft'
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
 * time, with the steps as a breadcrumb to jump between; otherwise every
 * section shows at once. onSaved gets the saved bot.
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
  const [seen, setSeen] = useState<Set<number>>(new Set())
  const [message, setMessage] = useState('')
  const [blocked, setBlocked] = useState('')
  const save = useSaveBot()
  const check = useCheckBot()
  const props: SectionProps = { draft, set: setDraft }
  const last = step === sections.length - 1
  const problemOf = (i: number) => problems[sections[i].id](draft)

  const goTo = (i: number) => {
    setSeen(new Set(seen).add(step))
    setStep(i)
    setBlocked('')
  }
  const runCheck = () => check.mutate({ id: bot?.id, config: draft.config, secrets: draft.secrets })
  const submit = () => {
    const bad = sections.findIndex((_, i) => problemOf(i))
    if (bad >= 0) {
      setBlocked(`${sections[bad].title}: ${problemOf(bad)}`)
      setSeen(new Set(sections.map((_, i) => i)))
      if (guided) setStep(bad)
      else document.getElementById(`irc-${sections[bad].id}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' })
      return
    }
    setBlocked('')
    save.mutate(
      {
        id: bot?.id,
        body: { name: draft.name.trim(), enabled: draft.enabled, config: draft.config, secrets: draft.secrets },
      },
      {
        onSuccess: (r) => {
          setMessage(outcomes[r.outcome] ?? 'Saved.')
          setDraft({ ...draft, secrets: {}, saved: r.bot.secrets })
          onSaved(r.bot)
        },
      },
    )
  }
  useHotkeys([
    {
      keys: 'mod+s',
      label: 'Save the bot',
      group: 'IRC Bots',
      global: true,
      run: (e) => (e.preventDefault(), submit()),
    },
    { keys: 't', label: 'Test the connection', group: 'IRC Bots', run: runCheck },
  ])

  const shown = guided ? [step] : sections.map((_, i) => i)
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault()
        if (guided && !last) goTo(step + 1)
        else submit()
      }}
    >
      {guided && (
        <nav aria-label="Setup steps">
          <ol className={styles.crumbs}>
            {sections.map((s, i) => {
              const bad = seen.has(i) && !!problemOf(i)
              const done = seen.has(i) && !bad
              return (
                <li key={s.id}>
                  <button
                    type="button"
                    className={styles.crumb}
                    data-state={i === step ? 'current' : bad ? 'bad' : done ? 'done' : 'todo'}
                    aria-current={i === step ? 'step' : undefined}
                    title={bad ? problemOf(i) : undefined}
                    onClick={() => goTo(i)}
                  >
                    <span className={styles.num} aria-hidden="true">
                      {bad ? '!' : done ? '✓' : i + 1}
                    </span>
                    {s.title}
                    {bad && <span className="sr-only"> (needs attention)</span>}
                  </button>
                </li>
              )
            })}
          </ol>
        </nav>
      )}
      {shown.map((i) => {
        const s = sections[i]
        const bad = seen.has(i) ? problemOf(i) : undefined
        return (
          <section key={s.id} className={styles.section} aria-labelledby={`irc-${s.id}`}>
            <h2 id={`irc-${s.id}`} className={styles.title}>
              {guided && (
                <span className={styles.count}>
                  Step {i + 1} of {sections.length}
                </span>
              )}
              {s.title}
            </h2>
            {bad && <p className={dialog.error}>{bad}</p>}
            {s.render(props)}
          </section>
        )
      })}
      {check.data && <CheckReport result={check.data} />}
      {(blocked || save.error || check.error) && (
        <p role="alert" className={dialog.error}>
          {blocked || (save.error ?? check.error)?.message}
        </p>
      )}
      {message && !save.isPending && <p role="status">{message}</p>}
      <div className={styles.bar}>
        <Switch
          label="Enabled"
          help={draft.enabled ? 'Connects when saved' : 'Stays disconnected'}
          checked={draft.enabled}
          onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
        />
        <div className={dialog.actions}>
          {onCancel && (
            <Button type="button" variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
          )}
          <Button type="button" shortcut="t" onClick={runCheck} disabled={check.isPending || !!problemOf(0)}>
            {check.isPending ? 'Testing…' : 'Test connection'}
          </Button>
          {guided && step > 0 && (
            <Button type="button" onClick={() => goTo(step - 1)}>
              Back
            </Button>
          )}
          {guided && !last ? (
            <Button type="submit" variant="primary">
              Next: {sections[step + 1].title}
            </Button>
          ) : (
            <Button type="submit" variant="primary" shortcut="mod+s" disabled={save.isPending}>
              {save.isPending ? 'Saving…' : bot ? 'Save' : 'Add bot'}
            </Button>
          )}
        </div>
      </div>
    </form>
  )
}
