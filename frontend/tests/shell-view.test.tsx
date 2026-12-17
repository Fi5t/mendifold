import test from 'node:test'
import assert from 'node:assert/strict'
import { Inspector, type Bridge } from '../src/inspector'
import { fit, prepare, type DocumentResult } from '../src/mesh'
import { pickComponent, projection } from '../src/projection'

function file(id = 'source'): DocumentResult {
  const flat = id !== 'copy'
  return {
    id,
    name: id + '.stl',
    mesh: {
      points: [
        [-10, -10, 0],
        [10, -10, 0],
        [0, 10, 0],
        [-0.01, -0.01, 1],
        [0.01, -0.01, 1],
        [0, 0.01, 1],
      ],
      faces: [
        [0, 1, 2],
        [5, 4, 3],
        [2, 1, 0],
      ].map((ids) => ({ ids, normal: [0, 0, 1] })),
      component_ids: [0, 1, 0],
      count: flat ? 4 : 3,
      flat_records: flat ? [2] : undefined,
      binary: false,
      groups: {
        multi: [],
        open: [],
        winding: [],
        flat: flat ? [{ ids: [0, 0, 0] }] : [],
        duplicate: [],
        contact: [{ ids: [0] }],
      },
      assessment: { edge_valid: !flat, edge_connected_components: 2 },
    },
  }
}

async function setup() {
  const saved: string[] = []
  const bridge: Bridge = {
    Sample: async () => file(),
    Open: async () => file('new'),
    Preview: async () => file('copy'),
    Drop: async () => null,
    Import: async () => null,
    Cancel: async () => {},
    Save: async (id) => {
      saved.push(id)
      return { path: 'copy.stl' }
    },
    Scan: async (_, document) => ({ document, pairs: 1, faces: 2, examples: [[0, 1]], drawable: [[0, 1]] }),
    ScanSolids: async (_, document) => ({
      document,
      pairs: 0,
      faces: 0,
      examples: [],
      drawable: [],
      shells: [
        { status: 'indeterminate', reason: 'Open', records: document === 'copy' ? [0, 2] : [0, 3] },
        { status: 'indeterminate', reason: 'Open', records: [1] },
      ],
    }),
  }
  const ui = new Inspector(() => bridge)
  await ui.load('Sample')
  ui.select('contact', 0)
  return { ui, saved, scene: () => ui.snapshot().scene! }
}

test('ordinary browsing wraps, preserves findings and leaves the camera alone until focus', async () => {
  const { ui, scene } = await setup()
  const initial = scene()
  assert.deepEqual(initial.model.components, [[0, 2], [1]])
  ui.stepComponent(-1)
  assert.equal(scene().selection.component, 1)
  ui.stepComponent(1)
  assert.equal(scene().selection.component, 0)
  ui.stepComponent(-1)
  assert.equal(scene().camera, initial.camera)
  assert.equal(scene().selection.kind, 'contact')
  ui.select('contact', 0)
  ui.pick(0)
  assert.equal(scene().selection.component, 1)
  ui.focusComponent()
  assert.deepEqual(scene().camera.at, [0, 0, 1])
  assert.ok(scene().camera.z > 300 && scene().xray)
  ui.updateScene({ xray: false, overlay: false })
  assert.equal(scene().selection.component, 1)
  ui.showAll()
  assert.equal(scene().selection.component, undefined)
  assert.equal(scene().selection.edge, 0)
  assert.deepEqual(ui.snapshot().scans, {})
})

test('surface picking chooses the closest face from either side, including reversed faces', () => {
  const model = prepare(file())
  const view = (el: number) => projection({ ...fit(model), az: 0, el }, 400, 400)
  assert.equal(pickComponent(model, view(Math.PI / 2), 200, 200), 1)
  assert.equal(pickComponent(model, view(-Math.PI / 2), 200, 200), 0)
  assert.equal(pickComponent(model, view(Math.PI / 2), 0, 0), undefined)
  assert.equal(pickComponent(model, view(0), 200, 200), undefined)
})

test('component selection belongs to a snapshot and survives temporary scan focus', async () => {
  const { ui, scene, saved } = await setup()
  ui.selectComponent(1)
  await ui.scan()
  ui.focusPair(0)
  assert.equal(scene().selection.component, undefined)
  ui.clearPair()
  assert.equal(scene().selection.component, 1)
  await ui.scan(true)
  ui.focusShell(0)
  assert.equal(scene().selection.component, undefined)
  ui.clearShell()
  assert.equal(scene().selection.component, 1)
  ui.focusShell(0)
  ui.selectComponent(0)
  assert.equal(scene().selection.shell, undefined)
  assert.equal(scene().selection.kind, 'contact')
  await ui.preview('')
  assert.equal(scene().selection.component, undefined)
  ui.selectComponent(1)
  ui.compare(false)
  assert.equal(scene().selection.component, 0)
  ui.showAll()
  await ui.save()
  assert.deepEqual(saved, ['copy'])
  ui.compare(true)
  assert.equal(scene().selection.component, 1)
  ui.back()
  assert.equal(scene().selection.component, 0)
  await ui.load('Open')
  assert.equal(scene().selection.component, undefined)
})

test('reject malformed membership and accept empty all-flat data', () => {
  for (const ids of [
    [1, 0, 0],
    [0, 1],
    [0, 2, 1],
    [0, 0, 0],
    [0, 1, -1],
  ]) {
    const f = file()
    f.mesh.component_ids = ids
    assert.throws(() => prepare(f), /component/i)
  }
  const flat = file()
  flat.mesh.count = 1
  flat.mesh.flat_records = [0]
  flat.mesh.groups.contact = []
  flat.mesh.faces = []
  flat.mesh.component_ids = []
  flat.mesh.assessment.edge_connected_components = 0
  assert.deepEqual(prepare(flat).components, [])
})
