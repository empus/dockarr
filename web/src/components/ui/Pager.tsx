import { useHotkeys } from '../../lib/hotkeys'
import { Button } from './Button'
import styles from './Pager.module.css'

/** Previous and next buttons for a paged list, also on p and n. page
 *  starts at 0; group names the shortcuts in the help. */
export function Pager({
  page,
  pages,
  onPage,
  group,
}: {
  page: number
  pages: number
  onPage: (page: number) => void
  group: string
}) {
  const go = (p: number) => onPage(Math.min(pages - 1, Math.max(0, p)))
  useHotkeys([
    { keys: 'n', label: 'Next page', group, run: () => go(page + 1) },
    { keys: 'p', label: 'Previous page', group, run: () => go(page - 1) },
  ])
  return (
    <div className={styles.pager}>
      <Button size="sm" shortcut="p" onClick={() => go(page - 1)} disabled={page === 0}>
        Previous
      </Button>
      <span className="muted">
        Page {page + 1} of {pages}
      </span>
      <Button size="sm" shortcut="n" onClick={() => go(page + 1)} disabled={page + 1 >= pages}>
        Next
      </Button>
    </div>
  )
}
