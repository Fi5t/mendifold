import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, type Refusal, type State } from '../src/inspector'
import { fit, initialSelection, prepare } from '../src/mesh'
import { Panel } from '../src/Panel'

const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})

function tetrahedron(closed: boolean) {
  const triangles = [
    [0, 1, 2],
    [1, 3, 2],
    [3, 0, 2],
  ]
  if (closed) triangles.push([0, 3, 1])
  const model = prepare({
    id: closed ? 'candidate' : 'source',
    name: 'tetrahedron.stl',
    mesh: {
      points: [
        [0, 0, 0],
        [1, 0, 0],
        [0, 0, 1],
        [0, 1, 0],
      ],
      count: triangles.length,
      binary: true,
      component_ids: triangles.map(() => 0),
      faces: triangles.map((ids) => ({ ids, normal: [0, 0, 0] })),
      groups: {
        multi: [],
        winding: [],
        duplicate: [],
        flat: [],
        contact: [],
        open: closed ? [] : [{ ids: [0, 1] }, { ids: [1, 3] }, { ids: [3, 0] }],
      },
      assessment: { edge_valid: closed },
    },
  })
  return { model, selection: initialSelection(model), camera: fit(model), overlay: true, xray: false }
}

const original = tetrahedron(false)
const repaired = tetrahedron(true)
const preview = {
  original,
  candidate: repaired.model,
  before: original.selection,
  after: repaired.selection,
  hole: true,
}
const refusal: Refusal = {
  operation: 'orient',
  cause: 'open_boundary',
  explanation: 'An edge is open.',
  action: 'Check the opening.',
  locations: [],
}
const unselected = { ...original, selection: { ...original.selection, kind: null } }

function markup(overrides: Partial<State> = {}) {
  const state = { ...ui.snapshot(), scene: original, ...overrides }
  return renderToStaticMarkup(<Panel ui={ui} state={state} />)
}

test('selection and open-boundary guidance offer one explicit fill beside ordinary repair', () => {
  for (const html of [markup(), markup({ refusal }), markup({ scene: unselected, refusal })]) {
    assert.equal(html.match(/id="preview-hole"/g)?.length, 1)
    assert.match(html, /Output format.*id="repair".*id="preview-hole"/s)
    assert.match(
      html,
      /<button id="preview-hole"[^>]*aria-describedby="hole-warning"[^>]*>Preview fill<\/button>/
    )
    assert.match(html, /id="hole-warning"[^>]*>.*opening may be intentional/i)
    assert.doesNotMatch(html, /id="save"|id="focus-hole"/)
  }
  assert.match(markup({ refusal }), /role="alert".*Preview fill.*one face/s)
  assert.match(markup({ job: 'busy' }), /id="preview-hole"[^>]*aria-disabled="true"/)
})

test('a refusal cannot override eligibility and an unrelated selection does not offer fill', () => {
  const { model } = original
  const incomplete = {
    ...original,
    model: { ...model, groups: { ...model.groups, open: model.groups.open.slice(1) } },
  }
  for (const html of [
    markup({ scene: incomplete, refusal }),
    markup({ scene: repaired, refusal }),
    markup({ scene: unselected }),
    markup({ scene: unselected, refusal: { ...refusal, cause: 'contact' } }),
    markup({ preview: { ...preview, hole: false } }),
  ]) {
    assert.doesNotMatch(html, /preview-hole|focus-hole|hole-warning|face added/i)
  }
})

test('both sides disclose the added face and let users focus it before saving or going back', () => {
  for (const scene of [original, repaired]) {
    const html = markup({ scene, preview })
    assert.match(html, /1 face added/i)
    assert.match(html, /opening may be intentional/i)
    assert.match(html, /id="after".*id="focus-hole".*id="save".*id="cancel"/s)
    assert.match(html, /Save repaired copy.*Back to inspection/s)
    assert.match(html, scene === original ? /Focus opening/ : /Focus added face/)
    assert.doesNotMatch(html, /id="preview-hole"|id="repair"/)
  }
})
