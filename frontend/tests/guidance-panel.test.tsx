import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, type Refusal } from '../src/inspector'
import { fit, initialSelection, prepare } from '../src/mesh'
import { Panel } from '../src/Panel'

const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})
const points = [
  [1, 0, 0],
  [1.0000000001, -2.123456789012345, 1e-14],
  [0, 1, 0],
  [1.0000000001, 0, 0],
  [0, 2, 3],
  [0, 1, 4],
]
const model = prepare({
  id: 'source',
  name: 'source.stl',
  mesh: {
    points,
    count: 2,
    binary: false,
    component_ids: [0, 1],
    faces: [[0, 1, 2], [3, 4, 5]].map((ids) => ({ ids, normal: [0, 0, 1] })),
    groups: { multi: [], open: [{ ids: [1, 2] }], winding: [], duplicate: [], flat: [], contact: [] },
    assessment: { edge_valid: false },
  },
})
const conversion: Refusal = {
  operation: 'convert',
  cause: 'vertex_merge',
  explanation: 'Distinct points in <source> would merge.',
  action: 'Keep ASCII precision.',
  locations: [
    { kind: 'point', record: 0, points: [points[0]] },
    { kind: 'point', record: 1, points: [points[3]] },
  ],
}

function markup(refusal: Refusal, index?: number, source = model) {
  const scene = {
    model: source,
    camera: fit(source),
    overlay: true,
    xray: false,
    selection: index === undefined
      ? initialSelection(source)
      : { kind: null, area: 0, edge: null, guidance: { index, location: refusal.locations[index] } },
  }
  const state = { ...ui.snapshot(), scene, refusal }
  return renderToStaticMarkup(<Panel ui={ui} state={state} />)
}

test('text-only refusal keeps inspection and retry available without borrowing the selected issue', () => {
  const html = markup({ ...conversion, locations: [] })
  assert.match(html, /id="pane".*id="repair-guidance".*id="issue-open"[^>]*aria-pressed="true"/s)
  assert.match(html, /role="alert".*Converting the STL.*Distinct points in &lt;source&gt; would merge.*Keep ASCII precision/s)
  assert.match(html, /id="dismiss-guidance"[^>]*aria-label="Dismiss guidance"/)
  assert.match(html, /id="repair"/)
  assert.doesNotMatch(html, /Focus remaining issue|focus-guidance|guidance-next|guidance-prev|id="save"/)
})

test('a single source edge shows both endpoints at full precision before focus', () => {
  const html = markup({
    operation: 'orient',
    cause: 'open_boundary',
    explanation: 'The edge is open.',
    action: 'Check the opening in the source.',
    locations: [{ kind: 'edge', record: 0, points: points.slice(0, 2) }],
  })
  assert.match(html, /[Ee]dge.*[Rr]ecord 0 \(zero-based\)/s)
  assert.match(html, /X 1\b.*Y 0.*Z 0.*X 1\.0000000001.*Y -2\.123456789012345.*Z 1e-14/s)
  assert.match(html, /<button id="focus-guidance"[^>]*>.*Focus location/s)
  assert.match(html, /id="issue-open"[^>]*aria-pressed="true"/)
  assert.doesNotMatch(html, /guidance-next|guidance-prev|· Selected|[Aa]pproximate|role="status"[^>]*>Location/)
})

test('focused guidance identifies the approximate source region and exposes keyboard navigation', () => {
  const html = markup({
    operation: 'verify',
    cause: 'forbidden_contact',
    explanation: 'The replacement touches another face.',
    action: 'Inspect the source regions.',
    locations: [
      { kind: 'face', record: 0, points: points.slice(0, 3) },
      { kind: 'region', record: 1, points: points.slice(3) },
    ],
  }, 1)
  assert.match(html, /role="status"[^>]*>Location 2 of 2 · Selected/)
  assert.match(html, /[Aa]pproximate.*region.*[Rr]ecord 1.*X 0.*Y 1.*Z 4/s)
  assert.match(html, /<button id="guidance-prev"[^>]*aria-label="Previous location"/)
  assert.match(html, /<button id="guidance-next"[^>]*aria-label="Next location"/)
  assert.doesNotMatch(html, /aria-label="Selected location"|Focus remaining issue/)
})

test('focusing a precision conflict on a valid source does not announce a successful edge check', () => {
  const valid = { ...model, groups: { ...model.groups, open: [] }, assessment: { edge_valid: true } }
  const html = markup(conversion, 1, valid)
  assert.match(html, /Source point.*record 1.*X 1\.0000000001/s)
  assert.doesNotMatch(html, /role="status"[^>]*>Edge checks passed/)
})
