import { Link } from '@tanstack/react-router'
import { useJump, useSaveBot, type BotStatus, type BotView } from '../../api/irc'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Led } from '../../components/ui/Led'
import { Notice } from '../../components/ui/Notice'
import { LiveStatus, Mono } from '../../components/ui/LiveStatus'
import { Switch } from '../../components/ui/Switch'
import table from '../../components/ui/Table.module.css'
import { formatAgo } from '../../lib/format'
import { formatElapsed, useElapsed } from '../../lib/useElapsed'
import { botTone } from './status'
import styles from './IrcPage.module.css'

const routes: Record<string, string> = {
  direct: 'directly',
  gluetun: 'through the VPN',
  socks5: 'through a SOCKS5 proxy',
}

const stateHelp: Record<string, string> = {
  connected: 'Connected',
  connecting: 'Connecting',
  registering: 'Connecting',
  waiting: 'Waiting to try again',
  stopped: 'Starting',
}

/** A bot's live connection, channels, server features and counters, with
 *  turning it on and off, and reconnecting. */
export function BotStatusView({ bot, status }: { bot: BotView; status: BotStatus }) {
  const c = status.connection
  const { tone, label } = botTone(status)
  const jump = useJump()
  const save = useSaveBot()
  const { canOperate, canAdmin } = useRole()
  const turn = (enabled: boolean) =>
    save.mutate({ id: bot.id, body: { name: bot.name, enabled, config: bot.config, secrets: {} } })
  const since = useElapsed(Date.parse(c.since))
  const retry = c.retryAt ? Math.max(0, Math.round((Date.parse(c.retryAt) - Date.now()) / 1000)) : null
  const failing = status.enabled && c.state !== 'connected' && !!c.lastError
  return (
    <div className={styles.stack}>
      {failing && (
        <Notice
          tone="warn"
          action={
            <Link to="/irc" search={{ bot: bot.id, tab: 'log' }}>
              Open the log
            </Link>
          }
        >
          <p>
            <strong>Can't connect:</strong> {c.lastError}
            {retry !== null && c.state === 'waiting' && <> Trying again in {formatElapsed(retry)}.</>}
          </p>
        </Notice>
      )}
      <LiveStatus tone={tone} label={label} card>
        <dl className={styles.facts}>
          {c.server && (
            <>
              <dt>Server</dt>
              <dd>
                <Mono>{c.server}</Mono> {c.tls ? <Badge tone="ok">TLS</Badge> : <Badge tone="warn">no TLS</Badge>}{' '}
                {c.route && <span className="muted">{routes[c.route] ?? c.route}</span>}
              </dd>
            </>
          )}
          {c.network && (
            <>
              <dt>Network</dt>
              <dd>{c.network}</dd>
            </>
          )}
          {c.nick && (
            <>
              <dt>Nick</dt>
              <dd>
                <Mono>{c.nick}</Mono>
                {c.wantNick && c.nick !== c.wantNick && (
                  <span className="muted"> (wants {c.wantNick}; taking it back)</span>
                )}
              </dd>
            </>
          )}
          <dt>Logged in</dt>
          <dd>{c.account ? <Mono>{c.account}</Mono> : <span className="muted">{c.saslError || 'no'}</span>}</dd>
          {c.state === 'connected' && (
            <>
              <dt>Lag</dt>
              <dd>{c.lagMs} ms</dd>
            </>
          )}
          <dt>For</dt>
          <dd>{formatElapsed(since)}</dd>
          {retry !== null && (
            <>
              <dt>Next try</dt>
              <dd>in {formatElapsed(retry)}</dd>
            </>
          )}
          {c.lastError && !failing && (
            <>
              <dt>Last error</dt>
              <dd className={styles.err}>{c.lastError}</dd>
            </>
          )}
          <dt>Activity</dt>
          <dd>
            {status.stats.commands} commands · {status.stats.alerts} alerts · {c.sent} lines sent · {c.received}{' '}
            received
            {c.queue > 0 && ` · ${c.queue} waiting`}
          </dd>
        </dl>
      </LiveStatus>
      {(canAdmin || canOperate) && (
        <div className={styles.actions}>
          {canAdmin && (
            <Switch
              label="Enabled"
              help={status.enabled ? (stateHelp[c.state] ?? c.state) : 'Stays disconnected'}
              checked={status.enabled}
              disabled={save.isPending}
              onChange={(e) => turn(e.target.checked)}
            />
          )}
          {canOperate && status.enabled && (
            <Button size="sm" onClick={() => jump.mutate({ id: status.id })} disabled={jump.isPending}>
              {c.state === 'stopped' ? 'Connect now' : c.server ? 'Reconnect to the next server' : 'Connect now'}
            </Button>
          )}
          {(jump.error || save.error) && <span className={styles.err}>{(jump.error ?? save.error)?.message}</span>}
        </div>
      )}
      {c.channels.length > 0 && (
        <div className={styles.tableWrap}>
          <table className={`${table.table} ${styles.wrapTable}`}>
            <caption className={styles.caption}>Channels</caption>
            <thead>
              <tr>
                <th scope="col">Channel</th>
                <th scope="col">State</th>
                <th scope="col">Users</th>
                <th scope="col">Last alert</th>
              </tr>
            </thead>
            <tbody>
              {c.channels.map((ch) => {
                const last = status.stats.lastAlert[ch.name]
                return (
                  <tr key={ch.name}>
                    <td>
                      <Mono>{ch.name}</Mono>
                    </td>
                    <td>
                      <Led tone={ch.joined ? 'ok' : 'warn'} label={ch.joined ? 'joined' : 'not joined'} />{' '}
                      {ch.joined ? `joined${ch.modes ? ` as ${ch.modes}` : ''}` : ch.why || 'not joined'}
                    </td>
                    <td>{ch.joined ? ch.users : ''}</td>
                    <td>{last ? formatAgo(Date.parse(last) / 1000) : <span className="muted">none yet</span>}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {c.state === 'connected' && (
        <section aria-label="Server features" className={styles.stack}>
          {status.notes.map((n) => (
            <p key={n} className={styles.note}>
              {n}
            </p>
          ))}
          <p className="muted">
            {c.missingCaps.length === 0
              ? 'The server offers every IRCv3 feature dockarr uses.'
              : `Not offered: ${c.missingCaps.join(', ')}.`}
          </p>
        </section>
      )}
    </div>
  )
}
