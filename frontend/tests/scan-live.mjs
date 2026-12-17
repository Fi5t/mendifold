// Run against the local Wails dev bridge, like live.mjs.
import { dropMesh, tetra } from './mesh-fixtures.mjs'
import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'

const output = 'build/bin/validation'
await mkdir(output, { recursive: true })
const browser = await chromium.launch({ channel: 'chrome', headless: true })
const page = await browser.newPage({ viewport: { width: 1080, height: 720 }, colorScheme: 'light' })
page.setDefaultTimeout(12000)
const checks = page.locator('.intersections')
const button = (name) => page.getByRole('button', { name, exact: true })
const drop = (name, triangles) => dropMesh(page, name, triangles)

async function scan(expected) {
  await page.click('#scan')
  await checks.getByText(expected).waitFor()
}

try {
  await page.goto('http://127.0.0.1:34119/')
  await page.locator('#empty').waitFor()
  const base = [
    [0, 0, 0],
    [4, 0, 0],
    [0, 4, 0],
  ]
  await drop('mapping.stl', [
    [
      [0, 0, 0],
      [1, 1, 0],
      [2, 2, 0],
    ],
    base,
    [...base].reverse(),
    [
      [1, 1, -1],
      [1, 1, 1],
      [1, 2, 1],
    ],
  ])
  await scan(/1 pair · 2 faces/)
  assert.match(await checks.innerText(), /STL records 1 and 3/)
  await page.focus('#focus-pair')
  await page.keyboard.press('Enter')
  await button('Back to checks').waitFor()
  assert.equal(await page.locator('#xray').getAttribute('aria-pressed'), 'true')
  await page.waitForFunction(() => {
    const c = document.querySelector('#view')
    const data = c.getContext('2d').getImageData(0, 0, c.width, c.height).data
    let first = 0,
      second = 0
    for (let i = 0; i < data.length; i += 4) {
      if (data[i] === 255 && data[i + 1] === 179 && data[i + 2] === 40) first++
      if (data[i] === 66 && data[i + 1] === 217 && data[i + 2] === 255) second++
    }
    return first > 10 && second > 10
  })
  await page.screenshot({ path: output + '/scan-mapping.png' })
  await button('Back to checks').click()
  assert.equal(await page.evaluate(() => document.activeElement.id), 'focus-pair')
  await drop('crossing.stl', [...tetra(0), ...tetra(1)])
  await scan(/3 pairs · 4 faces/)
  await button('Next pair').click()
  assert.match(await checks.innerText(), /Example 2 of 3/)
  await page.click('#repair')
  await page.waitForSelector('#save')
  assert.match(await checks.innerText(), /Not scanned/)
  await scan(/3 pairs · 4 faces/)
  await page.click('#before')
  assert.match(await checks.innerText(), /Example 2 of 3/)
  assert.ok(await page.locator('#save').isEnabled())
  await page.click('#cancel')
  await page.click('#theme')
  await page.setViewportSize({ width: 840, height: 560 })
  await button('Previous pair').click()
  assert.equal(await page.locator('#pane').evaluate((p) => p.scrollWidth <= p.clientWidth), true)
  await page.screenshot({ path: output + '/scan-small.png' })
  await drop('separate.stl', [...tetra(0), ...tetra(5)])
  await scan(/0 pairs · 0 faces/)
  assert.equal(await page.locator('#focus-pair').count(), 0)
  const layers = Array.from({ length: 101 }, (_, i) => [
    [-4, -4, i + 1],
    [4, -4, i + 1],
    [0, 4, i + 1],
  ])
  await drop('layers.stl', [
    [
      [0, -2, 0],
      [0, 2, 0],
      [0, 0, 102],
    ],
    ...layers,
  ])
  // Queue cancellation before the native result can return, even on fast hardware.
  await page.evaluate(() => {
    document.querySelector('#scan').click()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  })
  await checks.getByText(/Scan canceled/).waitFor()
  await scan(/101 pairs · 102 faces/)
  assert.match(await checks.innerText(), /First 100 of 101 pairs/)
  await button('Previous pair').focus()
  await page.keyboard.press('Enter')
  assert.match(await checks.innerText(), /Example 100 of 100/)
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('aria-label')), 'Previous pair')
  const option = page.locator('#independent-solids')
  const detail = page.locator('#shell-detail')
  const reversed = (faces) => faces.map((face) => [...face].reverse())
  await drop('orientation.stl', [...tetra(0), ...reversed(tetra(5))])
  assert.equal(await option.isChecked(), false)
  await option.focus()
  await page.keyboard.press('Space')
  await scan(/0 pairs · 0 faces/)
  await detail.getByText('Likely inverted').waitFor()
  assert.match(await detail.innerText(), /Shell 2 of 2/)
  await page.focus('#focus-shell')
  await page.keyboard.press('Enter')
  await button('Back to checks').waitFor()
  assert.equal(await page.locator('#xray').getAttribute('aria-pressed'), 'true')
  await button('Previous shell').click()
  assert.match(await detail.innerText(), /Shell 1 of 2.*Selected/s)
  assert.match(await detail.innerText(), /Outward/)
  await button('Focus likely inversion').click()
  assert.equal(await page.evaluate(() => document.activeElement.id), 'focus-shell')
  assert.equal(await page.locator('#pane').evaluate((p) => p.scrollWidth <= p.clientWidth), true)
  await page.screenshot({ path: output + '/orientation.png' })
  await button('Back to checks').click()
  assert.equal(await page.evaluate(() => document.activeElement.id), 'focus-shell')
  await page.click('#repair')
  await page.waitForSelector('#save')
  assert.equal(await option.isChecked(), false)
  assert.equal(await detail.count(), 0)
  await page.click('#before')
  assert.ok(await option.isChecked())
  assert.match(await detail.innerText(), /Likely inverted/)
  await page.click('#cancel')

  const inner = tetra(1).map((face) => face.map((p) => p.map((x) => x / 4)))
  await drop('nested.stl', [...tetra(0), ...reversed(inner)])
  assert.equal(await option.isChecked(), false)
  await option.check()
  await scan(/0 pairs · 0 faces/)
  assert.match(await detail.innerText(), /Indeterminate/)
  await button('Next shell').click()
  assert.match(await detail.innerText(), /Indeterminate/)
  assert.match(await detail.innerText(), /nested/i)
  const canvas = page.locator('#surface:visible, #fallback:visible')
  async function amberPixels() {
    const image = await canvas.screenshot()
    return page.evaluate(async (data) => {
      const bitmap = await createImageBitmap(new Blob([data], { type: 'image/png' }))
      const c = document.createElement('canvas')
      c.width = bitmap.width
      c.height = bitmap.height
      const ctx = c.getContext('2d')
      ctx.drawImage(bitmap, 0, 0)
      // Only the centre can contain this tetrahedron. Exclude the coloured axis gizmo.
      const pixels = ctx.getImageData(c.width / 4, c.height / 4, c.width / 2, c.height / 2).data
      let count = 0
      for (let i = 0; i < pixels.length; i += 4)
        if (pixels[i] - pixels[i + 2] > 60 && pixels[i] - pixels[i + 1] > 20) count++
      return count
    }, new Uint8Array(image))
  }
  assert.ok((await amberPixels()) > 100, 'X-ray shows the enclosed shell')
  await page.click('#xray')
  assert.equal(await amberPixels(), 0, 'outer surface occludes the inner shell')
  await option.uncheck()
  await page.click('#scan')
  await detail.waitFor({ state: 'detached' })
  await checks.getByText(/0 pairs · 0 faces/).waitFor()
  console.log('Live intersection and orientation scans passed')
} catch (error) {
  console.error((await page.locator('body').innerText()).slice(0, 1400))
  await page.screenshot({ path: output + '/scan-failure.png' })
  throw error
} finally {
  await browser.close()
}
