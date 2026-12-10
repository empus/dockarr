import { chromium, type Browser, type Page } from 'playwright'
import { misc } from './fixtures/index.ts'
import { now, type Schemas } from './fixtures/types.ts'
import { missing, mock, origin } from './mock.ts'

export type View = {
  width: number
  height: number
  /** Pixel ratio; 1 unless set. */
  scale?: number
  mode?: 'dark' | 'light'
  /** Who is signed in; alex by default. */
  auth?: Schemas['StatusOutputBody']
}

export const desktop: View = { width: 1440, height: 900 }
export const phone: View = { width: 390, height: 844, scale: 2 }
export const smallPhone: View = { width: 360, height: 740, scale: 2 }

export const launch = () => chromium.launch()

/** A page on the demo: the built UI with fixture data, the clock stopped at
 *  fixtures' now, and the theme set through dockarr's own preferences. */
export async function open(browser: Browser, view: View, path: string): Promise<Page> {
  const touch = view.width < 600
  const context = await browser.newContext({
    viewport: { width: view.width, height: view.height },
    deviceScaleFactor: view.scale ?? 1,
    isMobile: touch,
    hasTouch: touch,
    locale: 'en-US',
    timezoneId: 'America/New_York',
    colorScheme: view.mode ?? 'dark',
    serviceWorkers: 'block',
  })
  await mock(context, view.auth ?? misc.signedIn)
  await context.addInitScript((mode) => {
    localStorage.setItem('dockarr.theme', 'dockarr')
    localStorage.setItem('dockarr.mode', mode)
  }, view.mode ?? 'dark')
  const page = await context.newPage()
  await page.clock.setFixedTime(now)
  page.on('pageerror', (e) => console.error(`  page error on ${path}: ${e.message}`))
  await page.goto(origin + path)
  await settle(page)
  return page
}

/** Waits until the data has loaded, the fonts are in and nothing moves. */
export async function settle(page: Page) {
  await page.waitForLoadState('networkidle')
  await page.evaluate(() => document.fonts.ready)
  await page.waitForTimeout(600)
}

/** Fails loudly when a page asked for something the fixtures don't have. */
export function reportMissing() {
  if (missing.size) console.warn(`No fixture for: ${[...missing].sort().join(', ')}`)
}
