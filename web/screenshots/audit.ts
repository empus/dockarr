// Loads every page at phone widths and reports what breaks there: sideways
// scrolling, content wider than the screen, small tap targets and content
// the bottom bar covers. Saves a full-page capture of each for a look.
// Run: node screenshots/audit.ts [output folder]
import { mkdir } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Page } from 'playwright'
import { misc } from './fixtures/index.ts'
import { launch, open, phone, reportMissing, smallPhone, type View } from './harness.ts'

type Visit = { name: string; path: string; auth?: View['auth']; then?: (page: Page) => Promise<unknown> }

const click = (label: string | RegExp) => (page: Page) => page.getByRole('button', { name: label }).first().click()

const visits: Visit[] = [
  { name: 'overview', path: '/' },
  { name: 'apps', path: '/apps' },
  { name: 'app-logs', path: '/apps/sonarr' },
  { name: 'app-info', path: '/apps/sonarr?tab=info' },
  { name: 'app-settings', path: '/apps/sonarr?tab=settings' },
  { name: 'downloads', path: '/downloads' },
  { name: 'downloads-seeding', path: '/downloads?tab=seeding' },
  { name: 'downloads-wanted', path: '/downloads?tab=wanted' },
  { name: 'downloads-recent', path: '/downloads?tab=recent' },
  { name: 'downloads-import', path: '/downloads', then: click('Import…') },
  { name: 'stats', path: '/stats?days=7' },
  { name: 'stats-users', path: '/stats?tab=users' },
  { name: 'stats-media', path: '/stats?tab=media' },
  { name: 'stats-history', path: '/stats?tab=history' },
  { name: 'requests', path: '/requests' },
  { name: 'settings-services', path: '/settings?step=services' },
  { name: 'settings-nas', path: '/settings?step=nas' },
  { name: 'settings-vpn', path: '/settings?step=vpn' },
  { name: 'settings-indexers', path: '/settings?step=indexers' },
  { name: 'settings-plex', path: '/settings?step=plex' },
  { name: 'settings-domain', path: '/settings?step=domain' },
  { name: 'storage', path: '/storage' },
  { name: 'backups', path: '/backups' },
  { name: 'stack', path: '/stack?cat=download' },
  { name: 'stack-review', path: '/stack', then: click(/Review/) },
  { name: 'account', path: '/account' },
  { name: 'palette', path: '/', then: click('Search') },
  { name: 'sign-in', path: '/', auth: misc.signedOut },
  { name: 'first-run', path: '/', auth: misc.firstRun },
]

/** Runs in the page: what doesn't fit a phone vw pixels wide. (A phone
 *  zooms out to fit a page that's too wide, so innerWidth can't tell.) */
function inspect(vw: number) {
  const visible = (el: Element) => {
    const r = el.getBoundingClientRect()
    const s = getComputedStyle(el)
    return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none'
  }
  // Inside something that scrolls sideways on purpose, like a wide table.
  const scrolls = (el: Element) => {
    for (let p = el.parentElement; p; p = p.parentElement) {
      const o = getComputedStyle(p).overflowX
      if ((o === 'auto' || o === 'scroll' || o === 'hidden' || o === 'clip') && p.scrollWidth > p.clientWidth - 1) return true
    }
    return false
  }
  const label = (el: Element) => {
    const text = (el.getAttribute('aria-label') ?? el.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 40)
    return `${el.tagName.toLowerCase()}${el.className ? '.' + String(el.className).split(' ')[0] : ''} "${text}"`
  }
  const all = [...document.querySelectorAll('body *')].filter(visible)
  const wide = all
    .filter((el) => el.getBoundingClientRect().right > vw + 1 && !scrolls(el))
    .filter((el) => !el.parentElement || el.parentElement.getBoundingClientRect().right <= vw + 1)
    .map(label)
  const targets = all
    .filter((el) => el.matches('button, a[href], [role="tab"], select, input:not([type="hidden"]), summary'))
    // A link in a sentence, and a field inside its label, are exempt.
    .filter((el) => !(el.matches('a') && el.closest('p, li, dd, span') && !el.matches('[class]')))
    .filter((el) => !(el.matches('input') && el.closest('label')))
    .filter((el) => {
      const r = el.getBoundingClientRect()
      return r.height < 40 || r.width < 40
    })
    .map((el) => {
      const r = el.getBoundingClientRect()
      return `${label(el)} ${Math.round(r.width)}×${Math.round(r.height)}`
    })
  return { overflow: document.documentElement.scrollWidth - vw, wide, targets }
}

/** Runs in the page: content the fixed bottom bar hides at the end of the page. */
function covered() {
  window.scrollTo(0, document.documentElement.scrollHeight)
  const bar = [...document.querySelectorAll('nav, div')].find((el) => {
    const s = getComputedStyle(el)
    return s.position === 'fixed' && el.getBoundingClientRect().bottom >= window.innerHeight - 1 && el.clientHeight < 120
  })
  const main = document.querySelector('main')
  if (!bar || !main) return 0
  const last = [...main.querySelectorAll('*')].reduce((b, el) => Math.max(b, el.getBoundingClientRect().bottom), 0)
  return Math.max(0, Math.round(last - bar.getBoundingClientRect().top))
}

const dir = process.argv[2] ?? join(tmpdir(), 'dockarr-audit')
await mkdir(dir, { recursive: true })
const browser = await launch()
try {
  for (const view of [phone, smallPhone]) {
    for (const v of visits) {
      const page = await open(browser, { ...view, auth: v.auth }, v.path)
      if (v.then) {
        await v.then(page)
        await page.waitForTimeout(400)
      }
      const r = await page.evaluate(inspect, view.width)
      const hidden = v.then ? 0 : await page.evaluate(covered)
      await page.screenshot({ path: join(dir, `${view.width}-${v.name}.png`), fullPage: !v.then })
      await page.context().close()
      const issues = [
        r.overflow > 0 && `scrolls sideways by ${r.overflow}px`,
        r.wide.length > 0 && `wider than the screen: ${r.wide.join('; ')}`,
        hidden > 0 && `bottom bar covers ${hidden}px`,
        r.targets.length > 0 && `small targets (${r.targets.length}): ${r.targets.join('; ')}`,
      ].filter(Boolean)
      console.log(`${view.width} ${v.name}: ${issues.length ? issues.join('\n    ') : 'ok'}`)
    }
  }
} finally {
  await browser.close()
  reportMissing()
}
console.log(`Captures in ${dir}`)
