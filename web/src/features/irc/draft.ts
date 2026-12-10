import type { BotConfig, BotView, ChannelConfig, Preset, SecretChanges } from '../../api/irc'

/** A bot being edited: its settings, the secrets typed in, and which secrets are saved. */
export type Draft = {
  name: string
  enabled: boolean
  config: BotConfig
  secrets: SecretChanges
  saved: Record<string, boolean>
}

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

export const newDraft = (): Draft => ({ name: '', enabled: true, config: defaultConfig(), secrets: {}, saved: {} })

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

/** Applies a network preset: its servers, login method and name. */
export function applyPreset(c: BotConfig, p: Preset): BotConfig {
  return {
    ...c,
    network: p.id,
    servers: p.servers.length ? structuredClone(p.servers) : c.servers,
    sasl: p.sasl ? (c.sasl === 'none' ? 'plain' : c.sasl) : c.sasl === 'external' ? 'external' : 'none',
    services: p.services as BotConfig['services'],
  }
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
