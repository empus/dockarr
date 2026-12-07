import { useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type MediaDetails = components['schemas']['Details']
export type MediaLink = components['schemas']['Link']

/** An item, named by its Plex rating key, by its series' or film's ID in
 *  Sonarr or Radarr (with an episode's ID in Sonarr), or by its TMDB ID as
 *  Seerr knows it. */
export type MediaRef =
  { plex: string } | { app: 'sonarr' | 'radarr'; id: number; episode?: number } | { tmdb: number; type: 'movie' | 'tv' }

/** What the page already shows about an item, while its details load. */
export type MediaPreview = { title: string; subtitle?: string; poster?: string }

/** What every app knows about an item, read when its details panel opens. */
export function useMediaDetails(ref: MediaRef | undefined) {
  return useQuery({
    queryKey: ['media', ref],
    queryFn: () =>
      unwrap(
        api.GET('/api/media', {
          params: { query: ref && 'plex' in ref ? { plex: ref.plex } : { ...ref } },
        }),
      ),
    enabled: !!ref,
    staleTime: 60_000,
    retry: false,
  })
}
