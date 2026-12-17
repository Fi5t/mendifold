import test from 'node:test'
import assert from 'node:assert/strict'
import { Inspector, type Bridge, type NearResult } from '../src/inspector'
import { drawOverlay } from '../src/viewer'
import { projection } from '../src/projection'

const gap = 2 ** -20
const points = [
  [0, 0, 0],
  [1, 0, 0],
  [0, 1, 0],
  [0, 0, gap],
  [-1, 0, gap],
  [0, -1, gap],
]
const hits = (document: string): NearResult => ({
  document,
  near_vertices: {
    threshold: gap,
    boundary_vertices: 6,
    pairs: 1,
    examples: [{ ids: [0, 3], points: [points[0], points[3]], distance: gap, scale: 1, ratio: gap }],
  },
})
function file(id: string, closed = false) {
  const faces = [
    [0, 1, 2],
    [3, 4, 5],
  ]
  return {
    id,
    name: id + '.stl',
    mesh: {
      points,
      count: 2,
      binary: false,
      component_ids: [0, 1],
      faces: faces.map((ids) => ({ ids, normal: [0, 0, 1] })),
      groups: {
        multi: [],
        winding: [],
        duplicate: [],
        flat: [],
        contact: [],
        open: closed ? [] : faces.flatMap((ids) => ids.map((v, i) => ({ ids: [v, ids[(i + 1) % 3]] }))),
      },
      assessment: { edge_valid: closed },
    },
  }
}
async function setup(ScanNear: NonNullable<Bridge['ScanNear']>) {
  const saved: string[] = []
  const canceled: string[] = []
  const ui = new Inspector(
    () =>
      ({
        Sample: async () => file('a'),
        Open: async () => file('b'),
        ScanNear,
        Scan: async (_, document) => ({ document, pairs: 0, faces: 0, examples: [], drawable: [] }),
        Preview: async () => file('fixed', true),
        Save: async (id) => {
          saved.push(id)
          return { path: 'copy.stl' }
        },
        Cancel: async (id) => {
          canceled.push(id)
        },
      }) as Bridge
  )
  await ui.load('Sample')
  return { ui, saved, canceled }
}

test('advisory scan preserves checks and highlights both boundary vertices on demand', async () => {
  const { ui } = await setup(async (_, id) => hits(id))
  await ui.scan()
  ui.selectComponent(1)
  const original = ui.snapshot().scene!
  await ui.scanNear()
  assert.equal(ui.snapshot().scene, original)
  assert.equal(ui.snapshot().scans.a.status, 'complete')
  assert.equal(ui.snapshot().near.a.status, 'complete')
  ui.focusNear(0)
  const scene = ui.snapshot().scene!
  assert.deepEqual(scene.selection.near, { index: 0, ids: [0, 3] })
  assert.deepEqual(scene.camera.at, [0, 0, gap / 2])
  assert.ok(scene.xray && scene.overlay)
  const colors = new Set<string>()
  const ctx = {
    fillStyle: '',
    strokeStyle: '',
    setTransform() {},
    clearRect() {},
    setLineDash() {},
    beginPath() {},
    moveTo() {},
    lineTo() {},
    arc() {},
    roundRect() {},
    fillText() {},
    measureText() {
      return { width: 12 }
    },
    stroke() {
      colors.add(this.strokeStyle)
    },
    fill() {
      colors.add(this.fillStyle)
    },
  }
  const canvas = { getContext: () => ctx } as unknown as HTMLCanvasElement
  for (const zoom of [1, scene.camera.z]) {
    colors.clear()
    const view = projection({ ...scene.camera, z: zoom }, 250, 250)
    drawOverlay(canvas, scene, view, () => true, false)
    assert.ok(colors.has('#ffb328') && colors.has('#42d9ff'))
    colors.clear()
    drawOverlay(canvas, { ...scene, xray: false }, view, () => true, false)
    drawOverlay(canvas, { ...scene, overlay: false }, view, () => false, false)
    assert.equal(colors.size, 0)
  }
  ui.clearPair()
  assert.equal(ui.snapshot().scene!.selection, original.selection)
})

test('invalid near report or incomplete search cannot appear as a completed check', async () => {
  for (const change of ['source', 'points', 'adjacent', 'count', 'threshold', 'ratio', 'repeat', 'budget']) {
    const { ui } = await setup(async () => {
      if (change === 'budget') throw Error('Search incomplete')
      const r = hits(change === 'source' ? 'b' : 'a')
      const n = r.near_vertices,
        e = n.examples[0]
      if (change === 'points') e.points = [points[0], points[1]]
      if (change === 'adjacent') {
        e.ids = [0, 1]
        e.points = [points[0], points[1]]
      }
      if (change === 'count') n.pairs = 0
      if (change === 'threshold') n.threshold = 2 * gap
      if (change === 'ratio') e.ratio = 0
      if (change === 'repeat') {
        n.examples.push(e)
        n.pairs++
      }
      return r
    })
    await ui.scanNear()
    assert.equal(ui.snapshot().near.a.status, 'failed', change)
    ui.focusNear(0)
    assert.equal(ui.snapshot().scene!.selection.near, undefined)
  }
})

test('cancellation, retry and replacement suppress late reports with reused IDs', async () => {
  for (const replace of [true, false]) {
    const pending = Promise.withResolvers<NearResult>()
    let first = true
    const { ui, canceled } = await setup(async (_, id) => {
      if (first) {
        first = false
        return pending.promise
      }
      return hits(id)
    })
    const ready = ui.scanNear()
    const job = ui.snapshot().job
    if (replace) await ui.load('Open')
    else {
      ui.cancel()
      assert.equal(ui.snapshot().near.a.status, 'canceled')
    }
    assert.deepEqual(canceled, [job])
    await ui.scanNear()
    ui.focusNear(0)
    const state = ui.snapshot()
    pending.reject(Error('late error'))
    await ready
    assert.equal(ui.snapshot(), state)
    assert.deepEqual(Object.keys(state.near), [replace ? 'b' : 'a'])
  }
})

test('comparison, scan cancellation and Save respect document-local proximity results', async () => {
  const pending = Promise.withResolvers<NearResult>()
  const { ui, saved } = await setup(async (_, id) => (id === 'fixed' ? pending.promise : hits(id)))
  await ui.scanNear()
  ui.focusNear(0)
  await ui.preview('')
  const ready = ui.scanNear()
  ui.compare(false)
  pending.resolve(hits('fixed'))
  await ready
  assert.equal(ui.snapshot().near.fixed.status, 'canceled')
  assert.equal(ui.snapshot().near.a.status, 'complete')
  await ui.save()
  assert.deepEqual(saved, ['fixed'])
  ui.back()
  assert.equal(ui.snapshot().near.fixed, undefined)
  assert.deepEqual(ui.snapshot().scene!.selection.near?.ids, [0, 3])
})
