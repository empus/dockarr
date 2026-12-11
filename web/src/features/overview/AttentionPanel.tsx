import { Link } from '@tanstack/react-router'
import { useEvents } from '../../api/events'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { EventList } from '../events/EventList'

const shown = 6

/** The problems and warnings open now, from the event log; nothing when
 *  there are none. */
export function AttentionPanel() {
  const { data, error, hasNextPage } = useEvents('open')
  const open = data?.pages.flat() ?? []
  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (open.length === 0) return null
  return (
    <Panel title={`Needs attention · ${open.length}${hasNextPage ? '+' : ''}`}>
      <EventList events={open.slice(0, shown)} />
      <p>
        <Link to="/events">{open.length > shown ? 'All of them on the Events page' : 'Events page'}</Link>
      </p>
    </Panel>
  )
}
