import { type Schemas, day, hour, minute, now, unixAgo } from './types.ts'

type Tally = Schemas['Tally']

/** A repeatable pseudo-random number in [0, 1) for a seed. */
const rand = (seed: number) => {
  const x = Math.sin(seed * 9301 + 49297) * 233280
  return x - Math.floor(x)
}

const users = [
  { id: 1, name: 'alex', platform: 'Apple TV', share: 0.34 },
  { id: 2, name: 'sam', platform: 'Roku', share: 0.24 },
  { id: 3, name: 'jordan', platform: 'Chrome', share: 0.18 },
  { id: 4, name: 'riley', platform: 'iOS', share: 0.14 },
  { id: 5, name: 'casey', platform: 'Android TV', share: 0.1 },
]

const movies = [
  ['Big Buck Bunny', 2008],
  ['Sintel', 2010],
  ['Tears of Steel', 2012],
  ['Elephants Dream', 2006],
  ['Cosmos Laundromat', 2015],
  ['Sprite Fright', 2021],
  ['Charade', 1963],
  ['His Girl Friday', 1940],
  ['The General', 1926],
  ['Night of the Living Dead', 1968],
] as const

const shows = [
  ['The Lighthouse Keepers', 2024],
  ['Harbour Lights', 2022],
  ['Midnight Bakery', 2023],
  ['Orbital Gardeners', 2025],
  ['Paper Moon Detectives', 2021],
] as const

const tally = (plays: number, minutes: number): Tally => ({ plays, seconds: Math.round(plays * minutes * 60) })

const isoDay = (t: number) => new Date(t).toISOString().slice(0, 10)

/** Plays and watch time for the last `days` days (7 by default in the demo). */
export function summary(q: URLSearchParams): Schemas['Summary'] {
  const days = Math.min(Number(q.get('days')) || 30, 90)
  const cats = Array.from({ length: days }, (_, i) => isoDay(now - (days - 1 - i) * day * 1000))
  const weekend = (i: number) => [0, 6].includes(new Date(cats[i]).getUTCDay())
  const per = (i: number, base: number, seed: number) =>
    Math.round(base * (weekend(i) ? 1.6 : 1) * (0.6 + rand(i * 7 + seed) * 0.8))
  const series = (key: string, label: string, base: number, mins: number, seed: number) => ({
    key,
    label,
    values: cats.map((_, i) => tally(per(i, base, seed), mins)),
  })
  const media = [series('movie', 'Movies', 3, 105, 1), series('episode', 'TV', 9, 42, 2)]
  const streams = [
    series('direct play', 'Direct play', 8, 55, 3),
    series('copy', 'Direct stream', 2, 55, 4),
    series('transcode', 'Transcode', 2, 55, 5),
  ]
  const sum = (list: { values: Tally[] }[]) =>
    list.flatMap((s) => s.values).reduce((a, t) => ({ plays: a.plays + t.plays, seconds: a.seconds + t.seconds }), {
      plays: 0,
      seconds: 0,
    })
  const total = sum(media)
  const transcodes = sum(streams.slice(2)).plays
  const heatmap = Array.from({ length: 7 }, (_, d) =>
    Array.from({ length: 24 }, (_, h) => {
      const evening = h >= 18 && h <= 23 ? 3 : h >= 12 && h < 18 ? 1.2 : h < 2 ? 1 : 0.15
      const weekendBoost = d === 0 || d === 6 ? 1.5 : 1
      return tally(Math.round(evening * weekendBoost * (days / 7) * rand(d * 24 + h)), 50)
    }),
  )
  return {
    from: cats[0],
    to: cats[cats.length - 1],
    since: unixAgo(400 * day),
    granularity: 'day',
    partial: false,
    totals: { ...total, titles: Math.round(total.plays * 0.55), transcodes, users: users.length },
    media: { categories: cats, series: media },
    streams: { categories: cats, series: streams },
    heatmap,
    platforms: users.map((u) => ({
      name: u.platform,
      plays: Math.round(total.plays * u.share),
      seconds: Math.round(total.seconds * u.share),
    })),
    users: users.map((u, i) => ({
      id: u.id,
      name: u.name,
      thumb: '',
      platform: u.platform,
      plays: Math.round(total.plays * u.share),
      seconds: Math.round(total.seconds * u.share),
      titles: Math.round(total.plays * u.share * 0.6),
      transcodes: Math.round(transcodes * u.share),
      lastPlayed: unixAgo((i + 1) * 3 * hour),
    })),
    cards: cards(days),
  }
}

function cards(days: number): Schemas['Card'][] {
  const scale = days / 7
  return [
    {
      stat_id: 'top_movies',
      stat_title: 'Most watched movies',
      rows: movies.slice(0, 6).map(([title, year], i) => ({
        title,
        year,
        total_plays: Math.round((9 - i) * scale),
        total_duration: Math.round((9 - i) * scale * 5400),
        rating_key: 100 + i,
        media_type: 'movie',
        thumb: '',
      })),
    },
    {
      stat_id: 'top_tv',
      stat_title: 'Most watched TV',
      rows: shows.map(([title, year], i) => ({
        title,
        grandparent_title: title,
        year,
        total_plays: Math.round((24 - i * 4) * scale),
        total_duration: Math.round((24 - i * 4) * scale * 2500),
        rating_key: 200 + i,
        media_type: 'episode',
        thumb: '',
        grandparent_thumb: '',
      })),
    },
    {
      stat_id: 'most_concurrent',
      stat_title: 'Most concurrent streams',
      rows: [{ title: 'Concurrent streams', count: 4, total_plays: 0, started: isoDay(now - 2 * day * 1000) + ' 21:14' }],
    },
  ]
}

