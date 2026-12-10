// Captures dockarr's pages with the demo fixtures into docs/images.
// Run `make screenshots` (it builds the UI first). See docs/development.md.
import { mkdir } from 'node:fs/promises'
import type { Page } from 'playwright'
import { desktop, launch, open, phone, reportMissing, type View } from './harness.ts'

type Shot = { name: string; path: string; view: View; then?: (page: Page) => Promise<void> }

const out = new URL('../../docs/images/', import.meta.url)

/** Scrolls a step's checks (its Run checks button) to the top of the window. */
async function showChecks(page: Page) {
  await page
    .getByRole('button', { name: /Run checks/ })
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
  { name: 'settings', path: '/settings?step=nas', view: desktop, then: showChecks },
  { name: 'downloads', path: '/downloads', view: desktop },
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
  { name: 'overview-phone', path: '/', view: phone },
  { name: 'downloads-phone', path: '/downloads', view: phone },
  { name: 'settings-phone', path: '/settings?step=vpn', view: phone, then: showChecks },
]

const only = process.argv.slice(2)
await mkdir(out, { recursive: true })
const browser = await launch()
try {
  for (const s of shots.filter((s) => !only.length || only.includes(s.name))) {
    const page = await open(browser, s.view, s.path)
    await s.then?.(page)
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
