import test from 'node:test'
import assert from 'node:assert/strict'
import { Inspector, type Bridge } from '../src/inspector'
import { highlightedFaces, holeVertices, prepare, type DocumentResult } from '../src/mesh'

function file(id = 'A', filled = false): DocumentResult {
  const triangles = [
    [0, 1, 2],
    [3, 0, 2],
    [1, 3, 2],
  ]
  if (filled) triangles.push([0, 3, 1])
  return {
    id,
    name: id + '.stl',
    mesh: {
      points: [
        [0, 0, 0],
        [4, 0, 0],
        [0, 0, 4],
        [0, 4, 0],
      ],
      faces: triangles.map((ids) => ({ ids, normal: [0, 0, -1] })),
      count: triangles.length,
      binary: false,
      component_ids: triangles.map(() => 0),
      groups: {
        multi: [],
        flat: [],
        contact: [],
        winding: [],
        duplicate: [],
        open: filled ? [] : [{ ids: [1, 0] }, { ids: [0, 3] }, { ids: [3, 1] }],
      },
      assessment: { edge_valid: filled },
    },
  }
}

function setup(overrides: Partial<Bridge> = {}) {
  const ui = new Inspector(
    () =>
      ({
        Sample: async () => file(),
        Open: async () => file('B'),
        PreviewHole: async () => ({ source: 'A', candidate: file('C', true) }),
        Cancel: async () => {},
        ...overrides,
      }) as Bridge
  )
  return ui
}

test('only a single three-edge cycle on a clean source offers a fill preview', () => {
  const m = prepare(file())
  assert.deepEqual(holeVertices(m)?.sort(), [0, 1, 3])
  for (const edges of [
    [],
    [
      [0, 1],
      [1, 2],
      [2, 3],
    ],
    [
      [1, 0],
      [0, 1],
      [1, 3],
    ],
    [
      [0, 1],
      [1, 2],
      [2, 3],
      [3, 0],
    ],
  ]) {
    assert.equal(holeVertices({ ...m, groups: { ...m.groups, open: edges.map((ids) => ({ ids })) } }), null)
  }
  for (const kind of ['flat', 'duplicate', 'multi', 'winding', 'contact']) {
    assert.equal(holeVertices({ ...m, groups: { ...m.groups, [kind]: [{ ids: [0, 1] }] } }), null)
  }
  assert.equal(holeVertices({ ...m, count: 1, faces: m.faces.slice(0, 1) }), null)
})

test('fill is explicit, binds the three original point IDs, highlights only the cap and saves the candidate from either side', async () => {
  const saved: string[] = []
  let request = 0
  const ui = setup({
    PreviewGuided: async () => ({
      source: 'A',
      refusal: {
        operation: 'orient',
        cause: 'open_boundary',
        explanation: 'Open edge',
        action: 'Inspect the edge',
        locations: [],
      },
    }),
    PreviewHole: async (job, source, format, vertices) => {
      request++
      assert.ok(job)
      assert.equal(source, 'A')
      assert.equal(format, 'ascii')
      assert.deepEqual([...vertices].sort(), [0, 1, 3])
      return { source, candidate: file('C', true) }
    },
    Save: async (id) => {
      saved.push(id)
      return { path: 'copy.stl' }
    },
  })
  await ui.load('Sample')
  const original = ui.snapshot().scene!
  await ui.preview('')
  assert.equal(request, 0)
  assert.equal(ui.snapshot().preview, null)
  await ui.previewHole('ascii')
  assert.equal(request, 1)
  assert.equal(ui.snapshot().refusal, null)
  assert.equal(ui.snapshot().preview?.hole, true)
  assert.deepEqual(highlightedFaces(ui.snapshot().scene!), [3])
  assert.equal(ui.snapshot().scene!.camera, original.camera)
  await ui.save()
  ui.compare(false)
  ui.focusHole()
  assert.equal(ui.snapshot().scene!.selection.kind, 'open')
  assert.deepEqual(ui.snapshot().scene!.camera.at, [2, 2, 0])
  await ui.save()
  assert.deepEqual(saved, ['C', 'C'])
  ui.compare(true)
  ui.selectComponent(0)
  ui.focusHole()
  assert.deepEqual(highlightedFaces(ui.snapshot().scene!), [3])
  assert.ok(ui.snapshot().scene!.xray)
  ui.back()
  assert.equal(ui.snapshot().scene, original)
})

