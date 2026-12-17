import test from 'node:test'
import assert from 'node:assert/strict'
import { Inspector } from '../src/inspector'
import type { Bridge, ScanResult } from '../src/inspector'
import type { DocumentResult } from '../src/mesh'
import { projection } from '../src/projection'
import { drawOverlay } from '../src/viewer'

function model(id: string): DocumentResult {
  const flat = id !== 'copy'
  return {
    id,
    name: id + '.stl',
    mesh: {
      count: flat ? 4 : 3,
      flat_records: flat ? [0] : undefined,
      binary: false,
      points: [
        [0, 0, 0],
        [2, 0, 0],
        [0, 2, 0],
        [1, 0, -1],
        [1, 0, 1],
        [1, 1, 0],
        [2, 2, 0],
      ],
      component_ids: [0, 1, 0],
      faces: [
        [0, 1, 2],
        [3, 4, 5],
        [2, 1, 6],
      ].map((ids) => ({ ids, normal: [0, 0, 1] })),
      groups: {
        multi: [],
        open: [],
        winding: [],
        flat: flat ? [{ ids: [0, 0, 0] }] : [],
        duplicate: [],
        contact: [],
      },
      assessment: { edge_valid: !flat, edge_connected_components: 2 },
    },
  }
}

function setup(Scan: Bridge['Scan'], ScanSolids: Bridge['ScanSolids'] = Scan, source = model('one')) {
  const canceled: string[] = []
  const saved: string[] = []
  const bridge: Bridge = {
    Scan,
    ScanSolids,
    Cancel: async (job) => {
      canceled.push(job)
    },
    Sample: async () => source,
    Open: async () => model('two'),
    Preview: async () => model('copy'),
    Save: async (id) => {
      saved.push(id)
      return { path: 'copy.stl' }
    },
    Import: async () => null,
    Drop: async () => null,
  }
  return { ui: new Inspector(() => bridge), canceled, saved }
}

const hits = (document: string): ScanResult => ({
  document,
  pairs: 1,
  faces: 2,
  examples: [[1, 2]],
  drawable: [[0, 1]],
})

test('scan uses drawable indices, both outlines respond to X-ray and highlights', async () => {
  const { ui } = setup(async (_, id) => hits(id))
  await ui.load('Sample')
  const camera = ui.snapshot().scene!.camera
  await ui.scan()
  assert.equal(ui.snapshot().scene!.camera, camera)
  ui.focusPair(0)
  const scene = ui.snapshot().scene!
  assert.deepEqual(scene.selection.intersection, { index: 0, drawable: [0, 1] })
  assert.ok(scene.overlay && scene.xray)
  assert.deepEqual(scene.camera.at, [1, 1, 0])
  const colors = new Set<string>()
  const ctx = {
    strokeStyle: '',
    setTransform() {},
    clearRect() {},
    setLineDash() {},
    beginPath() {},
    moveTo() {},
    lineTo() {},
    stroke() {
      colors.add(this.strokeStyle)
    },
  }
  const canvas = { getContext: () => ctx } as unknown as HTMLCanvasElement
  const view = projection(scene.camera, 250, 250)
  drawOverlay(canvas, scene, view, () => true, false)
  assert.ok(colors.size >= 3, 'two outline colors and contrast stroke')
  colors.clear()
  drawOverlay(canvas, { ...scene, xray: false }, view, () => true, false)
  drawOverlay(canvas, { ...scene, overlay: false }, view, () => false, false)
  assert.equal(colors.size, 0)
  ui.clearPair()
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
})

test('a canceled scan never overwrites a replacement or a retry', async () => {
  let resolve!: (result: ScanResult) => void
  const { ui, canceled } = setup(
    () =>
      new Promise((done) => {
        resolve = done
      })
  )
  await ui.load('Sample')
  const first = ui.scan()
  const late = resolve
  const job = ui.snapshot().job
  assert.equal(ui.snapshot().scans.one.status, 'running')
  ui.cancel()
  assert.deepEqual(canceled, [job])
  assert.equal(ui.snapshot().scans.one.status, 'canceled')
  const second = ui.scan()
  late(hits('one'))
  await first
  assert.equal(ui.snapshot().scans.one.status, 'running')
  await ui.load('Open')
  resolve(hits('one'))
  await second
  assert.deepEqual(ui.snapshot().scans, {})
  assert.equal(ui.snapshot().scene!.model.id, 'two')
})

test('original and candidate scans stay separate, comparison and Save retain identity', async () => {
  const { ui, saved } = setup(async (_, id) =>
    id === 'one' ? hits(id) : { document: id, pairs: 0, faces: 0, examples: [], drawable: [] }
  )
  await ui.load('Sample')
  await ui.scan()
  ui.focusPair(0)
  await ui.preview('')
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
  await ui.scan()
  assert.equal(ui.snapshot().scans.copy.status, 'complete')
  ui.compare(false)
  assert.equal(ui.snapshot().scene!.selection.intersection?.index, 0)
  await ui.save()
  assert.deepEqual(saved, ['copy'])
  ui.back()
  assert.deepEqual(Object.keys(ui.snapshot().scans), ['one'])
})

test('switching sides while scanning cancels the old job and ignores late failures', async () => {
  let reject!: (error: Error) => void
  const { ui } = setup(
    () =>
      new Promise((_, fail) => {
        reject = fail
      })
  )
  await ui.load('Sample')
  await ui.preview('')
  const pending = ui.scan()
  ui.compare(false)
  reject(Error('obsolete'))
  await pending
  assert.equal(ui.snapshot().scans.copy.status, 'canceled')
  assert.equal(ui.snapshot().scans.one, undefined)
  assert.equal(ui.snapshot().error, null)
})

