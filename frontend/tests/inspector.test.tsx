import test from 'node:test'
import React from 'react'
import assert from 'node:assert/strict'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, subscribeRuntime } from '../src/inspector'
import type { Bridge } from '../src/inspector'
import { prepare, zoomBy } from '../src/mesh'
import { Panel } from '../src/Panel'

function file(id = 'source', contacts = 1, repaired = false) {
  const points = [
    [0, 0, 0],
    [0.000114, 0, 0],
    [0.5, 0, 1],
    [0.50001, 0, 1],
    [51, 2, 3],
    [5, 5, 5],
  ]
  const multi = repaired
    ? []
    : [
        [3, 4],
        [0, 1],
        [1, 2],
      ].map((ids) => ({ ids, uses: 4 }))
  return {
    id,
    name: id + '.stl',
    mesh: {
      points,
      component_ids: [0],
      faces: [{ ids: [0, 1, 2], normal: [0, 1, 0] }],
      count: 12,
      binary: true,
      groups: {
        multi,
        open: [],
        winding: [],
        duplicate: [],
        flat: [],
        contact: points.slice(0, contacts).map((_, i) => ({ ids: [i] })),
      },
      assessment: { edge_valid: repaired, disconnected_vertex_links: contacts },
    },
  }
}

function setup(overrides: Partial<Bridge> = {}) {
  const bridge: Bridge = {
    Open: async () => file(),
    Sample: async () => file(),
    Import: async () => file(),
    Drop: async () => file(),
    Preview: async () => file('candidate', 2, true),
    ScanSolids: async (_, document) => ({
      document,
      pairs: 0,
      faces: 0,
      examples: [],
      drawable: [],
      shells: [],
    }),
    Scan: async (_, document) => ({ document, pairs: 0, faces: 0, examples: [], drawable: [] }),
    Save: async () => ({ path: '' }),
    Cancel: async () => {},
    ...overrides,
  }
  return new Inspector(() => bridge)
}

function markup(ui: Inspector) {
  return renderToStaticMarkup(<Panel ui={ui} state={ui.snapshot()} />)
}

test('camera gestures preserve the panel snapshot and preview captures the newest camera', async () => {
  const ui = setup()
  await ui.load('Sample')
  const panel = ui.panelSnapshot()
  const camera = zoomBy(ui.snapshot().scene!.camera, 2)
  ui.updateScene({ camera })
  assert.equal(ui.panelSnapshot(), panel)
  assert.equal(ui.snapshot().scene!.camera, camera)
  const current = ui.snapshot()
  ui.updateScene({ camera: { ...camera } })
  assert.equal(ui.snapshot(), current)
  await ui.preview('')
  assert.notEqual(ui.panelSnapshot(), panel)
  assert.equal(ui.snapshot().preview!.original.camera, camera)
  ui.back()
  assert.equal(ui.snapshot().scene!.camera, camera)
})

test('connected areas use shared IDs only, largest first, preserving edge uses', () => {
  const model = prepare(file())
  assert.deepEqual(model.size, [51, 5, 5])
  assert.deepEqual(
    model.areas.multi.map((box) => box.list.map((e) => e.ids)),
    [
      [
        [0, 1],
        [1, 2],
      ],
      [[3, 4]],
    ]
  )
  assert.equal(model.areas.multi[0].list[0].uses, 4)
  assert.equal(model.areas.contact[0].diam, 0)
})

test('native drop uses a single token, receives progress, and unsubscribes on cleanup', async () => {
  const pending = Promise.withResolvers<ReturnType<typeof file>>()
  const calls: string[][] = []
  const handlers = new Map()
  const ui = setup({
    Drop: (...args: string[]) => {
      calls.push(args)
      return pending.promise
    },
  })
  const cleanup = subscribeRuntime(ui, {
    EventsOn(name, callback) {
      handlers.set(name, callback)
      return () => handlers.delete(name)
    },
  })
  const loading = handlers.get('stl-drop')('opaque')
  assert.deepEqual(calls, [[ui.snapshot().job, 'opaque']])
  handlers.get('progress')({ job: calls[0][0], stage: 'Reading STL' })
  assert.equal(ui.snapshot().stage, 'Reading STL')
  pending.resolve(file('dropped'))
  await loading
  assert.equal(ui.snapshot().scene!.model.id, 'dropped')
  cleanup()
  assert.equal(handlers.size, 0)
})

test('oversized browser drops are refused before reading the file', async () => {
  const ui = setup()
  await ui.load({ size: 24000001 } as File)
  assert.match(ui.snapshot().error!, /24 MB/)
})

test('a canceled native request cannot attach its cancellation failure to a newer cancellation', async () => {
  const late = Promise.withResolvers<void>()
  let calls = 0
  const ui = setup({
    Open: () => new Promise(() => {}),
    Cancel: () => (++calls === 1 ? late.promise : Promise.resolve()),
  })
  void ui.load('Open')
  ui.cancel()
  void ui.load('Open')
  ui.cancel()
  late.reject('first cancel failed')
  await Promise.resolve()
  assert.equal(ui.snapshot().notice, 'Canceled.')
  assert.equal(ui.snapshot().error, null)
})

