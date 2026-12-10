import { useOpenByApp } from '../../api/events'
import { Badge } from '../../components/ui/Badge'

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

/** The open problems (or, without any, warnings) of a stack service, from
 *  the event log; nothing when it has none. */
export function ProblemBadge({ id }: { id: string }) {
  const o = useOpenByApp()[id]
  if (!o) return null
  const title = 'On the Events page (g e)'
  return (
    <span title={title}>
      {o.problems ? (
        <Badge tone="err">{plural(o.problems, 'problem')}</Badge>
      ) : (
        <Badge tone="warn">{plural(o.warnings, 'warning')}</Badge>
      )}
    </span>
  )
}
