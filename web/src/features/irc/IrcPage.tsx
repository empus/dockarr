import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useState } from 'react'
import {
  useBots,
  useBotStatuses,
  useCopyBot,
  useDeleteBot,
  usePresets,
  type BotStatus,
  type BotView,
} from '../../api/irc'
import { useRole } from '../../api/useRole'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Kbd } from '../../components/ui/Kbd'
import { Led } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import tabStyles from '../../components/ui/Tabs.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { BotForm } from './BotForm'
import { BotStatusView } from './BotStatusView'
import { CommandsTable } from './CommandsTable'
import { draftOf, newDraft } from './draft'
import { LogPanel } from './LogPanel'
import { botTone } from './status'
import { SeerrGate } from './SeerrGate'
import { UsersPanel } from './UsersPanel'
import styles from './IrcPage.module.css'

export type IrcTab = 'status' | 'settings' | 'users' | 'log'
export type IrcSearch = { bot?: number; tab?: IrcTab; add?: true }

export const validateIrcSearch = (s: Record<string, unknown>): IrcSearch => ({
  ...(Number(s.bot) > 0 ? { bot: Number(s.bot) } : {}),
  ...(['settings', 'users', 'log'].includes(s.tab as string) ? { tab: s.tab as IrcTab } : {}),
  ...(s.add === true || s.add === 'true' ? { add: true as const } : {}),
})

const tabs: { id: IrcTab; label: string; keys: string }[] = [
  { id: 'status', label: 'Status', keys: '1' },
  { id: 'settings', label: 'Settings', keys: '2' },
  { id: 'users', label: 'Users', keys: '3' },
  { id: 'log', label: 'Log', keys: '4' },
]

