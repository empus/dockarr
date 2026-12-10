import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useEventSource } from '../lib/useEventSource'
import { api, unwrap } from './client'
import type { components } from './schema'
import { useStack } from './stack'

export type Snapshot = components['schemas']['Snapshot']
export type Download = components['schemas']['Download']
export type DownloadClient = components['schemas']['DownloadClient']
export type Wanted = components['schemas']['Wanted']
export type Finished = components['schemas']['Finished']
export type Arr = Wanted['app']
export type WantedKind = 'missing' | 'cutoff'
export type DownloadRef = { client: Download['client']; id: string }

/** Which download clients and media apps are turned on. */
export function useDownloadApps() {
  const services = useStack().data?.services
  const on = (id: string) => !!services?.find((s) => s.id === id)?.enabled
  const arrs = (['sonarr', 'radarr'] as const).filter(on)
  return { loaded: !!services, qbit: on('qbittorrent'), sab: on('sabnzbd'), arrs }
}

/** Every download, live: the server reads the clients every two seconds
 *  while this is mounted. */
export function useDownloads(enabled = true) {
  const [snap, setSnap] = useState<Snapshot>()
  useEventSource(enabled ? '/api/stream/downloads' : null, {
    downloads: (d) => setSnap(d as Snapshot),
  })
  return snap
}

/** Downloads still to finish (or to import), and ones seeding. */
export function isActive(d: Download) {
  const waiting = d.media && d.media.state !== 'imported' && d.media.state !== 'downloading'
  return !['seeding', 'done'].includes(d.state) || !!waiting
}

export const wantedPageSize = 25

/** A page of what Sonarr or Radarr still wants. page starts at 1. */
export function useWanted(app: Arr, kind: WantedKind, page: number) {
  return useQuery({
    queryKey: ['downloads', 'wanted', app, kind, page],
    queryFn: () =>
      unwrap(api.GET('/api/downloads/wanted', { params: { query: { app, kind, page, size: wantedPageSize } } })),
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  })
}

/** The latest imports and failures. */
export function useRecent() {
  return useQuery({
    queryKey: ['downloads', 'recent'],
    queryFn: () => unwrap(api.GET('/api/downloads/recent')),
    refetchInterval: 60_000,
  })
}

/** Asks Sonarr or Radarr to search for these, or with none, for everything of that kind. */
export function useSearchWanted() {
  return useMutation({
    mutationFn: (b: { app: Arr; kind: WantedKind; ids?: number[] }) =>
      unwrap(api.POST('/api/downloads/search', { body: b })),
  })
}

export function usePauseDownload() {
  return useMutation({
    mutationFn: ({ pause, ...ref }: DownloadRef & { pause: boolean }) =>
      unwrap(api.POST(pause ? '/api/downloads/pause' : '/api/downloads/resume', { body: ref })),
  })
}

export function useRemoveDownload() {
  return useMutation({
    mutationFn: (b: DownloadRef & { blocklist: boolean }) => unwrap(api.POST('/api/downloads/remove', { body: b })),
  })
}

/** Imports a download Sonarr or Radarr holds for a manual import. */
export function useImportDownload() {
  return useMutation({
    mutationFn: (b: DownloadRef) => unwrap(api.POST('/api/downloads/import', { body: b })),
  })
}

/** Takes a finished download the app finds nothing to import from off its queue. */
export function useClearDownload() {
  return useMutation({
    mutationFn: (b: DownloadRef) => unwrap(api.POST('/api/downloads/clear', { body: b })),
  })
}

/** Blocklists a release Sonarr or Radarr holds, and searches for another. */
export function useRejectDownload() {
  return useMutation({
    mutationFn: (b: DownloadRef) => unwrap(api.POST('/api/downloads/reject', { body: b })),
  })
}
