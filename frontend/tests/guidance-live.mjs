// Exercise the real Wails bridge. Every location must refer to the imported model.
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
const page = await browser.newPage({ viewport: { width: 1150, height: 760 }, colorScheme: 'light' })
page.setDefaultTimeout(12000)
const panel = page.locator('#repair-guidance')
const detail = page.locator('#guidance-detail')
async function refuse() {
  await page.click('#repair')
  await panel.waitFor()
  assert.equal(await page.evaluate(() => document.activeElement.id), 'repair')
  assert.ok(
    await page.locator('#name').evaluate((el) => el.getBoundingClientRect().top >= 0),
    'header visible'
  )
  assert.equal(await page.locator('#save').count(), 0)
}
async function focus(button = '#focus-guidance') {
  await page.focus(button)
  await page.keyboard.press('Enter')
  await detail.getByText(/Selected/).waitFor()
  assert.equal(await page.getAttribute('#xray', 'aria-pressed'), 'true')
}
async function painted(red, green, blue) {
  await page.waitForFunction(
    ([r, g, b]) => {
      const view = document.querySelector('#view')
      const rgba = view.getContext('2d').getImageData(0, 0, view.width, view.height).data
      for (let i = 0; i < rgba.length; i += 4)
        if (rgba[i] === r && rgba[i + 1] === g && rgba[i + 2] === b) return true
      return false
    },
    [red, green, blue]
  )
}

try {
  await page.goto('http://127.0.0.1:34119/')
  await page.locator('#empty').waitFor()
  const solid = tetra(0)
  const flat = [
    [0, 0, 0],
    [1, 0, 0],
    [2, 0, 0],
  ]
  const triangle = [
    [20, 3, 4],
    [21, 3, 4],
    [20, 4, 4],
  ]
  await dropMesh(page, 'opening.stl', [...solid, solid[0], flat, triangle, [...triangle].reverse()])
  assert.equal(await page.getAttribute('#issue-multi', 'aria-pressed'), 'true')
  await refuse()
  assert.equal(await page.getAttribute('#issue-multi', 'aria-pressed'), 'true')
  assert.equal(await page.innerText('#scale'), '100%')
  assert.match(await detail.innerText(), /record 6/)
  assert.match(await detail.innerText(), /X 20\s+Y 3\s+Z 4/)
  assert.match(await detail.innerText(), /X 21\s+Y 3\s+Z 4/)
  await focus()
  assert.notEqual(await page.innerText('#scale'), '100%')
  await painted(255, 179, 40)
  await page.keyboard.press('Shift+Tab')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'dismiss-guidance')
  await page.keyboard.press('Space')
  assert.equal(await page.evaluate(() => document.activeElement.id), 'repair')
  assert.equal(await page.getAttribute('#issue-multi', 'aria-pressed'), 'true')
  assert.equal(await panel.count(), 0)

  // Remove the top of one tooth. A refusal should leave the opening in context.
  const gear = ring(0, 13, 16)
  gear.splice(2, 2)
  await dropMesh(page, 'gear.stl', gear)
  await refuse()
  assert.equal(await page.innerText('#scale'), '100%')
  await page.screenshot({ path: output + '/guidance.png' })

  const [a, b, c, d] = [
    [1 + 1e-10, 0, 0],
    [2, 0, 0],
    [2, 1, 0],
    [2, 0, 1],
  ]
  await dropMesh(page, 'precision.stl', [
    ...solid.map((f) => f.map((p) => p.map((v) => v / 4))),
    [a, c, b],
    [a, b, d],
    [c, a, d],
    [b, c, d],
  ])
  await page.selectOption('select', 'binary')
  await refuse()
  assert.match(await detail.innerText(), /X 1\s+Y 0/)
  await focus('#guidance-next')
  assert.match(await detail.innerText(), /X 1\.0000000001\s+Y 0/)
  await painted(255, 179, 40)
  await focus('#guidance-next')
  assert.match(await detail.innerText(), /Location 1 of 2/)
  await page.selectOption('select', '')
  await page.click('#repair')
  await page.waitForSelector('#save')
  assert.equal(await panel.count(), 0)
  await page.click('#cancel')

  const u = [0, 0, 0],
    v = [16, 0, 0]
  const fan = [1, -1].flatMap((y) => {
    const p = [0, y, 1],
      q = [0, y, -1]
    return [
      [u, p, v],
      [u, v, q],
      [q, u, p],
      [v, p, q],
    ]
  })
  const e = [4, 1.5e-6, -1e-6],
    f = [12, 1.5e-6, -1e-6],
    g = [8, 1.5e-6, 1e-6],
    h = [8, 1.6e-6, 0]
  await dropMesh(page, 'split.stl', [...fan, [e, g, f], [e, f, h], [g, e, h], [f, g, h]])
  await page.setViewportSize({ width: 840, height: 560 })
  await page.click('#theme')
  await refuse()
  await focus()
  const records = new Map()
  for (let i = 0; i < 3; i++) {
    const text = await detail.innerText()
    const record = Number(text.match(/record (\d+)/)[1])
    records.set(record, text)
    if (record === 8) await painted(255, 179, 40)
    else await painted(66, 217, 255)
    await focus('#guidance-next')
  }
  assert.match(records.get(0), /Approximate source region/)
  assert.match(records.get(1), /Approximate source region/)
  assert.match(records.get(8), /Source face/)
  assert.ok(await page.locator('#pane').evaluate((p) => p.scrollWidth <= p.clientWidth))
  await page.screenshot({ path: output + '/guidance-region.png' })
  await page
    .locator('#surface')
    .evaluate((canvas) => canvas.getContext('webgl2').getExtension('WEBGL_lose_context').loseContext())
  await page.locator('#fallback').waitFor()
  await focus('#guidance-prev')
  await painted(255, 179, 40)
  await focus('#guidance-next')
  await painted(66, 217, 255)
  await dropMesh(page, 'flat.stl', [flat])
  assert.equal(await panel.count(), 0)
  await refuse()
  assert.match(await panel.innerText(), /positive-area/i)
  assert.equal(await page.locator('#focus-guidance').count(), 0)
  assert.equal(await page.locator('.render-error').count(), 0)
  console.log(
    'Live refusal guidance passed for openings, precision, contact ancestry, text-only refusal and retry'
  )
} catch (error) {
  console.error((await page.innerText('body')).slice(0, 1400))
  await page.screenshot({ path: output + '/guidance-failure.png' })
  throw error
} finally {
  await browser.close()
}