/** dockarr's IRC Bots: their live state, settings, users and logs. */
export function IrcPage() {
  const { bot: wanted, tab = 'status', add } = useSearch({ from: '/irc' })
  const navigate = useNavigate({ from: '/irc' })
  const { data: bots, error } = useBots()
  const { data: presets } = usePresets()
  const statuses = useBotStatuses()
  const { canAdmin } = useRole()
  const copy = useCopyBot()
  const remove = useDeleteBot()
  const [deleting, setDeleting] = useState<BotView | null>(null)
  const [welcome, setWelcome] = useState(false)

  const bot = bots?.find((b) => b.id === wanted) ?? (add ? undefined : bots?.[0])
  const status = statuses?.find((s) => s.id === bot?.id)
  const go = (search: { bot?: number; tab?: IrcTab; add?: true }) => navigate({ search })
  useHotkeys([
    ...(canAdmin ? [{ keys: 'n', label: 'Add an IRC bot', group: 'IRC Bots', run: () => go({ add: true }) }] : []),
    ...(bot
      ? tabs.map((t) => ({
          keys: t.keys,
          label: `${t.label} tab`,
          group: 'IRC Bots',
          run: () => go({ bot: bot.id, tab: t.id }),
        }))
      : []),
  ])

  if (error) return <p className="muted">{error.message}</p>
  if (!bots) return <p className="muted">Loading…</p>

  return (
    <>
      <PageHeader
        eyebrow={`${bots.length} bot${bots.length === 1 ? '' : 's'}`}
        title="IRC Bots"
        actions={
          canAdmin && (
            <Button variant="primary" shortcut="n" onClick={() => go({ add: true })}>
              Add bot
            </Button>
          )
        }
      />
      {add || bots.length === 0 ? (
        canAdmin ? (
          <div className={styles.stack}>
            <div className={styles.intro}>
              <p>
                <strong>An IRC bot brings dockarr to your IRC channels.</strong> It:
              </p>
              <ul>
                <li>posts dockarr's alerts in the channels you choose;</li>
                <li>answers commands: status, downloads, search, requests and more;</li>
                <li>makes requests as the right person, since each of its users is linked to a Seerr user.</li>
              </ul>
              <p>
                Setup takes six short steps, from the network to the commands. Then you add the bot's users. Every
                setting can be changed later, and changes reach IRC straight away.
              </p>
            </div>
            <SeerrGate>
              {presets ? (
                <BotForm
                  guided
                  initial={newDraft(presets)}
                  onCancel={bots.length ? () => go({}) : undefined}
                  onSaved={(b) => {
                    setWelcome(true)
                    go({ bot: b.id, tab: 'users' })
                  }}
                />
              ) : (
                <p className="muted">Loading…</p>
              )}
            </SeerrGate>
          </div>
        ) : (
          <p className="muted">No IRC Bots yet. An admin can add one.</p>
        )
      ) : (
        <div className={styles.layout}>
          <nav aria-label="Bots" className={styles.list}>
            {bots.map((b) => (
              <BotLink key={b.id} bot={b} status={statuses?.find((s) => s.id === b.id)} current={b.id === bot?.id} />
            ))}
          </nav>
          {bot && (
            <div className={styles.detail}>
              <div className={styles.head}>
                <h2 className={styles.botName}>{bot.name}</h2>
                {canAdmin && (
                  <span className={styles.actions}>
                    <Button
                      size="sm"
                      onClick={() => copy.mutate(bot.id, { onSuccess: (b) => go({ bot: b.id, tab: 'settings' }) })}
                    >
                      Copy
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setDeleting(bot)}>
                      Remove
                    </Button>
                  </span>
                )}
              </div>
              {(copy.error || remove.error) && <p className={styles.err}>{(copy.error ?? remove.error)?.message}</p>}
              <div role="tablist" aria-label="Bot sections" className={tabStyles.tabs}>
                {tabs.map((t) => (
                  <Link
                    key={t.id}
                    role="tab"
                    aria-selected={tab === t.id}
                    className={tab === t.id ? `${tabStyles.tab} ${tabStyles.active}` : tabStyles.tab}
                    to="/irc"
                    search={{ bot: bot.id, ...(t.id === 'status' ? {} : { tab: t.id }) }}
                  >
                    {t.label} <Kbd keys={t.keys} />
                  </Link>
                ))}
              </div>
              {tab === 'status' &&
                (status ? (
                  <BotStatusView bot={bot} status={status} />
                ) : (
                  <p className="muted">Waiting for the bot's state…</p>
                ))}
              {tab === 'settings' &&
                (canAdmin ? (
                  <BotForm key={bot.id} bot={bot} initial={draftOf(bot)} onSaved={() => undefined} />
                ) : (
                  <p className="muted">Only admins can change a bot's settings.</p>
                ))}
              {tab === 'users' && (
                <div className={styles.stack}>
                  {welcome && (
                    <Notice action={<Button onClick={() => setWelcome(false)}>Got it</Button>}>
                      <p>The bot is connecting. Add yourself as its owner, then anyone else who should use it.</p>
                    </Notice>
                  )}
                  <UsersPanel bot={bot.id} channels={bot.config.channels.map((c) => c.name)} />
                  <CommandsTable commandChar={bot.config.commandChar} anyoneMay={bot.config.anyoneMay} />
                </div>
              )}
              {tab === 'log' && <LogPanel bot={bot.id} />}
            </div>
          )}
        </div>
      )}
      <ConfirmDialog
        open={deleting !== null}
        title={`Remove ${deleting?.name ?? ''}`}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => go({}) })}
        onClose={() => setDeleting(null)}
      >
        <p className="muted">The bot quits IRC, and its settings, users and log are deleted.</p>
      </ConfirmDialog>
    </>
  )
}

function BotLink({ bot, status, current }: { bot: BotView; status?: BotStatus; current: boolean }) {
  const { tone, label } = status ? botTone(status) : { tone: 'off' as const, label: 'Unknown' }
  const c = status?.connection
  return (
    <Link
      to="/irc"
      search={{ bot: bot.id }}
      className={current ? `${styles.item} ${styles.current}` : styles.item}
      aria-current={current ? 'page' : undefined}
    >
      <Led tone={tone} label={label} />
      <span>
        <strong>{bot.name}</strong>
        <span className={styles.sub}>{c?.nick ? `${c.nick} on ${c.network || c.server}` : label}</span>
      </span>
    </Link>
  )
}
