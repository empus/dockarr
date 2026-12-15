// Captures dockarr's pages with the demo fixtures into docs/images.
// Run `make screenshots` (it builds the UI first). See docs/development.md.
import { mkdir } from 'node:fs/promises'
import type { Page } from 'playwright'
import { desktop, launch, open, phone, reportMissing, type View } from './harness.ts'

type Shot = {
  name: string
  path: string
  view: View
  /** The whole page, not just the window. */
  full?: boolean
  then?: (page: Page) => Promise<void>
}

const out = new URL('../../docs/images/', import.meta.url)

/** Scrolls a step's stage (by its heading) to the top of the window. */
const showStage = (heading: string) => async (page: Page) => {
  await page
    .getByRole('heading', { name: new RegExp(`^${heading}`) })
    .evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 24))
  await page.waitForTimeout(400)
}

const shots: Shot[] = [
  { name: 'overview', path: '/', view: desktop },
  { name: 'overview-light', path: '/', view: { ...desktop, mode: 'light' } },
  {
    name: 'palette',
    path: '/',
    view: desktop,
    then: async (page) => {
      await page.getByRole('button', { name: 'Search or run a command' }).click()
      await page.keyboard.type('st')
      await page.waitForTimeout(300)
    },
  },
  { name: 'settings', path: '/settings?step=vpn', view: desktop, full: true },
  { name: 'downloads', path: '/downloads', view: desktop },
  { name: 'calendar', path: '/calendar', view: desktop },
  {
    name: 'add',
    path: '/add',
    view: desktop,
    then: async (page) => {
      await page.getByRole('searchbox', { name: /^Find a show/ }).fill('harbour')
      await page.keyboard.press('Enter')
      await page.waitForTimeout(600)
    },
  },
  { name: 'statistics', path: '/stats?days=7', view: desktop },
  { name: 'requests', path: '/requests', view: desktop },
  {
    name: 'stack',
    path: '/stack?cat=subtitles',
    view: desktop,
    then: (page) => page.getByRole('button', { name: /Review/ }).click(),
  },
  { name: 'backups', path: '/backups', view: desktop },
  { name: 'apps', path: '/apps', view: desktop },
  { name: 'app', path: '/apps/sonarr', view: desktop },
  { name: 'logs', path: '/logs', view: desktop },
  {
    name: 'events',
    path: '/events',
    view: desktop,
    then: async (page) => {
      await page.getByRole('radio', { name: 'All' }).click()
      await page.waitForTimeout(400)
    },
  },
  { name: 'account', path: '/account?section=appearance', view: desktop, full: true },
  { name: 'users', path: '/users', view: desktop },
  { name: 'overview-phone', path: '/', view: phone },
  { name: 'downloads-phone', path: '/downloads', view: phone },
  { name: 'settings-phone', path: '/settings?step=vpn', view: phone, then: showStage('Which apps use it') },
]

const only = process.argv.slice(2)
await mkdir(out, { recursive: true })
const browser = await launch()
try {
  for (const s of shots.filter((s) => !only.length || only.includes(s.name))) {
    const page = await open(browser, s.view, s.path)
    await s.then?.(page)
    if (s.full) {
      // A window as tall as the page, so fixed parts like the sidebar reach the bottom.
      const height = await page.evaluate(() => document.documentElement.scrollHeight)
      await page.setViewportSize({ width: s.view.width, height })
    }
    await page.waitForTimeout(300)
    const file = new URL(`${s.name}.png`, out)
    await page.screenshot({ path: file.pathname, animations: 'disabled', caret: 'hide' })
    await page.context().close()
    console.log(`docs/images/${s.name}.png`)
  }
} finally {
  await browser.close()
  reportMissing()
}
