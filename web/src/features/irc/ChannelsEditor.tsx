import { useState } from 'react'
import { alertPresets, categories, useCommands, type ChannelConfig } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import { Collapsible } from '../../components/ui/Collapsible'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, TextArea } from '../../components/ui/Field'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import { secretValue, setSecret, type SectionProps } from './BotSections'
import { channelSecret, lines, newChannel } from './draft'
import { SecretInput } from './SecretInput'
import styles from './BotForm.module.css'

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x))

/** The bot's channels: each one's alerts, what commands work there, and how replies look. */
export function ChannelsSection(p: SectionProps) {
  const c = p.draft.config
  const [adding, setAdding] = useState('')
  const setChannels = (channels: ChannelConfig[]) => p.set({ ...p.draft, config: { ...c, channels } })
  const setChannel = (i: number, ch: Partial<ChannelConfig>) =>
    setChannels(c.channels.map((x, j) => (j === i ? { ...x, ...ch } : x)))
  const name = adding.trim() && (/^[#&+!]/.test(adding.trim()) ? adding.trim() : '#' + adding.trim())
  const taken = !!name && c.channels.some((x) => x.name.toLowerCase() === name.toLowerCase())
  const add = () => {
    if (!name || taken) return
    const ch = newChannel(name)
    // The first channel gets the operations alerts, a second the media ones.
    ch.alerts = c.channels.length === 0 ? [...alertPresets.ops] : c.channels.length === 1 ? [...alertPresets.media] : []
    setChannels([...c.channels, ch])
    setAdding('')
  }
  return (
    <div className={dialog.fields}>
      {c.channels.length === 0 && (
        <div className={styles.suggest}>
          <p>Suggested:</p>
          <ul>
            <li>
              <strong>A private operations channel</strong> (e.g. #yourname-ops) for problems and fixes.
            </li>
            <li>
              <strong>A media channel</strong> for what's been imported and requests that are ready.
            </li>
          </ul>
          <p className={dialog.help}>The first channel you add gets the operations alerts, a second the media ones.</p>
        </div>
      )}
      {c.channels.map((ch, i) => (
        <fieldset key={ch.name} className={styles.channel}>
          <legend className={styles.legend}>{ch.name}</legend>
          <AlertGrid value={ch.alerts} onChange={(alerts) => setChannel(i, { alerts })} name={ch.name} />
          <Segmented
            label={`Commands in ${ch.name}`}
            value={ch.commands}
            options={[
              { value: 'all', label: 'All commands' },
              { value: 'read', label: 'Only ones that change nothing' },
              { value: 'none', label: 'No commands' },
            ]}
            onChange={(commands) => setChannel(i, { commands })}
          />
          <Collapsible title="More for this channel" summary="Key, replies, invite and unban">
            <div className={dialog.fields}>
              <div className={styles.pair}>
                <SecretInput
                  label="Channel key"
                  saved={!!p.draft.saved[channelSecret(ch.name)]}
                  value={secretValue(p, channelSecret(ch.name))}
                  onChange={(v) => setSecret(p, channelSecret(ch.name), v)}
                />
                <Field label="Command character here">
                  <Input
                    value={ch.commandChar ?? ''}
                    maxLength={3}
                    placeholder={c.commandChar}
                    onChange={(e) => setChannel(i, { commandChar: e.target.value.trim() })}
                  />
                </Field>
                <Field label="When it's invite only, send">
                  <Input
                    value={ch.inviteCmd ?? ''}
                    placeholder={`PRIVMSG ChanServ :INVITE ${ch.name}`}
                    onChange={(e) => setChannel(i, { inviteCmd: e.target.value })}
                  />
                </Field>
                <Field label="When banned, send">
                  <Input
                    value={ch.unbanCmd ?? ''}
                    placeholder={`PRIVMSG ChanServ :UNBAN ${ch.name}`}
                    onChange={(e) => setChannel(i, { unbanCmd: e.target.value })}
                  />
                </Field>
              </div>
              <Segmented
                label="Bold and colour"
                value={ch.format}
                options={[
                  { value: 'auto', label: 'Unless the channel blocks it' },
                  { value: 'on', label: 'Always' },
                  { value: 'off', label: 'Never' },
                ]}
                onChange={(format) => setChannel(i, { format })}
              />
              <span className={dialog.help}>Bold and colour in replies and alerts.</span>
              <div className={styles.grid}>
                <Switch
                  label="Emoji"
                  help="Before alerts and headings"
                  checked={ch.emoji}
                  onChange={(e) => setChannel(i, { emoji: e.target.checked })}
                />
                <Switch
                  label="Long replies go privately"
                  help="Instead of filling the channel"
                  checked={ch.longToPm}
                  onChange={(e) => setChannel(i, { longToPm: e.target.checked })}
                />
              </div>
            </div>
          </Collapsible>
          <div>
            <Button size="sm" variant="ghost" onClick={() => setChannels(c.channels.filter((_, j) => j !== i))}>
              Remove {ch.name}
            </Button>
          </div>
        </fieldset>
      ))}
      <div className={styles.addRow}>
        <Field label={c.channels.length ? 'Add another channel' : 'Add a channel'}>
          <Input
            value={adding}
            placeholder="#media"
            onChange={(e) => setAdding(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                add()
              }
            }}
          />
        </Field>
        <Button onClick={add} disabled={!name || taken}>
          Add
        </Button>
      </div>
      {taken && <p className={dialog.error}>{name} is already in the list.</p>}
    </div>
  )
}

/** Which alert categories a channel takes, with the Ops and Media presets. */
function AlertGrid({ value, onChange, name }: { value: string[]; onChange: (v: string[]) => void; name: string }) {
  const toggle = (id: string, on: boolean) => onChange(on ? [...value, id] : value.filter((x) => x !== id))
  const preset = sameSet(value, alertPresets.ops)
    ? 'ops'
    : sameSet(value, alertPresets.media)
      ? 'media'
      : value.length
        ? 'custom'
        : 'none'
  return (
    <div role="group" aria-label={`Alerts in ${name}`} className={styles.alerts}>
      <div className={styles.alertHead}>
        <h4 className={styles.sub}>Alerts</h4>
        <Segmented
          label={`Alert preset for ${name}`}
          value={preset}
          options={[
            { value: 'ops', label: 'Operations' },
            { value: 'media', label: 'Media' },
            { value: 'none', label: 'None' },
            ...(preset === 'custom' ? [{ value: 'custom' as const, label: 'Your choice' }] : []),
          ]}
          onChange={(v) => v !== 'custom' && onChange(v === 'none' ? [] : [...alertPresets[v]])}
        />
      </div>
      <div className={styles.grid}>
        {categories.map((cat) => (
          <Switch
            key={cat.id}
            label={cat.label}
            help={cat.help}
            checked={value.includes(cat.id)}
            onChange={(e) => toggle(cat.id, e.target.checked)}
          />
        ))}
      </div>
    </div>
  )
}

/** The command character, what strangers may use, and who's mentioned on problems. */
export function CommandsSection(p: SectionProps) {
  const c = p.draft.config
  const { data: commands = [] } = useCommands()
  const openable = commands.filter((x) => (x.role === 'user' || x.role === 'anyone') && !x.changes)
  const set = (patch: Partial<typeof c>) => p.set({ ...p.draft, config: { ...c, ...patch } })
  return (
    <div className={dialog.fields}>
      <div className={styles.pair}>
        <div>
          <Field label="Command character">
            <Input value={c.commandChar} maxLength={3} onChange={(e) => set({ commandChar: e.target.value.trim() })} />
          </Field>
          <span className={dialog.help}>
            As in {c.commandChar || '!'}status. "{c.nick}: status" works too, and private messages need no character.
          </span>
        </div>
        <div>
          <Field label="Mention on problems">
            <TextArea
              rows={2}
              value={c.highlight.join('\n')}
              placeholder="One nick per line"
              onChange={(e) => set({ highlight: lines(e.target.value) })}
            />
          </Field>
          <span className={dialog.help}>Named in a problem alert, only when they're in the channel.</span>
        </div>
      </div>
      <div role="group" aria-label="Commands anyone may use" className={styles.alerts}>
        <h4 className={styles.sub}>Anyone may use</h4>
        <p className={dialog.help}>
          People who aren't the bot's users. Commands that change things always need a user.
        </p>
        <div className={styles.grid}>
          {openable.map((cmd) => (
            <Switch
              key={cmd.name}
              label={cmd.name}
              help={cmd.summary}
              checked={c.anyoneMay.includes(cmd.name)}
              onChange={(e) =>
                set({
                  anyoneMay: e.target.checked ? [...c.anyoneMay, cmd.name] : c.anyoneMay.filter((x) => x !== cmd.name),
                })
              }
            />
          ))}
        </div>
      </div>
    </div>
  )
}
