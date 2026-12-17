// Exercise the actual Go verifier. Native Save is covered in desktop_smoke.go.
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
const button = page.locator('#preview-hole')
const focus = page.locator('#focus-hole')
const save = page.locator('#save')
const refusal = page.locator('#repair-guidance')
const clickFill = async () => {
  await button.focus()
  await page.keyboard.press('Enter')
}
const checkAmberOutline = async () => {
  await page.waitForFunction(() => {
    const canvas = document.querySelector('#view')
    const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data
    let amber = 0
    for (let i = 0; i < pixels.length; i += 4)
      if (pixels[i] === 255 && pixels[i + 1] === 179 && pixels[i + 2] === 40) amber++
    return amber > 20
  })
}
try {
  await page.goto('http://127.0.0.1:34119/')
  await page.locator('#empty').waitFor()
  const gear = ring(0, 13, 16)
  gear.splice(10, 1)
  await dropMesh(page, 'gear.stl', gear)
  await button.waitFor()
  assert.equal(await save.count(), 0)
  await page.click('#repair')
  await refusal.waitFor()
  assert.match(await refusal.innerText(), /Preview fill/)
  assert.equal(await save.count(), 0)
  await page.click('#component-next')
  await page.click('[aria-label="Selected location"] summary')
  await page.getByRole('button', { name: 'Next edge', exact: true }).click()
  const edgeZoom = await page.innerText('#scale')
  await clickFill()
  await focus.waitFor()
  assert.match(await page.innerText('#stats'), /512 triangles/)
  assert.equal(await refusal.count(), 0)
  await checkAmberOutline()
  await page.screenshot({ path: output + '/hole.png' })
  await page.click('#before')
  assert.match(await page.innerText('#stats'), /511 triangles/)
  assert.match(await page.innerText('#component-detail'), /Shell 1 of 1/)
  assert.match(await page.innerText('.item'), /Edge 2 of 3/)
  await focus.press('Space')
  assert.equal(await page.locator('#focusEdge').count(), 0)
  assert.equal(await page.isDisabled('#component-focus'), true)
  assert.notEqual(await page.innerText('#scale'), '100%')
  const zoom = await page.innerText('#scale')
  await page.click('#after')
  await focus.press('Enter')
  assert.equal(await page.innerText('#scale'), zoom)
  await checkAmberOutline()
  await page.click('#cancel')
  await button.waitFor()
  assert.equal(await page.innerText('#scale'), edgeZoom)
  assert.match(await page.innerText('#component-detail'), /Shell 1 of 1/)
  assert.match(await page.innerText('.item'), /Edge 2 of 3/)
  assert.equal(await save.count(), 0)

  // Do not offer an arbitrary polygon, two loops or a duplicate of a lone face.
  const open = tetra(0).slice(1)
  for (const [file, faces] of [
    ['quad', open.slice(1)],
    ['two', [...open, ...tetra(10).slice(1)]],
    ['sheet', open.slice(0, 1)],
  ]) {
    await dropMesh(page, file + '.stl', faces)
    assert.equal(await button.count(), 0)
  }

  await page.setViewportSize({ width: 840, height: 560 })
  await page.click('#theme')
  const [a, b, c, d] = [
    [1, 1, -1],
    [1, 1, 1],
    [2, 1, 1],
    [1, 2, 1],
  ]
  const blocked = [
    ...open.map((f) => f.map((p) => p.map((x) => x * 2))),
    [a, c, b],
    [a, b, d],
    [c, a, d],
    [b, c, d],
  ]
  await dropMesh(page, 'obstructed.stl', blocked)
  await clickFill()
  await refusal.waitFor()
  assert.match(await refusal.innerText(), /intersect|contact|cross|overlap/i)
  assert.equal(await save.count(), 0)
  assert.ok(await page.locator('aside').evaluate((el) => el.scrollWidth <= el.clientWidth))
  await page.locator('#focus-guidance').press('Enter')
  await checkAmberOutline()
  assert.equal(await page.getAttribute('#xray', 'aria-pressed'), 'true')
  assert.equal(await save.count(), 0)
  await page.screenshot({ path: output + '/hole-blocked.png' })

  // Binary32 rounding would move source points. Retrying in ASCII is lossless.
  const precise = open.map((f) => f.map(([x, y, z]) => [x ? x + 1e-10 : x, y, z]))
  await dropMesh(page, 'rounding.stl', precise)
  await page.selectOption('select', 'binary')
  await clickFill()
  await refusal.waitFor()
  assert.equal(await save.count(), 0)
  await page.selectOption('select', '')
  await clickFill()
  await save.waitFor()
  await checkAmberOutline()
  await page
    .locator('#surface')
    .evaluate((c) => c.getContext('webgl2').getExtension('WEBGL_lose_context').loseContext())
  await page.locator('#fallback').waitFor()
  await checkAmberOutline()
  await dropMesh(page, 'replacement.stl', tetra(10))
  assert.equal(await focus.count(), 0)
  assert.equal(await save.count(), 0)
  assert.equal(await button.count(), 0)
  assert.equal(await page.locator('.render-error').count(), 0)
  console.log('Live triangular fill, comparison, refusal, encoding retry, renderer fallback and reset passed')
} catch (error) {
  console.error((await page.innerText('body')).slice(0, 1100))
  await page.screenshot({ path: output + '/hole-failure.png' })
  throw error
} finally {
  await browser.close()
}