test('a duplicate face and collapsed face each remain selectable and focusable', async () => {
  const input = file()
  const ui = setup({
    Open: async () => ({
      ...input,
      mesh: {
        ...input.mesh,
        groups: {
          ...input.mesh.groups,
          duplicate: [{ ids: [0, 1, 2] }],
          flat: [{ ids: [2, 2, 2] }],
        },
      },
    }),
  })
  await ui.load('Open')
  for (const kind of ['duplicate', 'flat'] as const) {
    ui.select(kind, 0)
    ui.pick(0, true)
    assert.match(markup(ui), /Face 1 of 1/)
    assert.ok(Number.isFinite(ui.snapshot().scene!.camera.z))
  }
})

test('preview verification rejects contradictory contact counts', async () => {
  const result = file('candidate', 1, true)
  result.mesh.assessment.disconnected_vertex_links = 0
  const ui = setup({ Preview: async () => result })
  await ui.load('Open')
  await ui.preview('')
  assert.equal(ui.snapshot().preview, null)
  assert.match(ui.snapshot().error!, /verification/i)
})

test('the viewer stays interactive while preview runs and captures the latest inspection on completion', async () => {
  const pending = Promise.withResolvers<ReturnType<typeof file>>()
  const ui = setup({ Preview: () => pending.promise })
  await ui.load('Open')
  const preview = ui.preview('')
  ui.select('multi', 1)
  ui.updateScene({ camera: zoomBy(ui.snapshot().scene!.camera, 2), xray: true })
  const last = ui.snapshot().scene!
  pending.resolve(file('verified', 1, true))
  await preview
  assert.deepEqual(ui.snapshot().scene!.camera, last.camera)
  ui.back()
  assert.deepEqual(ui.snapshot().scene, last)
})

test('focus magnifies tiny edges and turns hidden highlights on', async () => {
  const ui = setup()
  await ui.load('Open')
  ui.updateScene({ overlay: false })
  ui.pick(0, true)
  const scene = ui.snapshot().scene!
  assert.ok(scene.camera.z > 100000)
  assert.deepEqual(scene.camera.at, [0.000057, 0, 0])
  assert.equal(scene.xray, true)
  assert.equal(scene.overlay, true)
  assert.match(markup(ui), /0.0001140 mm/)
  ui.select('multi', 1)
  assert.equal(ui.snapshot().scene!.selection.edge, null)
  ui.select('contact', 0)
  assert.ok(Number.isFinite(ui.snapshot().scene!.camera.z))
  assert.match(markup(ui), /Focus vertex/)
})

test('preview uses source ID and chosen format, keeps comparison aligned and restores inspection', async () => {
  const calls: string[][] = []
  const ui = setup({
    Preview: async (...args: string[]) => {
      calls.push(args)
      return file('verified', 2, true)
    },
  })
  await ui.load('Sample')
  ui.pick(1, true)
  ui.updateScene({ xray: false, overlay: false })
  const original = ui.snapshot().scene!
  await ui.preview('ascii')
  assert.deepEqual(calls[0].slice(1), ['source', 'ascii'])
  assert.equal(ui.snapshot().scene!.selection.kind, 'contact')
  assert.deepEqual(ui.snapshot().scene!.camera, original.camera)
  assert.match(markup(ui), /Vertex contacts increased/)
  ui.select('contact', 1)
  const moved = zoomBy(ui.snapshot().scene!.camera, 1.25, 9, 10)
  ui.updateScene({ camera: moved })
  ui.compare(false)
  assert.equal(ui.snapshot().scene!.model.id, 'source')
  assert.deepEqual(ui.snapshot().scene!.camera, moved)
  assert.deepEqual(ui.snapshot().scene!.selection, original.selection)
  ui.compare(true)
  assert.equal(ui.snapshot().scene!.selection.area, 1)
  ui.back()
  assert.deepEqual(ui.snapshot().scene, original)
  assert.equal(ui.snapshot().preview, null)
  assert.doesNotMatch(markup(ui), /Save repaired copy/)
})

for (const [before, after, message] of [
  [1, 0, 'No vertex contacts'],
  [0, 0, 'No vertex contacts'],
  [3, 1, 'decreased'],
  [2, 2, 'unchanged'],
] as const) {
  test('preview reports actual contacts ' + before + ' to ' + after, async () => {
    const ui = setup({
      Open: async () => file('src', before),
      Preview: async () => file('fixed', after, true),
    })
    await ui.load('Open')
    await ui.preview('')
    const html = markup(ui)
    assert.match(html, new RegExp(message, 'i'))
    assert.match(html, /Vertex contacts/)
    assert.doesNotMatch(html, /contacts increased/i)
    assert.equal(ui.snapshot().scene!.selection.kind, after ? 'contact' : null)
    if (!after) assert.doesNotMatch(html, /Focus vertex/)
  })
}