export const plexUsers: Schemas['User'][] = users.map((u, i) => ({
  user_id: u.id,
  username: u.name,
  friendly_name: u.name,
  user_thumb: '',
  platform: u.platform,
  player: u.platform,
  plays: Math.round(1400 * u.share),
  duration: Math.round(1400 * u.share * 3000),
  is_active: 1,
  last_played: shows[i % shows.length][0],
  last_seen: unixAgo((i + 1) * 3 * hour),
}))

export function plexMedia(): Schemas['Media'] {
  return {
    libraries: [
      lib(1, 'Movies', 'movie', 214, 0, 0, 640),
      lib(2, 'TV Shows', 'show', 38, 112, 1490, 2210),
    ],
    cards: cards(30),
  }
}

function lib(id: number, name: string, type: string, count: number, parents: number, children: number, plays: number) {
  return {
    section_id: id,
    section_name: name,
    section_type: type,
    count,
    parent_count: parents,
    child_count: children,
    plays,
    duration: plays * 3200,
    last_accessed: unixAgo(2 * hour),
    last_played: type === 'movie' ? 'Sintel' : 'The Lighthouse Keepers',
    thumb: '',
  }
}

/** The latest plays, newest first. */
export function history(q: URLSearchParams): Schemas['HistoryPage'] {
  const length = Number(q.get('length')) || 25
  const rows = Array.from({ length }, (_, i): Schemas['Play'] => {
    const u = users[i % users.length]
    const movie = i % 3 === 1
    const [title, year] = movie ? movies[i % movies.length] : shows[i % shows.length]
    const episode = (i % 8) + 1
    const started = unixAgo(i * 2.3 * hour + 20 * minute)
    const minutes = movie ? 96 : 44
    const decision = i % 5 === 3 ? 'transcode' : i % 4 === 2 ? 'copy' : 'direct play'
    return {
      row_id: 5000 - i,
      rating_key: 300 + i,
      user_id: u.id,
      friendly_name: u.name,
      title: movie ? title : `Episode ${episode}`,
      full_title: movie ? title : `${title} - Episode ${episode}`,
      grandparent_title: movie ? '' : title,
      parent_title: movie ? '' : 'Season 2',
      media_type: movie ? 'movie' : 'episode',
      media_index: movie ? 0 : episode,
      parent_media_index: movie ? 0 : 2,
      year,
      thumb: '',
      started,
      stopped: started + minutes * 60,
      play_duration: minutes * 60 * (i % 6 === 5 ? 0.4 : 1),
      paused_counter: 0,
      percent_complete: i % 6 === 5 ? 40 : 100,
      watched_status: i % 6 === 5 ? 0.5 : 1,
      platform: u.platform,
      player: u.platform,
      product: 'Plex',
      location: i % 4 === 3 ? 'wan' : 'lan',
      transcode_decision: decision,
      live: 0,
    }
  })
  return { rows, total: 1284 }
}

const session = (
  i: number,
  user: string,
  show: string,
  title: string,
  progress: number,
  decision: string,
  state = 'playing',
): Schemas['Session'] => ({
  session_key: String(40 + i),
  rating_key: 400 + i,
  friendly_name: user,
  user_thumb: '',
  full_title: show ? `${show} - ${title}` : title,
  title,
  grandparent_title: show,
  thumb: '',
  grandparent_thumb: '',
  media_type: show ? 'episode' : 'movie',
  media_index: show ? 4 : 0,
  parent_media_index: show ? 2 : 0,
  year: show ? 2024 : 2012,
  duration: (show ? 44 : 12) * 60_000,
  view_offset: Math.round((show ? 44 : 12) * 60_000 * progress),
  progress_percent: Math.round(progress * 100),
  state,
  platform: i ? 'Roku' : 'Apple TV',
  player: i ? 'Living Room' : 'Apple TV',
  product: 'Plex',
  location: 'lan',
  quality_profile: decision === 'transcode' ? '4 Mbps 720p' : 'Original',
  stream_video_full_resolution: decision === 'transcode' ? '720p' : '1080p',
  transcode_decision: decision,
  bandwidth: decision === 'transcode' ? 4200 : 9800,
  live: 0,
})

export const activity: Schemas['Activity'] = {
  stream_count: 2,
  stream_count_direct_play: 1,
  stream_count_direct_stream: 0,
  stream_count_transcode: 1,
  total_bandwidth: 14000,
  lan_bandwidth: 14000,
  wan_bandwidth: 0,
  sessions: [
    session(0, 'alex', '', 'Tears of Steel', 0.42, 'direct play'),
    session(1, 'sam', 'The Lighthouse Keepers', 'Fog Signals', 0.71, 'transcode', 'paused'),
  ],
}
