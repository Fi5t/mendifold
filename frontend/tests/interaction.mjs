// Run against the Wails dev bridge, alongside live.mjs.
import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
const browser = await chromium.launch({
  channel: 'chrome',
  headless: true,
  args: ['--enable-unsafe-swiftshader'],
})
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.addInitScript(() => {
    window.calls = { draw: 0, clear: 0, upload: 0 }
    const count = (type, method, field) => {
      const f = type.prototype[method]
      type.prototype[method] = function (...args) {
        window.calls[field]++
        return f.apply(this, args)
      }
    }
    count(CanvasRenderingContext2D, 'putImageData', 'draw')
    count(CanvasRenderingContext2D, 'clearRect', 'clear')
    count(WebGL2RenderingContext, 'drawArrays', 'draw')
    count(WebGL2RenderingContext, 'bufferData', 'upload')
  })
  const settle = async () => {
    await page.waitForTimeout(280)
    return page.evaluate(() => ({ ...window.calls }))
  }
  await page.goto('http://127.0.0.1:34119/')
  await page.click('#empty #demo')
  const view = page.locator('#view')
  await view.waitFor()
  const initial = await settle()
  assert.ok(initial.draw)
  assert.equal(initial.upload, 1, 'upload geometry once')
  await view.click({ position: { x: 50, y: 180 }, delay: 100 })
  assert.deepEqual(await settle(), initial, 'stationary click must not repaint')
  const bounds = await view.boundingBox()
  await page.mouse.move(bounds.x + 55, bounds.y + 180)
  await page.mouse.down()
  await page.mouse.move(bounds.x + 57, bounds.y + 181)
  await page.mouse.up()
  assert.deepEqual(await settle(), initial, 'pointer jitter must not repaint')
  await page.click('#overlay')
  const hidden = await settle()
  assert.equal(hidden.draw, initial.draw, 'overlay must not repaint surface')
  await page.click('#overlay')
  await view.evaluate((c) => {
    for (let i = 0; i < 10; i++)
      c.dispatchEvent(new WheelEvent('wheel', { clientX: 300, clientY: 300, deltaY: -5, cancelable: true }))
  })
  const zoomed = await settle()
  assert.equal(await page.locator('#scale').innerText(), '116%')
  assert.equal(zoomed.upload, initial.upload)
  assert.ok(zoomed.draw - hidden.draw <= 2, 'multiple wheel events must share a single frame')
  await page.mouse.move(bounds.x + 65, bounds.y + 170)
  await page.mouse.down()
  await page.mouse.move(bounds.x + 125, bounds.y + 205)
  await page.mouse.up()
  const moved = await settle()
  assert.ok(moved.draw > zoomed.draw)
  assert.equal(moved.upload, initial.upload)
  await page.click('#fit')
  await page.getByText('Inspect individual edges').click()
  await page.getByRole('button', { name: 'Next edge' }).click()
  await settle()
  const surface = page.locator('#surface')
  assert.ok(await surface.isVisible(), 'keep the 0.006944 mm sample edge accelerated')
  assert.equal((await settle()).upload, initial.upload)
  await view.evaluate((c) => {
    const b = c.getBoundingClientRect()
    for (let i = 0; i < 20; i++)
      c.dispatchEvent(
        new WheelEvent('wheel', { deltaY: -120, clientX: b.x + b.width / 2, clientY: b.y + b.height / 2 })
      )
  })
  await settle()
  assert.equal(await page.locator('#scale').innerText(), '100,000,000%')
  assert.ok(await page.locator('#fallback').isVisible(), 'extreme zoom must use double precision')
  await page.click('#fit')
  await surface.waitFor()
  await surface.evaluate((c) => {
    const lose = c.getContext('webgl2').getExtension('WEBGL_lose_context')
    window.restore = () => lose.restoreContext()
    lose.loseContext()
  })
  const fallback = page.locator('#fallback')
  await fallback.waitFor()
  assert.ok(
    await fallback.evaluate((c) =>
      c
        .getContext('2d')
        .getImageData(0, 0, c.width, c.height)
        .data.some((x) => x !== 0)
    )
  )
  await page.evaluate(() => window.restore())
  await surface.waitFor()
  await fallback.waitFor({ state: 'hidden' })
  assert.equal((await settle()).upload, initial.upload + 1, 'restore invalidated GPU resources')
  assert.equal(await page.locator('.render-error').count(), 0)
  console.log({ initial, hidden, zoomed, moved })
} finally {
  await browser.close()
}
