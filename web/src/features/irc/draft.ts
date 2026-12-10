import type { BotConfig, BotView, ChannelConfig, Preset, SecretChanges } from '../../api/irc'

/** A bot being edited: its settings, the secrets typed in, and which secrets are saved. */
export type Draft = {
  name: string
  enabled: boolean
  config: BotConfig
  secrets: SecretChanges
  saved: Record<string, boolean>
}

/** The network a new bot starts on. */
export const defaultNetwork = 'undernet'

export const defaultConfig = (): BotConfig => ({
  network: 'custom',
  servers: [],
  nick: 'dockarr',
  ident: 'dockarr',
  realname: 'dockarr media bot',
  sasl: 'none',
  services: 'none',
  onConnect: [],
  channels: [],
  commandChar: '!',
  anyoneMay: ['help', 'version'],
  floodBurst: 5,
  floodEvery: 2,
  connectVia: 'direct',
  quit: 'dockarr is restarting',
  ctcpVersion: 'dockarr',
  highlight: [],
})

/** A new bot, on the default network once the presets have loaded. */
export function newDraft(presets: Preset[] = []): Draft {
  const d: Draft = { name: '', enabled: true, config: defaultConfig(), secrets: {}, saved: {} }
  const p = presets.find((x) => x.id === defaultNetwork)
  return p ? withPreset(d, p, presets) : d
}

export const draftOf = (b: BotView): Draft => ({
  name: b.name,
  enabled: b.enabled,
  config: structuredClone(b.config),
  secrets: {},
  saved: b.secrets,
})

export const newChannel = (name: string): ChannelConfig => ({
  name,
  alerts: [],
  commands: 'all',
  format: 'auto',
  emoji: true,
  longToPm: true,
})

/** Applies a network preset: its servers and login methods. A network
 *  without SASL turns SASL off. */
export function applyPreset(c: BotConfig, p: Preset): BotConfig {
  return {
    ...c,
    network: p.id,
    servers: p.servers.length ? structuredClone(p.servers) : c.servers,
    sasl: p.sasl || p.id === 'custom' ? c.sasl : 'none',
    services: p.services as BotConfig['services'],
  }
}

/** Applies a preset to a draft, naming the bot after the network unless it
 *  already has a name of its own. */
export function withPreset(d: Draft, p: Preset, presets: Preset[]): Draft {
  const named = d.name !== '' && !presets.some((x) => x.name === d.name)
  return { ...d, name: named || p.id === 'custom' ? d.name : p.name, config: applyPreset(d.config, p) }
}

/** The secret names, as the API knows them. */
export const serverSecret = (host: string, port: number) => `pass:${host.toLowerCase()}:${port}`
export const channelSecret = (name: string) => `key:${name.toLowerCase()}`

/** Lines of a textarea as a list, without blanks. */
export const lines = (s: string) =>
  s
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)

const has = (d: Draft, secret: string) => (secret in d.secrets ? !!d.secrets[secret] : !!d.saved[secret])

/** What's missing in each section, so the steps can say so before saving.
 *  The server checks everything again. */
export const problems: Record<string, (d: Draft) => string | undefined> = {
  network: (d) => {
    const c = d.config
    if (c.servers.length === 0) return 'Add a server.'
    if (c.servers.some((s) => !s.host)) return 'Give every server a host name.'
    if (c.servers.some((s) => !(s.port >= 1 && s.port <= 65535))) return 'Give every server a port from 1 to 65535.'
  },
  identity: (d) => {
    if (!d.name.trim()) return 'Give the bot a name.'
    if (!d.config.nick) return 'Give the bot a nick.'
    if (!/^[A-Za-z[\]\\^_{|}`][A-Za-z0-9[\]\\^_{|}`-]*$/.test(d.config.nick))
      return 'A nick starts with a letter and has no spaces or dots.'
    if (!d.config.ident) return 'Give the bot an ident.'
  },
  login: (d) => {
    const c = d.config
    if (c.sasl === 'plain' && !c.saslUser) return 'Give the SASL account name, or turn SASL off.'
    if (c.sasl === 'plain' && !has(d, 'sasl')) return 'Give the SASL password, or turn SASL off.'
    if (c.sasl === 'external' && !c.clientCert) return 'Paste the client certificate, or turn SASL off.'
    if (c.sasl === 'external' && !has(d, 'clientKey')) return "Paste the client certificate's key, or turn SASL off."
    if (c.services !== 'none' && has(d, 'services') && !c.servicesUser && c.services !== 'nickserv')
      return 'Give the services account name.'
  },
  connection: (d) => {
    if (d.config.connectVia === 'socks5' && !/^[^\s:]+:\d+$/.test(d.config.socksAddr ?? ''))
      return 'Give the SOCKS5 proxy as host:port.'
  },
  channels: () => undefined,
  commands: (d) => (d.config.commandChar.trim() ? undefined : 'Set a command character.'),
}
