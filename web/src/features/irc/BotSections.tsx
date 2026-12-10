import { usePresets, type BotConfig, type ServerConfig } from '../../api/irc'
import { Button } from '../../components/ui/Button'
import { Collapsible } from '../../components/ui/Collapsible'
import dialog from '../../components/ui/Dialog.module.css'
import { Field, Input, Select, TextArea } from '../../components/ui/Field'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import { lines, serverSecret, withPreset, type Draft } from './draft'
import { SecretInput } from './SecretInput'
import { VpnProxy } from './VpnProxy'
import styles from './BotForm.module.css'

/** What a section edits, and how it changes the draft. */
export type SectionProps = { draft: Draft; set: (d: Draft) => void }

const setConfig = (p: SectionProps, c: Partial<BotConfig>) => p.set({ ...p.draft, config: { ...p.draft.config, ...c } })
export const setSecret = (p: SectionProps, name: string, v: string | null | undefined) => {
  const secrets = { ...p.draft.secrets }
  if (v === undefined) delete secrets[name]
  else secrets[name] = v
  p.set({ ...p.draft, secrets })
}
export const secretValue = (p: SectionProps, name: string) =>
  name in p.draft.secrets ? p.draft.secrets[name] : undefined

const servicesName: Record<string, string> = { nickserv: 'NickServ', x: 'X', q: 'Q' }

export function NetworkSection(p: SectionProps) {
  const { data: presets = [] } = usePresets()
  const c = p.draft.config
  const preset = presets.find((x) => x.id === c.network)
  const setServer = (i: number, s: Partial<ServerConfig>) =>
    setConfig(p, { servers: c.servers.map((x, j) => (j === i ? { ...x, ...s } : x)) })
  return (
    <div className={dialog.fields}>
      <div className={styles.narrow}>
        <Field label="Network">
          <Select
            label="Network"
            value={c.network}
            options={presets.map((x) => ({ value: x.id, label: x.name }))}
            onChange={(id) => {
              const pr = presets.find((x) => x.id === id)
              if (pr) p.set(withPreset(p.draft, pr, presets))
            }}
          />
        </Field>
      </div>
      {preset && preset.id !== 'custom' && (
        <dl className={styles.about}>
          <dt>Users</dt>
          <dd>{preset.accounts}</dd>
          {preset.notes && (
            <>
              <dt>Good to know</dt>
              <dd>{preset.notes}</dd>
            </>
          )}
        </dl>
      )}
      <div>
        <h3 className={styles.sub}>Servers</h3>
        <p className={dialog.help}>Tried in order. When one fails, the bot moves to the next.</p>
      </div>
      {c.servers.map((s, i) => (
        <div key={i} className={styles.server}>
          <div className={styles.serverMain}>
            <Field label="Host">
              <Input
                value={s.host}
                onChange={(e) => setServer(i, { host: e.target.value.trim() })}
                placeholder="irc.example.net"
              />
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
              onChange={(e) =>
                setServer(i, {
                  tls: e.target.checked,
                  port:
                    e.target.checked && s.port === 6667 ? 6697 : !e.target.checked && s.port === 6697 ? 6667 : s.port,
                })
              }
            />
          </div>
          <div className={styles.serverMore}>
            <SecretInput
              label="Server password"
              help="Only if the server asks for one."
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
              Remove server
            </Button>
          </div>
        </div>
      ))}
      <div>
        <Button
          size="sm"
          onClick={() => setConfig(p, { servers: [...c.servers, { host: '', port: 6697, tls: true }] })}
        >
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
      <span className={dialog.help}>Only shown here, and in dockarr's own alerts about the bot.</span>
      <div className={styles.pair}>
        <Field label="Nick">
          <Input value={c.nick} maxLength={30} onChange={(e) => setConfig(p, { nick: e.target.value.trim() })} />
        </Field>
        <Field label="Alternative nick">
          <Input
            value={c.altNick ?? ''}
            maxLength={30}
            placeholder="When the nick is taken"
            onChange={(e) => setConfig(p, { altNick: e.target.value.trim() })}
          />
        </Field>
        <Field label="Ident">
          <Input value={c.ident} maxLength={10} onChange={(e) => setConfig(p, { ident: e.target.value.trim() })} />
        </Field>
        <Field label="Real name">
          <Input value={c.realname} maxLength={100} onChange={(e) => setConfig(p, { realname: e.target.value })} />
        </Field>
      </div>
    </div>
  )
}

