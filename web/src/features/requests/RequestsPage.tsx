import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import {
  useDecideRequest,
  useFailedRequest,
  useRequests,
  type RequestFilter,
  type SeerrRequest,
} from '../../api/requests'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge, type BadgeTone } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { Pager } from '../../components/ui/Pager'
import { Segmented } from '../../components/ui/Segmented'
import { formatAgo, formatCount } from '../../lib/format'
import { MediaButton, MediaEye, PosterEye } from '../media/MediaButton'
import { NotRunning } from '../apps/NotRunning'
import { notRunning, useAppStates } from '../apps/useAppStates'
import { useRole } from '../../api/useRole'
import { RoleNote } from '../../components/ui/RoleNote'
import styles from './RequestsPage.module.css'

const filters: { value: RequestFilter; label: string }[] = [
  { value: 'pending', label: 'Waiting' },
  { value: 'all', label: 'All' },
  { value: 'processing', label: 'In progress' },
  { value: 'available', label: 'Available' },
  { value: 'failed', label: 'Failed' },
]

const media: Record<SeerrRequest['media'], [string, BadgeTone] | null> = {
  unknown: null,
  pending: null,
  processing: ['Not in Plex yet', 'default'],
  partial: ['Partly available', 'info'],
  available: ['Available', 'ok'],
  deleted: ['Deleted', 'default'],
}

const status: Record<SeerrRequest['status'], [string, BadgeTone]> = {
  pending: ['Waiting', 'warn'],
  approved: ['Approved', 'ok'],
  declined: ['Declined', 'default'],
  failed: ['Failed', 'err'],
  completed: ['Done', 'ok'],
}

const poster = (path: string) => `https://image.tmdb.org/t/p/w185${path}`

/** "Season 2", or "Seasons 1–3, 5" with runs collapsed. */
function seasons(s: number[]) {
  if (s.length === 0) return ''
  if (s.length === 1) return `Season ${s[0]}`
  const runs: number[][] = []
  for (const n of [...s].sort((a, b) => a - b)) {
    const last = runs.at(-1)
    if (last && n === last[1] + 1) last[1] = n
    else runs.push([n, n])
  }
  return `Seasons ${runs.map(([a, b]) => (a === b ? a : `${a}–${b}`)).join(', ')}`
}

