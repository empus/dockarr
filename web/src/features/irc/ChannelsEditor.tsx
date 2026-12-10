import { useState } from 'react'
import { alertPresets, categories, useCommands, type ChannelConfig } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, TextArea } from '../../components/ui/Field'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import { channelSecret, lines, newChannel } from './draft'
import type { SectionProps } from './BotSections'
import { SecretInput } from './SecretInput'
import styles from './BotForm.module.css'

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x))

/** The bot's channels, each with its alerts, command policy and formatting, and who may use commands. */
export function ChannelsSection(p: SectionProps) {
  const c = p.draft.config
  const [adding, setAdding] = useState('')
  const setChannels = (channels: ChannelConfig[]) => p.set({ ...p.draft, config: { ...c, channels } })
  const setChannel = (i: number, ch: Partial<ChannelConfig>) =>
    setChannels(c.channels.map((x, j) => (j === i ? { ...x, ...ch } : x)))
  const add = () => {
    let name = adding.trim()
    if (!name) return
    if (!/^[#&+!]/.test(name)) name = '#' + name
    const ch = newChannel(name)
    // The first channel gets the operations alerts, a second the media ones.
    ch.alerts = c.channels.length === 0 ? [...alertPresets.ops] : c.channels.length === 1 ? [...alertPresets.media] : []
    setChannels([...c.channels, ch])
    setAdding('')
  }
  const secret = (name: string) => channelSecret(name)
  return (
    <div className={dialog.fields}>
      {c.channels.length === 0 && (
        <p className={dialog.help}>
          Suggested: a private operations channel (#yourname-ops) for problems and fixes, and a media channel for
          what's been imported and requests that are ready.
        </p>
      )}
      {c.channels.map((ch, i) => (
        <fieldset key={ch.name + i} className={styles.channel}>
          <legend className={styles.legend}>{ch.name}</legend>
          <div className={styles.pair}>
            <SecretInput
              label="Channel key"
              saved={!!p.draft.saved[secret(ch.name)]}
              value={secret(ch.name) in p.draft.secrets ? p.draft.secrets[secret(ch.name)] : undefined}
              onChange={(v) => {
                const secrets = { ...p.draft.secrets }
                if (v === undefined) delete secrets[secret(ch.name)]
                else secrets[secret(ch.name)] = v
                p.set({ ...p.draft, secrets })
              }}
            />
            <Field label="Command character here">
              <Input
                value={ch.commandChar ?? ''}
                maxLength={3}
                placeholder={c.commandChar}
                onChange={(e) => setChannel(i, { commandChar: e.target.value.trim() })}
              />
            </Field>
          </div>
          <div className={styles.pair}>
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
            label="Commands here"
            value={ch.commands}
            options={[
              { value: 'all', label: 'All commands' },
              { value: 'read', label: 'Read-only' },
              { value: 'none', label: 'None' },
            ]}
            onChange={(commands) => setChannel(i, { commands })}
          />
          <Segmented
            label="Bold and colour"
            value={ch.format}
            options={[
              { value: 'auto', label: 'Unless the channel blocks it' },
              { value: 'on', label: 'On' },
              { value: 'off', label: 'Off' },
            ]}
            onChange={(format) => setChannel(i, { format })}
          />
          <div className={styles.switches}>
            <Switch label="Emoji" checked={ch.emoji} onChange={(e) => setChannel(i, { emoji: e.target.checked })} />
            <Switch
              label="Long replies go privately"
              checked={ch.longToPm}
              onChange={(e) => setChannel(i, { longToPm: e.target.checked })}
            />
          </div>
          <AlertGrid value={ch.alerts} onChange={(alerts) => setChannel(i, { alerts })} name={ch.name} />
          <div>
            <Button size="sm" variant="ghost" onClick={() => setChannels(c.channels.filter((_, j) => j !== i))}>
              Remove {ch.name}
            </Button>
          </div>
        </fieldset>
      ))}
      <div className={styles.row}>
        <Field label="Add a channel">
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
        <Button size="sm" onClick={add} disabled={!adding.trim()}>
          Add
        </Button>
      </div>
    </div>
  )
}

/** Which alert categories a channel takes, with the Ops and Media presets. */
function AlertGrid({ value, onChange, name }: { value: string[]; onChange: (v: string[]) => void; name: string }) {
  const toggle = (id: string, on: boolean) => onChange(on ? [...value, id] : value.filter((x) => x !== id))
  return (
    <div role="group" aria-label={`Alerts in ${name}`} className={styles.alerts}>
      <div className={styles.alertHead}>
        <span className="label">Alerts</span>
        <Segmented
          label={`Alert preset for ${name}`}
          value={
            sameSet(value, alertPresets.ops) ? 'ops' : sameSet(value, alertPresets.media) ? 'media' : value.length ? 'custom' : 'none'
          }
          options={[
            { value: 'ops', label: 'Ops' },
            { value: 'media', label: 'Media' },
            { value: 'none', label: 'None' },
            { value: 'custom', label: 'Custom' },
          ]}
          onChange={(v) => v !== 'custom' && onChange(v === 'none' ? [] : [...alertPresets[v]])}
        />
      </div>
      <div className={styles.grid}>
        {categories.map((cat) => (
          <label key={cat.id} className={styles.check} title={cat.help}>
            <input type="checkbox" checked={value.includes(cat.id)} onChange={(e) => toggle(cat.id, e.target.checked)} />
            <span>
              {cat.label}
              <span className={dialog.help}>{cat.help}</span>
            </span>
          </label>
        ))}
      </div>
    </div>
  )
}

/** The command character, what strangers may use, and who's highlighted on problems. */
export function CommandsSection(p: SectionProps) {
  const c = p.draft.config
  const { data: commands = [] } = useCommands()
  const openable = commands.filter((x) => (x.role === 'user' || x.role === 'anyone') && !x.changes)
  const set = (patch: Partial<typeof c>) => p.set({ ...p.draft, config: { ...c, ...patch } })
  return (
    <div className={dialog.fields}>
      <div className={styles.pair}>
        <Field label="Command character">
          <Input value={c.commandChar} maxLength={3} onChange={(e) => set({ commandChar: e.target.value.trim() })} />
        </Field>
        <Field label="Mention on problems">
          <TextArea
            rows={2}
            value={c.highlight.join('\n')}
            placeholder="One nick per line"
            onChange={(e) => set({ highlight: lines(e.target.value) })}
          />
        </Field>
      </div>
      <span className={dialog.help}>
        Commands also work as "{c.nick}: status", and without the character in a private message. Mentioned nicks are
        named only when they're in the channel.
      </span>
      <div role="group" aria-label="Commands anyone may use" className={styles.alerts}>
        <span className="label">Anyone may use</span>
        <div className={styles.grid}>
          {openable.map((cmd) => (
            <label key={cmd.name} className={styles.check} title={cmd.summary}>
              <input
                type="checkbox"
                checked={c.anyoneMay.includes(cmd.name)}
                onChange={(e) =>
                  set({ anyoneMay: e.target.checked ? [...c.anyoneMay, cmd.name] : c.anyoneMay.filter((x) => x !== cmd.name) })
                }
              />
              <span>
                {cmd.name}
                <span className={dialog.help}>{cmd.summary}</span>
              </span>
            </label>
          ))}
        </div>
      </div>
    </div>
  )
}
