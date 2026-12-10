import { readFile } from 'node:fs/promises'
import { extname } from 'node:path'
import type { BrowserContext, Route } from 'playwright'
import { fixtures, logLines, snapshot, statsSamples } from './fixtures/index.ts'
import type { Schemas } from './fixtures/types.ts'

/** Where the demo is served. Nothing listens here: every request is answered by the routes below. */
export const origin = 'http://localhost:4173'

const dist = new URL('../dist/', import.meta.url)

const types: Record<string, string> = {
  '.html': 'text/html',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.webmanifest': 'application/manifest+json',
}

const templates = Object.keys(fixtures).map((path) => ({
  path: path as keyof typeof fixtures,
  re: new RegExp(`^${path.replace(/\{(\w+)\}/g, '(?<$1>[^/]+)')}$`),
}))

/** API paths the fixtures don't answer, so the script can report them. */
export const missing = new Set<string>()

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

/** A Server-Sent Events body. The long retry keeps EventSource from reconnecting while a page is captured. */
const sse = (route: Route, events: [string, unknown][]) =>
  route.fulfill({
    status: 200,
    headers: { 'content-type': 'text/event-stream', 'cache-control': 'no-cache' },
    body: ['retry: 3600000\n\n', ...events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`)].join(''),
  })

function stream(route: Route, path: string) {
  if (path === '/api/stream/stats')
    return sse(
      route,
      statsSamples().map((s) => ['stats', s]),
    )
  if (path === '/api/stream/downloads') return sse(route, [['downloads', snapshot]])
  if (path === '/api/stream/logs')
    return sse(route, [
      ['logs', ['sonarr', 'radarr', 'qbittorrent', 'gluetun'].flatMap((a) => logLines(a).map((l) => ({ a, ...l })))],
    ])
  const log = path.match(/^\/api\/stream\/logs\/([^/]+)$/)
  if (log)
    return sse(
      route,
      logLines(decodeURIComponent(log[1])).map((l) => ['log', l]),
    )
  return sse(route, [])
}

/** A made-up poster: a gradient whose colour comes from the item's ID. */
function poster(q: URLSearchParams) {
  const hue = (Number(q.get('id')) * 67) % 360
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 3"><defs><linearGradient id="g" x2="0" y2="1"><stop stop-color="hsl(${hue} 45% 42%)"/><stop offset="1" stop-color="hsl(${(hue + 40) % 360} 50% 18%)"/></linearGradient></defs><rect width="2" height="3" fill="url(#g)"/></svg>`
}

function api(route: Route, url: URL, auth: Schemas['StatusOutputBody']) {
  const path = url.pathname
  if (path.startsWith('/api/stream/')) return stream(route, path)
  if (route.request().method() !== 'GET') return json(route, {})
  if (path === '/api/auth/status') return json(route, auth)
  for (const t of templates) {
    const m = path.match(t.re)
    if (!m) continue
    const f = fixtures[t.path] as unknown
    return json(route, typeof f === 'function' ? f(url.searchParams, m.groups ?? {}) : f)
  }
  if (path === '/api/media/poster')
    return route.fulfill({ contentType: 'image/svg+xml', body: poster(url.searchParams) })
  missing.add(path)
  return json(route, { title: 'Not Found', status: 404, detail: `no demo fixture for ${path}` }, 404)
}

async function file(route: Route, path: string) {
  const name = path.replace(/^\/+/, '')
  const ext = extname(name)
  try {
    if (!ext) throw new Error('page')
    return route.fulfill({
      body: await readFile(new URL(name, dist)),
      contentType: types[ext] ?? 'application/octet-stream',
    })
  } catch {
    // The SPA's own routes, like /downloads, are all index.html.
    return route.fulfill({ body: await readFile(new URL('index.html', dist)), contentType: types['.html'] })
  }
}

/** Answers every request the context makes: the built UI from web/dist, the API from the fixtures. */
export async function mock(context: BrowserContext, auth: Schemas['StatusOutputBody']) {
  await context.route(`${origin}/**`, (route) => {
    const url = new URL(route.request().url())
    return url.pathname.startsWith('/api/') ? api(route, url, auth) : file(route, url.pathname)
  })
  // Anything else (there should be nothing) never leaves the machine.
  await context.route(
    (url) => !url.href.startsWith(origin),
    (route) => route.abort(),
  )
}
