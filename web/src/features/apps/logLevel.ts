export const levels = ['info', 'warn', 'error', 'debug'] as const
export type Level = (typeof levels)[number]

const patterns: [Level, RegExp][] = [
  ['error', /\b(ERR|ERROR|Error|FATAL|Fatal|fatal|panic|PANIC|CRIT)\b/],
  ['warn', /\b(WRN|WARN|Warn|WARNING|Warning|warning)\b/],
  ['debug', /\b(DBG|DEBUG|Debug|TRACE|Trace|trace)\b/],
]

/** Best-effort log level from common formats (*arr, Go slog, Python, s6). */
export function levelOf(line: string): Level {
  return patterns.find(([, re]) => re.test(line))?.[0] ?? 'info'
}