/** Seerr's requests, to approve or decline, made for a phone. */
export function RequestsPage() {
  const [filter, setFilter] = useState<RequestFilter>('pending')
  const [page, setPage] = useState(0)
  const seerr = useAppStates(['seerr'])?.[0]
  const { data, error, isFetching } = useRequests(filter, page + 1, seerr?.state === 'running')
  const decide = useDecideRequest()
  const failed = useFailedRequest()
  const { canOperate } = useRole()
  const [declining, setDeclining] = useState<SeerrRequest | null>(null)
  const [deleting, setDeleting] = useState<SeerrRequest | null>(null)

  if (seerr && seerr.state !== 'running')
    return (
      <>
        <PageHeader eyebrow="Seerr" title="Requests" />
        {seerr.state === 'off' ? (
          <p className="muted">
            Requests come from Seerr, which is turned off. Turn it on in{' '}
            <Link to="/settings" search={{ step: 'services' }}>
              Settings → Services
            </Link>
            .
          </p>
        ) : (
          <NotRunning apps={notRunning([seerr])} />
        )}
      </>
    )

  return (
    <>
      <PageHeader
        eyebrow="Seerr"
        title="Requests"
        actions={data && data.pending > 0 && <Badge tone="warn">{formatCount(data.pending)} waiting</Badge>}
      />
      <div className={styles.controls}>
        <Segmented
          label="Show"
          value={filter}
          options={filters}
          onChange={(f) => {
            setFilter(f)
            setPage(0)
          }}
        />
      </div>
      {!canOperate && <RoleNote>approve, decline or retry requests</RoleNote>}
      {(decide.error ?? failed.error) && (
        <Notice tone="err">
          <p>{(decide.error ?? failed.error)?.message}</p>
        </Notice>
      )}
      {failed.isSuccess && failed.variables.action === 'retry' && (
        <p role="status" className="muted">
          Sent again: Seerr asks Sonarr or Radarr to add and search for it.
        </p>
      )}
      {error ? (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : data.requests.length === 0 ? (
        <p className="muted">{filter === 'pending' ? 'Nothing is waiting for approval.' : 'No requests here.'}</p>
      ) : (
        <ul className={styles.list} aria-busy={isFetching}>
          {data.requests.map((r) => {
            const busy =
              (decide.isPending && decide.variables?.id === r.id) || (failed.isPending && failed.variables?.id === r.id)
            const m: [string, BadgeTone] | null = r.downloading ? ['Downloading', 'info'] : media[r.media]
            const [label, tone] = status[r.status]
            const details = {
              item: { tmdb: r.tmdbId, type: r.type },
              preview: { title: r.title, subtitle: r.year, poster: r.poster ? poster(r.poster) : undefined },
            }
            return (
              <li key={r.id} className={styles.item}>
                <MediaButton {...details} decorative className={styles.cover}>
                  <PosterEye>
                    {r.poster ? (
                      <img className={styles.poster} src={poster(r.poster)} alt="" loading="lazy" />
                    ) : (
                      <span className={styles.poster} aria-hidden />
                    )}
                  </PosterEye>
                </MediaButton>
                <div className={styles.body}>
                  <div className={styles.title}>
                    <MediaButton {...details}>
                      <strong>
                        {r.title}
                        {r.year && <span className="muted"> ({r.year})</span>}
                      </strong>
                      <MediaEye />
                    </MediaButton>
                  </div>
                  <div className={`muted ${styles.meta}`}>
                    {[
                      r.type === 'movie' ? 'Film' : seasons(r.seasons) || 'Series',
                      r.requestedBy,
                      formatAgo(Date.parse(r.created) / 1000),
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </div>
                  <div className={styles.badges}>
                    <Badge tone={tone}>{label}</Badge>
                    {m && r.status !== 'pending' && <Badge tone={m[1]}>{m[0]}</Badge>}
                    {r.is4k && <Badge tone="accent">4K</Badge>}
                  </div>
                  {canOperate && r.status === 'pending' && (
                    <div className={styles.actions}>
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={busy}
                        aria-label={`Approve ${r.title}`}
                        onClick={() => decide.mutate({ id: r.id, approve: true })}
                      >
                        Approve
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={busy}
                        aria-label={`Decline ${r.title}`}
                        onClick={() => setDeclining(r)}
                      >
                        Decline
                      </Button>
                    </div>
                  )}
                  {canOperate && r.status === 'failed' && (
                    <div className={styles.actions}>
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={busy}
                        aria-label={`Retry ${r.title}`}
                        onClick={() => {
                          decide.reset()
                          failed.mutate({ id: r.id, action: 'retry' })
                        }}
                      >
                        Retry
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={busy}
                        aria-label={`Remove ${r.title}`}
                        onClick={() => setDeleting(r)}
                      >
                        Remove
                      </Button>
                    </div>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {data && data.pages > 1 && <Pager page={page} pages={data.pages} onPage={setPage} group="Requests" />}

      <ConfirmDialog
        open={!!declining}
        title={`Decline ${declining?.title ?? ''}?`}
        confirmLabel="Decline"
        tone="warn"
        onConfirm={() => declining && decide.mutate({ id: declining.id, approve: false })}
        onClose={() => setDeclining(null)}
      >
        <p>{declining?.requestedBy || 'They'} can see it was declined in Seerr, and can ask for it again later.</p>
      </ConfirmDialog>
      <ConfirmDialog
        open={!!deleting}
        title={`Remove the request for ${deleting?.title ?? ''}?`}
        confirmLabel="Remove"
        tone="warn"
        onConfirm={() => {
          decide.reset()
          if (deleting) failed.mutate({ id: deleting.id, action: 'delete' })
        }}
        onClose={() => setDeleting(null)}
      >
        <p>
          It's removed from Seerr. Anything already downloaded stays, and {deleting?.requestedBy || 'they'} can ask for
          it again.
        </p>
      </ConfirmDialog>
    </>
  )
}
