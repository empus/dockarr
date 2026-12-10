import type { BotStatus } from '../../api/irc'
import type { Tone } from '../../components/ui/Led'

/** A bot's state as a light and a word. */
export function botTone(s: BotStatus): { tone: Tone; label: string } {
  const c = s.connection
  if (!s.enabled) return { tone: 'off', label: 'Off' }
  switch (c.state) {
    case 'connected':
      return c.channels.some((ch) => !ch.joined) || c.nick !== c.wantNick || c.saslError
        ? { tone: 'warn', label: 'Connected, with problems' }
        : { tone: 'ok', label: 'Connected' }
    case 'connecting':
    case 'registering':
      return { tone: 'info', label: 'Connecting' }
    case 'waiting':
      return { tone: c.banned ? 'err' : 'warn', label: c.banned ? 'Banned; waiting' : 'Reconnecting soon' }
  }
  return { tone: 'off', label: 'Stopped' }
}
