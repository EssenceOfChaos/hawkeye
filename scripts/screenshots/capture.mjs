// Captures the app's real screens for the landing page. Needs: the app running locally against a database seeded by seed.sql, with the dev server on :5199
// and the API on :8080 (worker OFF), and playwright-core with Google Chrome installed:  node scripts/screenshots/capture.mjs <output dir>
import { chromium } from 'playwright-core'
const out = process.argv[2]
const base = process.env.BASE ?? 'http://localhost:5199'
const password = process.env.PASSWORD ?? 'correct-horse-battery-sample'
// BROWSER: the path of another Chromium to use, such as Playwright's own headless one.
const browser = await chromium.launch(process.env.BROWSER ? { executablePath: process.env.BROWSER } : { channel: 'chrome' })
// The desktop pictures, then the same pages as a phone shows them (dashboard-phone.png and so on).
for (const [suffix, viewport] of [['', { width: 1280, height: 900 }], ['-phone', { width: 390, height: 844 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, colorScheme: 'dark' })
  const page = await ctx.newPage()
  await page.goto(`${base}/login`, { waitUntil: 'networkidle' })
  await page.getByLabel('Email').fill('owner@example.com')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.waitForURL('**/dashboard')
  await page.mouse.move(0, 0) // the pointer is where the button was, over the chart, which would show its tooltip
  await page.waitForSelector('text=Average response time', { timeout: 15000 })
  await page.waitForTimeout(1500)
  await page.screenshot({ path: `${out}/dashboard${suffix}.png`, fullPage: true })
  for (const name of ['incidents', 'monitors']) {
    await page.goto(`${base}/${name}`, { waitUntil: 'networkidle' })
    await page.waitForTimeout(1200)
    await page.screenshot({ path: `${out}/${name}${suffix}.png`, fullPage: true })
  }
  await ctx.close()
}
await browser.close()
console.log('captured')
