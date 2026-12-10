import { usePresets, type BotConfig, type ServerConfig } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select, TextArea } from '../../components/ui/Field'
import { Notice } from '../../components/ui/Notice'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import { applyPreset, lines, serverSecret, type Draft } from './draft'
import { SecretInput } from './SecretInput'
import styles from './BotForm.module.css'

/** What a section edits, and how it changes the draft. */
export type SectionProps = { draft: Draft; set: (d: Draft) => void }

const setConfig = (p: SectionProps, c: Partial<BotConfig>) => p.set({ ...p.draft, config: { ...p.draft.config, ...c } })
const setSecret = (p: SectionProps, name: string, v: string | null | undefined) => {
  const secrets = { ...p.draft.secrets }
  if (v === undefined) delete secrets[name]
  else secrets[name] = v
  p.set({ ...p.draft, secrets })
}
const secretValue = (p: SectionProps, name: string) => (name in p.draft.secrets ? p.draft.secrets[name] : undefined)

export function NetworkSection(p: SectionProps) {
  const { data: presets = [] } = usePresets()
  const c = p.draft.config
  const preset = presets.find((x) => x.id === c.network)
  const setServer = (i: number, s: Partial<ServerConfig>) =>
    setConfig(p, { servers: c.servers.map((x, j) => (j === i ? { ...x, ...s } : x)) })
  return (
    <div className={dialog.fields}>
      <Select
        label="Network"
        value={c.network}
        options={presets.map((x) => ({ value: x.id, label: x.name }))}
        onChange={(id) => {
          const pr = presets.find((x) => x.id === id)
          if (pr) p.set({ ...p.draft, config: applyPreset(c, pr) })
        }}
      />
      {preset && preset.id !== 'custom' && (
        <p className={dialog.info}>
          {preset.accounts} {preset.notes}
        </p>
      )}
      <h3 className={styles.sub}>Servers</h3>
      <p className={dialog.help}>Tried in order; the bot moves to the next when one fails.</p>
      {c.servers.map((s, i) => (
        <div key={i} className={styles.row}>
          <Field label="Host">
            <Input value={s.host} onChange={(e) => setServer(i, { host: e.target.value.trim() })} placeholder="irc.example.net" />
          </Field>
          <Field label="Port">
            <Input
              type="number"
              min={1}
              max={65535}
              value={s.port || ''}
              onChange={(e) => setServer(i, { port: Number(e.target.value) })}
              className={styles.port}
            />
          </Field>
          <Switch
            label="TLS"
            checked={s.tls}
            onChange={(e) => setServer(i, { tls: e.target.checked, port: e.target.checked && s.port === 6667 ? 6697 : s.port })}
          />
          <SecretInput
            label="Server password"
            saved={!!p.draft.saved[serverSecret(s.host, s.port)]}
            value={secretValue(p, serverSecret(s.host, s.port))}
            onChange={(v) => setSecret(p, serverSecret(s.host, s.port), v)}
          />
          <Button
            size="sm"
            variant="ghost"
            aria-label={`Remove server ${s.host || i + 1}`}
            onClick={() => setConfig(p, { servers: c.servers.filter((_, j) => j !== i) })}
          >
            Remove
          </Button>
        </div>
      ))}
      <div>
        <Button size="sm" onClick={() => setConfig(p, { servers: [...c.servers, { host: '', port: 6697, tls: true }] })}>
          Add server
        </Button>
      </div>
    </div>
  )
}

export function IdentitySection(p: SectionProps) {
  const c = p.draft.config
  return (
    <div className={dialog.fields}>
      <Field label="Name in dockarr">
        <Input value={p.draft.name} maxLength={50} onChange={(e) => p.set({ ...p.draft, name: e.target.value })} />
      </Field>
      <div className={styles.pair}>
        <Field label="Nick">
          <Input value={c.nick} maxLength={30} onChange={(e) => setConfig(p, { nick: e.target.value.trim() })} />
        </Field>
        <Field label="Alternative nick">
          <Input value={c.altNick ?? ''} maxLength={30} onChange={(e) => setConfig(p, { altNick: e.target.value.trim() })} />
        </Field>
      </div>
      <div className={styles.pair}>
        <Field label="Ident">
          <Input value={c.ident} maxLength={10} onChange={(e) => setConfig(p, { ident: e.target.value.trim() })} />
        </Field>
        <Field label="Real name">
          <Input value={c.realname} maxLength={100} onChange={(e) => setConfig(p, { realname: e.target.value })} />
        </Field>
      </div>
      <Switch label="Turned on" checked={p.draft.enabled} onChange={(e) => p.set({ ...p.draft, enabled: e.target.checked })} />
    </div>
  )
}