test('failed repair or failed verification keeps original open and cannot save', async () => {
  for (const Preview of [
    async () => {
      throw 'Cannot preserve this shape'
    },
    async () => file('invalid'),
  ]) {
    const ui = setup({ Preview })
    await ui.load('Open')
    const source = ui.snapshot().scene
    await ui.preview('binary')
    assert.match(ui.snapshot().error!, /preserve this shape|verification/i)
    assert.equal(ui.snapshot().scene, source)
    assert.equal(ui.snapshot().preview, null)
    assert.doesNotMatch(markup(ui), /Focus remaining issue|focus-guidance/)
    assert.doesNotMatch(markup(ui), /Save repaired copy/)
  }
})

test('failed opens and native dialog cancellation retain the current document', async () => {
  const ui = setup({ Open: async () => null, Sample: async () => file() })
  await ui.load('Sample')
  const scene = ui.snapshot().scene
  await ui.load('Open')
  assert.equal(ui.snapshot().scene, scene)
  assert.equal(ui.snapshot().error, null)
  const bad = setup({
    Open: async () => {
      throw 'Malformed STL'
    },
  })
  await bad.load('Sample')
  await bad.load('Open')
  assert.equal(bad.snapshot().scene!.model.id, 'source')
  assert.match(bad.snapshot().error!, /Malformed STL/)
})

test('stale responses and progress cannot replace a newer job', async () => {
  const pending = Promise.withResolvers<ReturnType<typeof file>>()
  const next = Promise.withResolvers<ReturnType<typeof file>>()
  const canceled: string[] = []
  const ui = setup({
    Open: () => pending.promise,
    Sample: () => next.promise,
    Cancel: async (id: string) => {
      canceled.push(id)
    },
  })
  const opening = ui.load('Open'),
    first = ui.snapshot().job!
  const loading = ui.load('Sample'),
    second = ui.snapshot().job!
  assert.notEqual(second, first)
  assert.deepEqual(canceled, [first])
  ui.progress({ job: second, stage: 'Checking edges' })
  ui.progress({ job: first, stage: 'Stale' })
  assert.equal(ui.snapshot().stage, 'Checking edges')
  next.resolve(file('new'))
  await loading
  pending.resolve(file('old'))
  await opening
  assert.equal(ui.snapshot().scene!.model.id, 'new')
  assert.equal(ui.snapshot().job, null)
})

test('cancel during preview suppresses late errors and leaves inspection ready', async () => {
  const pending = Promise.withResolvers<never>()
  const canceled: string[] = []
  const ui = setup({
    Preview: () => pending.promise,
    Cancel: async (id: string) => {
      canceled.push(id)
    },
  })
  await ui.load('Open')
  const preview = ui.preview('')
  const id = ui.snapshot().job!
  ui.cancel()
  pending.reject('operation canceled')
  await preview
  assert.deepEqual(canceled, [id])
  assert.equal(ui.snapshot().error, null)
  assert.equal(ui.snapshot().job, null)
  assert.equal(ui.snapshot().scene!.model.id, 'source')
})

test('cleanup warning confirms the saved path and keeps the preview', async () => {
  const ui = setup({
    Save: async () => ({ path: '/tmp/copy.stl', warning: 'Could not remove /tmp/.mendifold-123' }),
  })
  await ui.load('Open')
  await ui.preview('')
  await ui.save()
  const state = ui.snapshot()
  assert.match(state.notice!, /Saved.*copy\.stl/)
  assert.match(state.warning!, /\.mendifold-123/)
  assert.equal(state.error, null)
  assert.equal(state.preview!.candidate.id, 'candidate')
  ui.dismiss()
  assert.equal(ui.snapshot().warning, null)
})

test('save only sends verified candidate, handles cancel, failure and retry while viewing original', async () => {
  const ids: string[] = []
  const ui = setup({
    Save: async (id: string) => {
      ids.push(id)
      if (ids.length === 1) return { path: '' }
      if (ids.length === 2) throw 'Read only folder'
      return { path: '/tmp/fixed.stl' }
    },
  })
  await ui.load('Open')
  await ui.save()
  await ui.preview('')
  ui.compare(false)
  await ui.save()
  assert.doesNotMatch(ui.snapshot().notice ?? '', /saved/i)
  await ui.save()
  assert.match(ui.snapshot().error!, /Read only folder.*writable folder/)
  assert.equal(ui.snapshot().refusal,null)
  await ui.save()
  assert.deepEqual(ids, ['candidate', 'candidate', 'candidate'])
  assert.match(ui.snapshot().notice!, /fixed.stl/)
  assert.equal(ui.snapshot().error, null)
})
