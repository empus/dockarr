import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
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
export type CalendarItem = components['schemas']['CalendarItem']
export type Found = components['schemas']['Found']
export type Watched = components['schemas']['Watched']
export type Monitor = 'all' | 'future' | 'firstSeason' | 'latestSeason'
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

/** Episodes airing and films released from start until end. */
export function useCalendar(start: Date, end: Date, enabled = true) {
  const query = { start: start.toISOString(), end: end.toISOString() }
  return useQuery({
    queryKey: ['downloads', 'calendar', query],
    queryFn: () => unwrap(api.GET('/api/downloads/calendar', { params: { query } })),
    placeholderData: keepPreviousData,
    refetchInterval: 5 * 60_000,
    enabled,
  })
}

/** Shows (TheTVDB, through Sonarr) or films (TMDB, through Radarr) matching term. */
export function useLookup(app: Arr, term: string) {
  return useQuery({
    queryKey: ['downloads', 'lookup', app, term],
    queryFn: () => unwrap(api.GET('/api/downloads/lookup', { params: { query: { app, term } } })),
    enabled: term.trim() !== '',
    staleTime: 5 * 60_000,
    retry: false,
  })
}

/** Sonarr's or Radarr's quality profiles, and the one dockarr set up. */
export function useProfiles(app: Arr, enabled = true) {
  return useQuery({
    queryKey: ['downloads', 'profiles', app],
    queryFn: () => unwrap(api.GET('/api/downloads/profiles', { params: { query: { app } } })),
    staleTime: 5 * 60_000,
    enabled,
  })
}

/** The shows Sonarr or the films Radarr is monitoring, by title. */
export function useMonitored(app: Arr, enabled = true) {
  return useQuery({
    queryKey: ['downloads', 'monitored', app],
    queryFn: () => unwrap(api.GET('/api/downloads/monitored', { params: { query: { app } } })),
    staleTime: 60_000,
    enabled,
  })
}

/** Stops Sonarr or Radarr watching for a show or film; it keeps its files. */
export function useUnmonitor() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (b: { app: Arr; id: number }) => unwrap(api.POST('/api/downloads/unmonitor', { body: b })),
    onSuccess: (_, b) => qc.invalidateQueries({ queryKey: ['downloads', 'monitored', b.app] }),
  })
}

/** Adds a show or film to Sonarr or Radarr, which then search for it. */
export function useAddTitle() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (b: { app: Arr; remoteId: number; profile: number; monitor: Monitor }) =>
      unwrap(api.POST('/api/downloads/add', { body: b })),
    onSuccess: (_, b) => qc.invalidateQueries({ queryKey: ['downloads', 'monitored', b.app] }),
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

/** Has qBittorrent check a torrent's files on disk again. */
export function useRecheckDownload() {
  return useMutation({
    mutationFn: (b: DownloadRef) => unwrap(api.POST('/api/downloads/recheck', { body: b })),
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