export function LoginSection(p: SectionProps) {
  const c = p.draft.config
  return (
    <div className={dialog.fields}>
      <Segmented
        label="SASL"
        value={c.sasl}
        options={[
          { value: 'none', label: 'No SASL' },
          { value: 'plain', label: 'Account and password' },
          { value: 'external', label: 'Client certificate' },
        ]}
        onChange={(sasl) => setConfig(p, { sasl })}
      />
      {c.sasl === 'plain' && (
        <div className={styles.pair}>
          <Field label="Account">
            <Input value={c.saslUser ?? ''} onChange={(e) => setConfig(p, { saslUser: e.target.value.trim() })} />
          </Field>
          <SecretInput
            label="Password"
            saved={!!p.draft.saved.sasl}
            value={secretValue(p, 'sasl')}
            onChange={(v) => setSecret(p, 'sasl', v)}
          />
        </div>
      )}
      <Select
        label="Services"
        value={c.services}
        options={[
          { value: 'none', label: 'No services login' },
          { value: 'nickserv', label: 'NickServ' },
          { value: 'x', label: 'X (Undernet)' },
          { value: 'q', label: 'Q (QuakeNet)' },
        ]}
        onChange={(v) => setConfig(p, { services: v as BotConfig['services'] })}
      />
      {c.services !== 'none' && (
        <>
          <div className={styles.pair}>
            <Field label="Services account">
              <Input value={c.servicesUser ?? ''} onChange={(e) => setConfig(p, { servicesUser: e.target.value.trim() })} />
            </Field>
            <SecretInput
              label="Services password"
              help="Used to log in without SASL and to take the nick back; {password} in on-connect commands."
              saved={!!p.draft.saved.services}
              value={secretValue(p, 'services')}
              onChange={(v) => setSecret(p, 'services', v)}
            />
          </div>
        </>
      )}
      {(c.sasl === 'external' || c.clientCert) && (
        <>
          <Field label="Client certificate (PEM)">
            <TextArea
              rows={4}
              spellCheck={false}
              value={c.clientCert ?? ''}
              onChange={(e) => setConfig(p, { clientCert: e.target.value })}
            />
          </Field>
          <SecretInput
            label="Client key (PEM)"
            multiline
            saved={!!p.draft.saved.clientKey}
            value={secretValue(p, 'clientKey')}
            onChange={(v) => setSecret(p, 'clientKey', v)}
          />
        </>
      )}
      <Field label="Server certificate fingerprint (SHA-256)">
        <Input
          value={c.fingerprint ?? ''}
          placeholder="Only for a server with a self-signed certificate"
          onChange={(e) => setConfig(p, { fingerprint: e.target.value.trim() })}
        />
      </Field>
    </div>
  )
}

export function ConnectionSection(p: SectionProps) {
  const c = p.draft.config
  return (
    <div className={dialog.fields}>
      <Segmented
        label="Connect"
        value={c.connectVia}
        options={[
          { value: 'direct', label: 'Directly' },
          { value: 'gluetun', label: 'Through the VPN' },
          { value: 'socks5', label: 'SOCKS5 proxy' },
        ]}
        onChange={(connectVia) => setConfig(p, { connectVia })}
      />
      {c.connectVia === 'direct' && (
        <p className={dialog.help}>From this machine's address, or its own VPN if it has one.</p>
      )}
      {c.connectVia === 'gluetun' && (
        <Notice>
          <p>
            Through Gluetun's HTTP proxy, so IRC sees the VPN's address. Turn on Proxy for IRC bots in Gluetun's settings
            and apply the stack first. When the VPN reconnects, so does the bot, and some networks refuse VPN addresses
            without SASL.
          </p>
        </Notice>
      )}
      {c.connectVia === 'socks5' && (
        <div className={styles.pair}>
          <Field label="Proxy (host:port)">
            <Input value={c.socksAddr ?? ''} onChange={(e) => setConfig(p, { socksAddr: e.target.value.trim() })} />
          </Field>
          <Field label="Proxy user">
            <Input value={c.socksUser ?? ''} onChange={(e) => setConfig(p, { socksUser: e.target.value.trim() })} />
          </Field>
          <SecretInput
            label="Proxy password"
            saved={!!p.draft.saved.socks}
            value={secretValue(p, 'socks')}
            onChange={(v) => setSecret(p, 'socks', v)}
          />
        </div>
      )}
      <Field label="On-connect commands">
        <TextArea
          rows={3}
          spellCheck={false}
          value={c.onConnect.join('\n')}
          placeholder="MODE {nick} +x"
          onChange={(e) => setConfig(p, { onConnect: lines(e.target.value) })}
        />
      </Field>
      <span className={dialog.help}>Raw IRC lines, one per line. {'{nick}'}, {'{user}'} and {'{password}'} are filled in.</span>
      <div className={styles.pair}>
        <Field label="Quit message">
          <Input value={c.quit} maxLength={200} onChange={(e) => setConfig(p, { quit: e.target.value })} />
        </Field>
        <Field label="CTCP VERSION reply">
          <Input value={c.ctcpVersion} maxLength={100} onChange={(e) => setConfig(p, { ctcpVersion: e.target.value })} />
        </Field>
      </div>
      <div className={styles.pair}>
        <Field label="Lines at once">
          <Input
            type="number"
            min={1}
            max={20}
            value={c.floodBurst}
            onChange={(e) => setConfig(p, { floodBurst: Number(e.target.value) })}
          />
        </Field>
        <Field label="Seconds per line after that">
          <Input
            type="number"
            min={0.5}
            max={10}
            step={0.5}
            value={c.floodEvery}
            onChange={(e) => setConfig(p, { floodEvery: Number(e.target.value) })}
          />
        </Field>
      </div>
    </div>
  )
}
