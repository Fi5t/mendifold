// Exercise the real import and preview bridge with both surface renderers.
import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import { mkdir } from 'node:fs/promises'
import { dropMesh, ring, tetra } from './mesh-fixtures.mjs'

const output = 'build/bin/validation'
await mkdir(output, { recursive: true })
const browser = await chromium.launch({
  channel: 'chrome',
  headless: true,
  args: ['--enable-unsafe-swiftshader'],
})
const page = await browser.newPage({ viewport: { width: 1180, height: 740 }, colorScheme: 'light' })
page.setDefaultTimeout(12000)
const view = page.locator('#view')
const detail = page.locator('#component-detail')
const read = () => detail.innerText()
const drop = (name, triangles) => dropMesh(page, name, triangles)

async function checkRim(id) {
  const image = await page.locator(id).screenshot()
  const pixels = await page.evaluate(async (bytes) => {
    const bitmap = await createImageBitmap(new Blob([bytes], { type: 'image/png' }))
    const c = document.createElement('canvas')
    c.width = bitmap.width
    c.height = bitmap.height
    const ctx = c.getContext('2d')
    ctx.drawImage(bitmap, 0, 0)
    const rgba = ctx.getImageData(0, 0, c.width, c.height).data
    let rim = 0,
      edge = 0,
      fill = 0
    for (let k = 0; k < rgba.length; k += 4) {
      const r = rgba[k],
        g = rgba[k + 1],
        b = rgba[k + 2]
      if (r === 120 && g === 60 && b === 12) edge++
      if (r === 255 && g === 214 && b === 87) rim++
      if (r - b > 100 && g - b > 40) fill++
    }
    return { edge, rim, fill }
  }, new Uint8Array(image))
  assert.ok(
    pixels.edge > 100 && pixels.rim > 100 && pixels.fill > pixels.rim * 2,
    id + JSON.stringify(pixels)
  )
}

try {
  await page.goto('http://127.0.0.1:34119/')
  await page.locator('#empty').waitFor()
  await drop('rings.stl', [...ring(-11, 10, 20), ...ring(11, 8, 16)])
  assert.equal(await read(), 'All 2 shells')
  await view.focus()
  await page.keyboard.press('[')
  assert.match(await read(), /Shell 2 of 2 · 512 faces/)
  await page.keyboard.press(']')
  assert.match(await read(), /Shell 1 of 2 · 640 faces/)
  assert.equal(await page.innerText('#scale'), '100%')
  await checkRim('#surface')
  await page.focus('#component-next')
  await page.screenshot({ path: output + '/shells.png' })
  const box = await view.boundingBox()
  // Click the top of the other ring. The default view looks towards -X on screen.
  await view.click({
    position: {
      x: Math.round(box.width / 2 - box.height * 0.12),
      y: Math.round(box.height / 2 - box.height * 0.06),
    },
  })
  assert.match(await read(), /Shell 2 of 2/)
  await page.click('#theme')
  await page.click('#xray')
  assert.match(await read(), /Shell 2 of 2/)
  await page.click('#xray')
  await page.locator('#surface').evaluate((c) => {
    const ext = c.getContext('webgl2').getExtension('WEBGL_lose_context')
    window.restore = () => ext.restoreContext()
    ext.loseContext()
  })
  await page.locator('#fallback').waitFor()
  await checkRim('#fallback')
  await page.evaluate(() => window.restore())
  await page.locator('#surface').waitFor()
  await checkRim('#surface')
  assert.match(await read(), /Shell 2 of 2/)
  await page.click('#show-all')
  assert.equal(await read(), 'All 2 shells')
  const tiny = tetra(0).map((face) => face.map((p) => p.map((v) => 10 + v / 100)))
  await drop('small.stl', [...tetra(0), ...tiny])
  await page.focus('#component-prev')
  await page.keyboard.press('Enter')
  assert.match(await read(), /Shell 2 of 2 · 4 faces/)
  await page.click('#component-focus')
  assert.ok(parseInt((await page.innerText('#scale')).replaceAll(',', '')) > 1000)
  await page.click('#show-all')
  assert.equal(await page.innerText('#scale'), '100%')
  await page.click('#component-next')
  await page.click('#repair')
  await page.waitForSelector('#save')
  assert.equal(await read(), 'All 2 shells')
  await page.click('#component-prev')
  await page.click('#before')
  assert.match(await read(), /Shell 1 of 2/)
  await page.click('#after')
  assert.match(await read(), /Shell 2 of 2/)
  await page.click('#cancel')
  assert.match(await read(), /Shell 1 of 2/)
  await page.setViewportSize({ width: 840, height: 560 })
  await drop('touch.stl', [...tetra(0), ...tetra(0).map((face) => face.map((p) => p.map((v) => -v)))])
  assert.equal(await read(), 'All 2 shells')
  await page.click('#component-next')
  assert.equal(await page.getAttribute('#issue-contact', 'aria-pressed'), 'true')
  assert.ok(await page.locator('#pane').evaluate((p) => p.scrollWidth <= p.clientWidth))
  await drop('flat.stl', [
    [
      [0, 0, 0],
      [1, 1, 1],
      [2, 2, 2],
    ],
  ])
  assert.match(await read(), /0 shells/)
  assert.ok(await page.isDisabled('#component-next'))
  assert.equal(await page.locator('.render-error').count(), 0)
  console.log('Live shell picking, keyboard, WebGL and software outlines, preview, contacts and reset passed')
} catch (error) {
  console.error((await page.locator('body').innerText()).slice(0, 1000))
  await page.screenshot({ path: output + '/shell-failure.png' })
  throw error
} finally {
  await browser.close()
}
