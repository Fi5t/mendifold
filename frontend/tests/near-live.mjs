// Exercise the real CLI-compatible scan through Wails, including subpixel pairs.
import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'
import { chromium } from 'playwright-core'
import { dropMesh, tetra } from './mesh-fixtures.mjs'

const output = 'build/bin/validation'
await mkdir(output, { recursive: true })
const browser = await chromium.launch({
  channel: 'chrome',
  headless: true,
  args: ['--enable-unsafe-swiftshader'],
})
const page = await browser.newPage({ viewport: { width: 1160, height: 820 }, colorScheme: 'light' })
page.setDefaultTimeout(12000)
const near = page.locator('.nearby')
const detail = page.locator('#near-detail')
const scan = async (expected) => {
  await page.click('#scan-near')
  await near.getByText(expected).first().waitFor()
}
const seam = (gap) => [
  [
    [0, 0, 0],
    [0, 1, 0],
    [-1, 0, 0],
  ],
  [
    [gap, 0, 0],
    [1 + gap, 0, 0],
    [gap, 1, 0],
  ],
]
const markers = async (visible = true) => {
  await page.waitForFunction((visible) => {
    const c = document.querySelector('#view')
    const a = c.getContext('2d').getImageData(0, 0, c.width, c.height).data
    let amber = 0,
      cyan = 0
    for (let i = 0; i < a.length; i += 4) {
      if (a[i] === 255 && a[i + 1] === 179 && a[i + 2] === 40) amber++
      if (a[i] === 66 && a[i + 1] === 217 && a[i + 2] === 255) cyan++
    }
    return visible ? amber > 10 && cyan > 10 : amber === 0 && cyan === 0
  }, visible)
}
try {
  await page.goto('http://127.0.0.1:34119/')
  await page.locator('#empty').waitFor()
  await dropMesh(page, 'seam.stl', seam(2 ** -21))
  assert.match(await near.innerText(), /Not scanned/)
  await page.click('#scan')
  await page
    .locator('.intersections')
    .getByText(/0 pairs/)
    .first()
    .waitFor()
  await scan(/2 pairs.*6 boundary vertices/)
  assert.match(await page.locator('.intersections').innerText(), /0 pairs/)
  assert.equal(await page.innerText('#scale'), '100%')
  assert.match(await detail.innerText(), /Vertex ID 0[\s\S]*Vertex ID 3/)
  await page.locator('#focus-near').press('Enter')
  await markers()
  assert.equal(await page.getAttribute('#xray', 'aria-pressed'), 'true')
  await page.locator('#overlay').click()
  await markers(false)
  await page.locator('#overlay').click()
  await markers()
  await page.locator('#near-next').press('Space')
  assert.match(await detail.innerText(), /Vertex ID 1[\s\S]*Vertex ID 5/)
  await page.locator('#near-next').press('Enter')
  assert.match(await detail.innerText(), /Example 1 of 2/)
  assert.equal(await page.evaluate(() => document.activeElement.id), 'near-next')
  await near.evaluate((el) => {
    const p = document.querySelector('#pane')
    p.scrollTop += el.getBoundingClientRect().top - p.getBoundingClientRect().top - 6
  })
  await page.screenshot({ path: output + '/near-vertices.png' })
  await page.click('#clear-near')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'focus-near')
  assert.equal(await page.getAttribute('#issue-open', 'aria-pressed'), 'true')
  await page.click('#repair')
  await page.waitForSelector('#repair-guidance')
  assert.equal(await page.locator('#save').count(), 0)
  await dropMesh(page, 'outside.stl', seam(2 ** -19))
  await scan(/0 pairs/)
  assert.equal(await detail.count(), 0)
  await page.click('#theme')
  await page.setViewportSize({ width: 840, height: 560 })
  const layers = (length) =>
    Array.from({ length }, (_, i) => [
      [0, 0, i * 2 ** -32],
      [1, 0, i * 2 ** -32],
      [0, 1, i * 2 ** -32],
    ])
  await dropMesh(page, 'layers.stl', layers(17))
  await page.evaluate(() => {
    document.querySelector('#scan-near').click()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  })
  await near.getByText(/canceled/i).waitFor()
  assert.equal(await detail.count(), 0)
  await scan(/408 pairs/)
  assert.match(await near.innerText(), /First 100 of 408/)
  await page.locator('#near-prev').press('Enter')
  assert.match(await detail.innerText(), /Example 100 of 100/)
  await markers()
  assert.ok(await page.locator('#pane').evaluate((p) => p.scrollWidth <= p.clientWidth))
  await page.screenshot({ path: output + '/near-small.png' })
  await dropMesh(page, 'crowded.stl', layers(1200))
  await scan(/work limit exceeded/i)
  assert.equal(await detail.count(), 0)
  assert.doesNotMatch(await near.innerText(), /0 pairs/)
  assert.equal(await page.locator('#focus-near').count(), 0)
  await dropMesh(page, 'opening.stl', tetra(0).slice(1))
  await scan(/0 pairs/)
  await page.click('#preview-hole')
  await page.waitForSelector('#save')
  assert.equal(await near.count(), 0)
  await page.click('#before')
  assert.match(await near.innerText(), /0 pairs/)
  await page.click('#cancel')
  await dropMesh(page, 'closed.stl', tetra(0))
  assert.equal(await near.count(), 0)
  assert.equal(await page.locator('.render-error').count(), 0)
  console.log(
    'Live nearby vertices passed for two endpoints, comparison, overlays, cancellation, ordering and reset'
  )
} catch (error) {
  console.error((await page.innerText('body')).slice(0, 1300))
  await page.screenshot({ path: output + '/near-failure.png' })
  throw error
} finally {
  await browser.close()
}