test('first Original comparison keeps the selected shell and edge until Focus opening', async () => {
  const ui = setup()
  await ui.load('Sample')
  ui.selectComponent(0)
  ui.pick(1)
  const original = ui.snapshot().scene!
  await ui.previewHole('')
  assert.deepEqual(highlightedFaces(ui.snapshot().scene!), [3])
  ui.compare(false)
  assert.equal(ui.snapshot().scene!.selection.component, 0)
  assert.equal(ui.snapshot().scene!.selection.edge, 1)
  ui.focusHole()
  assert.deepEqual(ui.snapshot().scene!.selection, { kind: 'open', area: 0, edge: null })
  assert.deepEqual(ui.snapshot().scene!.camera.at, [2, 2, 0])
  ui.compare(true)
  assert.deepEqual(highlightedFaces(ui.snapshot().scene!), [3])
  ui.compare(false)
  assert.deepEqual(ui.snapshot().scene!.selection, { kind: 'open', area: 0, edge: null })
  ui.back()
  assert.equal(ui.snapshot().scene, original)
})

test('Original uses the latest shell and edge chosen while the fill preview is pending', async () => {
  const pending = Promise.withResolvers<{ source: string; candidate: DocumentResult }>()
  const ui = setup({ PreviewHole: () => pending.promise })
  await ui.load('Sample')
  ui.pick(0)
  const ready = ui.previewHole('')
  ui.selectComponent(0)
  ui.pick(2)
  pending.resolve({ source: 'A', candidate: file('C', true) })
  await ready
  assert.equal(ui.snapshot().scene!.model.id, 'C')
  ui.compare(false)
  assert.equal(ui.snapshot().scene!.selection.component, 0)
  assert.equal(ui.snapshot().scene!.selection.edge, 2)
})

test('refused, stale, malformed and unavailable fill results cannot enable Save or ordinary repair', async () => {
  for (const mode of ['wrong source', 'wrong face', 'moved', 'reordered', 'refused', 'unsupported']) {
    let fallback = false
    const candidate = file('C', true)
    if (mode === 'wrong face') candidate.mesh.faces[3].ids = [1, 2, 3]
    if (mode === 'moved') candidate.mesh.points[2][2] = 5
    if (mode === 'reordered') candidate.mesh.faces[0].ids.reverse()
    const ui = setup({
      Preview: async () => {
        fallback = true
        return candidate
      },
      PreviewHole:
        mode === 'unsupported'
          ? undefined
          : async () =>
              mode === 'refused'
                ? {
                    source: 'A',
                    refusal: {
                      operation: 'fill',
                      cause: 'contact',
                      explanation: 'A collision',
                      action: 'Check it',
                      locations: [],
                    },
                  }
                : { source: mode === 'wrong source' ? 'B' : 'A', candidate },
    })
    await ui.load('Sample')
    await ui.previewHole('')
    assert.equal(fallback, false)
    assert.equal(ui.snapshot().preview, null, mode)
    assert.equal(ui.snapshot().scene!.model.id, 'A')
    if (mode === 'refused') assert.equal(ui.snapshot().refusal?.operation, 'fill')
    else assert.ok(ui.snapshot().error)
  }
})

test('a fill must return exactly one result branch', async () => {
  const refusal = {
    operation: 'fill',
    cause: 'contact',
    explanation: 'Collision',
    action: 'Check it',
    locations: [],
  }
  for (const result of [{ source: 'A' }, { source: 'A', candidate: file('C', true), refusal }]) {
    const ui = setup({ PreviewHole: async () => result })
    await ui.load('Sample')
    const original = ui.snapshot().scene
    await ui.previewHole('')
    assert.equal(ui.snapshot().scene, original)
    assert.equal(ui.snapshot().preview, null)
    assert.equal(ui.snapshot().refusal, null)
    assert.ok(ui.snapshot().error)
  }
})

test('cancel or replace a fill before its response arrives', async () => {
  for (const result of [
    { source: 'A', candidate: file('C', true) },
    {
      source: 'A',
      refusal: {
        operation: 'fill',
        cause: 'contact',
        explanation: 'Collision',
        action: 'Check it',
        locations: [],
      },
    },
  ])
    for (const replace of [true, false]) {
      const pending = Promise.withResolvers<typeof result>()
      const ui = setup({ PreviewHole: () => pending.promise })
      await ui.load('Sample')
      const ready = ui.previewHole('')
      if (replace) await ui.load('Open')
      else ui.cancel()
      ui.selectComponent(0)
      const current = ui.snapshot().scene
      pending.resolve(result)
      await ready
      assert.equal(ui.snapshot().scene, current)
      assert.equal(ui.snapshot().refusal, null)
      assert.equal(ui.snapshot().scene!.model.id, replace ? 'B' : 'A')
      assert.equal(ui.snapshot().preview, null)
    }
})