test('an unsuccessful rescan removes pair focus even after leaving comparison', async () => {
  let calls = 0
  const { ui } = setup(async (_, id) => {
    if (++calls === 2) throw Error('unavailable')
    return hits(id)
  })
  await ui.load('Sample')
  await ui.scan()
  ui.focusPair(0)
  await ui.preview('')
  ui.compare(false)
  await ui.scan()
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
  ui.back()
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
  assert.equal(ui.snapshot().scans.one.status, 'failed')
})

test('bridge errors and mismatched result mappings never appear as a clean scan', async () => {
  for (const scan of [
    async () => {
      throw Error('scan failed')
    },
    async () => hits('wrong'),
    async () => ({ ...hits('one'), drawable: [[0, 3]] as [number, number][] }),
  ]) {
    const { ui } = setup(scan)
    await ui.load('Sample')
    await ui.scan()
    assert.equal(ui.snapshot().scans.one.status, 'failed')
    assert.equal(ui.snapshot().job, null)
  }
})

const solids = (id: string): ScanResult => ({
  ...hits(id),
  shells: [
    { status: 'indeterminate', reason: 'Crossing', records: [1, 3] },
    { status: 'indeterminate', reason: 'Open', records: [2] },
  ],
})

test('in-range drawable pairs swapped between examples cannot focus unrelated faces', async () => {
  const { ui } = setup(async (_, document) => ({
    document,
    pairs: 2,
    faces: 3,
    examples: [[1, 2], [1, 3]],
    drawable: [[0, 2], [0, 1]],
  }))
  await ui.load('Sample')
  await ui.scan()
  assert.equal(ui.snapshot().scans.one.status, 'failed')
  ui.focusPair(0)
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
})

test('a flat record cannot stand in for a drawable intersection participant', async () => {
  const { ui } = setup(async (_, id) => ({ ...solids(id), examples: [[0, 2]] }))
  await ui.load('Sample')
  await ui.scan(true)
  assert.equal(ui.snapshot().scans.one.status, 'failed')
})

test('a scan cannot be verified with missing, repeated, unordered or out-of-range flat records', async () => {
  for (const records of [undefined, [0, 0], [4, 0], [0, 5], [0, 3.5]]) {
    const source = model('one')
    source.mesh.count = 5
    source.mesh.groups.flat.push({ ids: [1, 1, 1] })
    source.mesh.flat_records = records
    const { ui } = setup(async () => hits('one'), undefined, source)
    await ui.load('Sample')
    await ui.scan()
    assert.equal(ui.snapshot().scans.one.status, 'failed', JSON.stringify(records))
  }
})

test('a solids scan accepts an empty shell list for an all-flat model', async () => {
  const source = model('one')
  source.mesh.count = 1
  source.mesh.faces = []
  source.mesh.component_ids = []
  source.mesh.assessment.edge_connected_components = 0
  const { ui } = setup(
    async (_, document) => ({ document, pairs: 0, faces: 0, examples: [], drawable: [], shells: [] }),
    undefined,
    source
  )
  await ui.load('Sample')
  await ui.scan(true)
  assert.equal(ui.snapshot().scans.one.status, 'complete')
})

test('shell membership cannot replace a missing face with a flat record in the same position', async () => {
  const result = solids('one')
  result.shells![0].records = [0, 3]
  const { ui } = setup(async () => result)
  await ui.load('Sample')
  await ui.scan(true)
  assert.equal(ui.snapshot().scans.one.status, 'failed')
  ui.focusShell(0)
  assert.equal(ui.snapshot().scene!.selection.shell, undefined)
})

test('shell focus maps interleaved records past flats and restores the ordinary check', async () => {
  const { ui } = setup(
    async (_, id) => hits(id),
    async (_, id) => solids(id)
  )
  await ui.load('Sample')
  const initial = ui.snapshot().scene!.selection
  await ui.scan(true)
  ui.focusShell(0)
  const focused = ui.snapshot().scene!
  assert.deepEqual(focused.selection.shell, { index: 0, drawable: [0, 2] })
  assert.ok(focused.overlay && focused.xray)
  ui.focusPair(0)
  assert.equal(ui.snapshot().scene!.selection.shell, undefined)
  ui.focusShell(1)
  assert.deepEqual(ui.snapshot().scene!.selection.shell?.drawable, [1])
  assert.equal(ui.snapshot().scene!.selection.intersection, undefined)
  ui.clearShell()
  assert.equal(ui.snapshot().scene!.selection, initial)
  ui.focusShell(1)
  await ui.preview('')
  assert.equal(ui.snapshot().scene!.selection.shell, undefined)
  ui.compare(false)
  assert.equal(ui.snapshot().scene!.selection.shell?.index, 1)
  await ui.scan()
  ui.back()
  ui.focusShell(0)
  assert.equal(ui.snapshot().scene!.selection.shell, undefined)
})

test('shell scans reject absent, incomplete or overlapping record sets and late results', async () => {
  for (const records of [[], [1], [1, 2], [1, 4], [3, 1], undefined]) {
    const result = solids('one')
    if (records) result.shells![0].records = records
    else delete result.shells
    const { ui } = setup(async () => result)
    await ui.load('Sample')
    await ui.scan(true)
    assert.equal(ui.snapshot().scans.one.status, 'failed')
  }
  const { ui } = setup(async (_, id) => solids(id))
  await ui.load('Sample')
  const pending = ui.scan(true)
  ui.cancel()
  await pending
  assert.deepEqual(ui.snapshot().scans.one, { status: 'canceled' })
})
