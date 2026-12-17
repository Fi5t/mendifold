import test from 'node:test'
import assert from 'node:assert/strict'
import { Inspector, type Bridge, type Refusal } from '../src/inspector'
import { drawOverlay } from '../src/viewer'
import { projection } from '../src/projection'

function source(id = 'A') {
  return {
    id,
    name: id + '.stl',
    mesh: {
      points: [
        [0, 0, 0],
        [2, 0, 0],
        [0, 2, 0],
        [20, 3, 4],
        [21, 3, 4],
        [20, 4, 4],
      ],
      faces: [
        [0, 1, 2],
        [3, 4, 5],
      ].map((ids) => ({ ids, normal: [0, 0, 1] })),
      count: 3,
      binary: false,
      component_ids: [0, 1],
      flat_records: [1],
      groups: {
        multi: [],
        open: [{ ids: [0, 1] }, { ids: [3, 4] }],
        flat: [{ ids: [0, 0, 0] }],
        duplicate: [],
        winding: [],
        contact: [],
      },
      assessment: { edge_valid: false },
    },
  }
}
const boundary: Refusal = {
  operation: 'Orient faces',
  cause: 'open_boundary',
  explanation: 'There is an opening.',
  action: 'Check it in the source editor.',
  locations: [
    {
      kind: 'edge',
      record: 2,
      points: [
        [20, 3, 4],
        [21, 3, 4],
      ],
    },
  ],
}
async function setup(PreviewGuided: NonNullable<Bridge['PreviewGuided']>) {
  const ui = new Inspector(
    () =>
      ({
        Sample: async () => source(),
        Open: async () => source('B'),
        PreviewGuided,
        Preview: async () => {
          throw Error('legacy preview')
        },
        Cancel: async () => {},
      }) as Bridge
  )
  await ui.load('Sample')
  return ui
}

test('guidance waits for focus, targets the surviving record and restores the ordinary selection', async () => {
  const ui = await setup(async () => ({ source: 'A', refusal: boundary }))
  ui.selectComponent(0)
  const before = ui.snapshot().scene!
  await ui.preview('')
  assert.deepEqual(ui.snapshot().refusal, boundary)
  assert.equal(ui.snapshot().scene, before)
  assert.equal(ui.snapshot().preview, null)
  ui.focusGuidance(0)
  const scene = ui.snapshot().scene!
  assert.equal(scene.selection.kind, null)
  assert.equal(scene.selection.component, undefined)
  assert.deepEqual(scene.camera.at, [20.5, 3, 4])
  assert.ok(scene.overlay && scene.xray)
  const view = projection(scene.camera, 250, 250)
  const ends: number[][] = []
  const ctx = {
    setTransform() {},
    clearRect() {},
    setLineDash() {},
    beginPath() {},
    moveTo(x: number, y: number) {
      ends.push([x, y])
    },
    lineTo(x: number, y: number) {
      ends.push([x, y])
    },
    stroke() {},
    arc() {},
    fill() {},
  }
  drawOverlay({ getContext: () => ctx } as unknown as HTMLCanvasElement, scene, view, () => false, false)
  assert.deepEqual(
    ends.slice(0, 2),
    boundary.locations[0].points.map((p) => view.project(p).slice(0, 2))
  )
  ui.dismiss()
  assert.equal(ui.snapshot().refusal, null)
  assert.deepEqual(ui.snapshot().scene!.selection, before.selection)
})

test('mismatched record or partial conflict evidence cannot enable a false marker', async () => {
  for (const record of [0, 1, 3, -1, 0.5]) {
    const refusal = { ...boundary, locations: [...boundary.locations, { ...boundary.locations[0], record }] }
    const ui = await setup(async () => ({ source: 'A', refusal }))
    const before = ui.snapshot().scene
    await ui.preview('')
    assert.equal(ui.snapshot().refusal?.locations.length, 0)
    ui.focusGuidance(0)
    assert.equal(ui.snapshot().scene, before)
  }
})

test('guidance navigation can move between a point and a parent region and leaves no marker after retry', async () => {
  let first = true
  const ui = await setup(async () => {
    if (!first) throw Error('unavailable')
    first = false
    return {
      source: 'A',
      refusal: {
        ...boundary,
        locations: [
          { kind: 'point', record: 0, points: [[2, 0, 0]] },
          { kind: 'region', record: 2, points: source().mesh.points.slice(3) },
        ],
      },
    }
  })
  await ui.preview('')
  ui.focusGuidance(0)
  assert.deepEqual(ui.snapshot().scene!.camera.at, [2, 0, 0])
  ui.focusGuidance(1)
  assert.deepEqual(ui.snapshot().scene!.camera.at, [20.5, 3.5, 4])
  await ui.preview('')
  assert.equal(ui.snapshot().refusal, null)
  assert.equal(ui.snapshot().scene!.selection.guidance, undefined)
  assert.match(ui.snapshot().error!, /unavailable/)
})

test('late, canceled or wrongly attributed guidance never lands on a replacement document', async () => {
  for (const action of ['cancel', 'replace', 'wrong ID']) {
    const pending = Promise.withResolvers<{ source: string; refusal: Refusal }>()
    const ui = await setup(() => pending.promise)
    const preview = ui.preview('')
    if (action === 'replace') await ui.load('Open')
    if (action === 'cancel') ui.cancel()
    const current = ui.snapshot().scene
    pending.resolve({ source: action === 'wrong ID' ? 'B' : 'A', refusal: boundary })
    await preview
    assert.equal(ui.snapshot().scene, current)
    assert.equal(ui.snapshot().refusal, null)
    assert.equal(ui.snapshot().preview, null)
  }
})