export function LoginSection(p: SectionProps) {
  const { data: presets = [] } = usePresets()
  const c = p.draft.config
  const preset = presets.find((x) => x.id === c.network)
  const custom = !preset || preset.id === 'custom'
  const canSASL = custom || preset.sasl
  const svc = servicesName[c.services]
  return (
    <div className={dialog.fields}>
      {canSASL ? (
        <>
          <Segmented
            label="SASL login"
            value={c.sasl}
            options={[
              { value: 'none', label: 'No SASL' },
              { value: 'plain', label: 'Account and password' },
              { value: 'external', label: 'Client certificate' },
            ]}
            onChange={(sasl) => setConfig(p, { sasl })}
          />
          <span className={dialog.help}>
            SASL logs the bot in before it joins anything: the best way where the network has it.
          </span>
        </>
      ) : (
        <p className={dialog.info}>
          {preset.name} has no SASL.{' '}
          {svc
            ? `The bot logs in to ${svc} once it's connected.`
            : 'Nicks there aren’t owned, so there is nothing to log in to.'}
        </p>
      )}
      {c.sasl === 'plain' && (
        <div className={styles.pair}>
          <Field label="SASL account">
            <Input value={c.saslUser ?? ''} onChange={(e) => setConfig(p, { saslUser: e.target.value.trim() })} />
          </Field>
          <SecretInput
            label="SASL password"
            saved={!!p.draft.saved.sasl}
            value={secretValue(p, 'sasl')}
            onChange={(v) => setSecret(p, 'sasl', v)}
          />
        </div>
      )}
      {c.sasl === 'external' && <CertFields {...p} />}
      {custom && (
        <div className={styles.narrow}>
          <Field label="Services">
            <Select
              label="Services"
              value={c.services}
              options={[
                { value: 'none', label: 'No services login' },
                { value: 'nickserv', label: 'NickServ' },
                { value: 'x', label: 'X (as on Undernet)' },
                { value: 'q', label: 'Q (as on QuakeNet)' },
              ]}
              onChange={(v) => setConfig(p, { services: v as BotConfig['services'] })}
            />
          </Field>
        </div>
      )}
      {svc && (
        <>
          <h3 className={styles.sub}>{svc} login</h3>
          <div className={styles.pair}>
            <Field label={`${svc} account`}>
              <Input
                value={c.servicesUser ?? ''}
                placeholder={c.services === 'nickserv' ? c.nick : ''}
                onChange={(e) => setConfig(p, { servicesUser: e.target.value.trim() })}
              />
            </Field>
            <SecretInput
              label={`${svc} password`}
              saved={!!p.draft.saved.services}
              value={secretValue(p, 'services')}
              onChange={(v) => setSecret(p, 'services', v)}
            />
          </div>
          <span className={dialog.help}>
            Leave the password empty to not log in. {c.sasl === 'none' ? `Used to log in to ${svc}` : 'Used'}
            {c.services === 'nickserv' ? ' and to take the nick back when someone has it' : ''}. On-connect commands can
            use it as {'{password}'}.
          </span>
        </>
      )}
      <Collapsible title="Certificates" summary="For self-signed servers, or logging in by certificate">
        <div className={dialog.fields}>
          {c.sasl !== 'external' && (
            <>
              <p className={dialog.help}>
                A client certificate logs the bot in where the network knows its fingerprint (CertFP), as on OFTC.
              </p>
              <CertFields {...p} />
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
      </Collapsible>
    </div>
  )
}

function CertFields(p: SectionProps) {
  const c = p.draft.config
  return (
    <div className={styles.pair}>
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
      {c.connectVia === 'gluetun' && <VpnProxy />}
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
      <Collapsible title="More connection settings" summary="On-connect commands, quit message, sending speed">
        <div className={dialog.fields}>
          <Field label="On-connect commands">
            <TextArea
              rows={3}
              spellCheck={false}
              value={c.onConnect.join('\n')}
              placeholder="MODE {nick} +x"
              onChange={(e) => setConfig(p, { onConnect: lines(e.target.value) })}
            />
          </Field>
          <span className={dialog.help}>
            Raw IRC lines, one per line. {'{nick}'}, {'{user}'} and {'{password}'} are filled in.
          </span>
          <div className={styles.pair}>
            <Field label="Quit message">
              <Input value={c.quit} maxLength={200} onChange={(e) => setConfig(p, { quit: e.target.value })} />
            </Field>
            <Field label="CTCP VERSION reply">
              <Input
                value={c.ctcpVersion}
                maxLength={100}
                onChange={(e) => setConfig(p, { ctcpVersion: e.target.value })}
              />
            </Field>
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
          <span className={dialog.help}>
            The bot never sends faster than this, so the server doesn't disconnect it for flooding.
          </span>
        </div>
      </Collapsible>
    </div>
  )
}
