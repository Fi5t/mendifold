import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import {
  Inspector,
  type NearPair,
  type NearState,
  type Proximity,
  type ScanResult,
  type State,
} from '../src/inspector'
import { fit, initialSelection, prepare, type Scene } from '../src/mesh'
import { Panel } from '../src/Panel'

const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})
const threshold = 2 ** -20
const points = [
  [1, 0, 0],
  [2, 0, 0],
  [1, 1, 0],
  [1 + 2 ** -25, 0, 0],
  [1, 0, threshold],
]
const model = prepare({
  id: 'source',
  name: 'slot.stl',
  mesh: {
    points,
    count: 3,
    binary: false,
    component_ids: [0, 0, 0],
    faces: [0, 3, 4].map((i) => ({ ids: [i, 1, 2], normal: [0, 0, 1] })),
    groups: {
      multi: [{ ids: [1, 2] }],
      open: [0, 3, 4].flatMap((i) => [{ ids: [i, 1] }, { ids: [2, i] }]),
      winding: [],
      duplicate: [],
      flat: [],
      contact: [],
    },
    assessment: { edge_valid: false },
  },
})
const scene: Scene = {
  model,
  selection: initialSelection(model),
  camera: fit(model),
  overlay: true,
  xray: false,
}
const examples = [3, 4].map((i): NearPair => {
  const distance = i === 3 ? 2 ** -25 : threshold
  const scale = i === 3 ? 1 - distance : 1
  return { ids: [0, i], points: [points[0], points[i]], distance, scale, ratio: distance / scale }
})

function complete(overrides: Partial<Proximity> = {}, document = model.id): NearState {
  const near_vertices = { threshold, boundary_vertices: points.length, pairs: 2, examples, ...overrides }
  return { status: 'complete', result: { document, near_vertices } }
}

function markup(scan?: NearState, overrides: Partial<State> = {}) {
  const state = { ...ui.snapshot(), scene, near: scan ? { source: scan } : {}, ...overrides }
  return renderToStaticMarkup(<Panel ui={ui} state={state} />)
}

test('nearby vertices are a separate opt-in advisory only on open boundaries', () => {
  const html = markup()
  assert.match(html, /class="intersections".*?<\/section><section [^>]*aria-label="Nearby vertices"/s)
  assert.match(html, /id="scan-near"[^>]*aria-label="Scan for nearby vertices"/)
  assert.match(html, /experimental advisory/i)
  assert.match(html, /intentional/i)
  assert.match(html, /0 &lt; d\/L ≤ 2⁻²⁰/)
  assert.match(html, /shortest positive edge/i)
  assert.match(html, /id="repair"/)
  const closed = { ...model, groups: { ...model.groups, open: [] } }
  assert.doesNotMatch(markup(complete(), { scene: { ...scene, model: closed } }), /scan-near|focus-near/)
})

test('incomplete and mismatched scans never report totals or offer examples', () => {
  const running = markup({ status: 'running' })
  const canceled = markup({ status: 'canceled' })
  const failed = markup({ status: 'failed', message: 'Budget <limit>' })
  assert.match(running, /Scanning…/)
  assert.match(canceled, /Scan canceled/)
  assert.match(failed, /Scan failed.*Budget &lt;limit&gt;/)
  for (const html of [running, markup(undefined, { job: 'other' }), markup(undefined, { saving: true })])
    assert.match(html, /id="scan-near"[^>]*aria-disabled="true"/)
  for (const html of [markup(), running, canceled, failed, markup(complete({}, 'other'))])
    assert.doesNotMatch(html, /\d+ pairs?|focus-near|near-next|Vertex ID/)
  const empty = markup(complete({ pairs: 0, examples: [] }))
  assert.match(empty, /0 pairs/)
  assert.doesNotMatch(empty, /focus-near|near-next|Vertex ID/)
})

test('full decoded coordinates and out-of-range measurements do not collapse to zero', () => {
  const single = { ...examples[0], scale: null, ratio: null }
  const html = markup(complete({ pairs: 1, examples: [single] }))
  assert.match(html, /1 pair · 5 boundary vertices/)
  assert.match(html, /Vertex ID 0.*?X 1<.*?Vertex ID 3.*?X 1\.0000000298023224<.*?Y 0.*?Z 0/s)
  assert.match(html, /Distance.*?2\.9802322387695312e-8.*?Scale.*?unavailable.*?Ratio.*?unavailable/is)
  assert.match(html, /id="focus-near"/)
  assert.doesNotMatch(html, /near-next|near-prev|clear-near|NaN|Infinity/)
})

test('selection uses the example order and leaves intersection review intact', () => {
  const near = { index: 1, ids: examples[1].ids }
  const selection = { ...scene.selection, kind: null, near }
  const result: ScanResult = {
    document: model.id,
    pairs: 1,
    faces: 2,
    examples: [[0, 1]],
    drawable: [[0, 1]],
  }
  const html = markup(complete(), {
    scene: { ...scene, selection },
    scans: { source: { status: 'complete', result } },
  })
  assert.match(html, /2 pairs · 5 boundary vertices/)
  assert.match(html, /role="status"[^>]*>Example 2 of 2 · Selected/)
  assert.match(html, /Vertex ID 0.*?Vertex ID 4.*?Z 9\.5367431640625e-7/s)
  assert.match(html, /id="near-prev" aria-label="Previous nearby pair"/)
  assert.match(html, /id="near-next" aria-label="Next nearby pair"/)
  assert.match(html, /id="clear-near"/)
  assert.match(html, /id="focus-pair"/)
  assert.match(html, /id="issue-open"/)
  assert.doesNotMatch(html, /Selected location|Edge checks passed|Vertex ID 3/)
})

test('the example cap limits navigation without reducing the pair total', () => {
  const capped = Array.from({ length: 100 }, (_, i): NearPair => ({ ...examples[0], ids: [0, i + 3] }))
  const near = { index: 99, ids: capped[99].ids }
  const html = markup(complete({ boundary_vertices: 104, pairs: 101, examples: capped }), {
    scene: { ...scene, selection: { ...scene.selection, kind: null, near } },
  })
  assert.match(html, /101 pairs · 104 boundary vertices/)
  assert.match(html, /First 100 of 101 pairs/)
  assert.match(html, /Example 100 of 100 · Selected/)
  assert.match(html, /Vertex ID 102/)
})

test('comparison shows only the displayed document and keeps Save available', () => {
  const candidate = { ...model, id: 'candidate' }
  const preview = { original: scene, candidate, before: scene.selection, after: scene.selection }
  const near = { source: complete(), candidate: complete({ pairs: 0, examples: [] }, candidate.id) }
  const before = markup(undefined, { preview, near })
  const after = markup(undefined, { preview, near, scene: { ...scene, model: candidate } })
  assert.match(before, /2 pairs · 5 boundary vertices/)
  assert.match(before, /id="focus-near"/)
  assert.match(after, /0 pairs · 5 boundary vertices/)
  assert.doesNotMatch(after, /focus-near|Vertex ID/)
  for (const html of [before, after]) assert.match(html, /id="save"(?![^>]*disabled)/)
})
