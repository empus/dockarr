import type { Arr, WantedKind } from '../../api/downloads'

export type DownloadsTab = 'active' | 'seeding' | 'wanted' | 'recent'
export type Protocol = 'all' | 'torrent' | 'usenet'

/** The Downloads page's place, kept in the URL. Defaults are left out. */
export type DownloadsSearch = {
  tab?: Exclude<DownloadsTab, 'active'>
  /** Active tab: only torrents or only Usenet. */
  only?: Exclude<Protocol, 'all'>
  /** Active tab: only the downloads that need a look. */
  show?: 'attention'
  /** Wanted tab: which app, and missing or below target. */
  app?: Arr
  kind?: Exclude<WantedKind, 'missing'>
}

export function validateDownloadsSearch(s: Record<string, unknown>): DownloadsSearch {
  const out: DownloadsSearch = {}
  if (s.tab === 'seeding' || s.tab === 'wanted' || s.tab === 'recent') out.tab = s.tab
  if (s.only === 'torrent' || s.only === 'usenet') out.only = s.only
  if (s.show === 'attention') out.show = s.show
  if (s.app === 'sonarr' || s.app === 'radarr') out.app = s.app
  if (s.kind === 'cutoff') out.kind = s.kind
  return out
}

/** How the tabs show their items: as cards or a list, with or without posters. */
export type View = { cards: boolean; posters: boolean }
