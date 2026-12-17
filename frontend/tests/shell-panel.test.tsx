import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, type State } from '../src/inspector'
import { fit, initialSelection, prepare, type Scene } from '../src/mesh'
import { Panel } from '../src/Panel'

const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})

function scene(id: string, total: 0 | 1 | 2, component?: number): Scene {
  const ids = total ? [[0, 1, 2], [1, 3, 2]] : []
  if (total === 2) ids.push([3, 4, 5])
  const model = prepare({
    id,
    name: id + '.stl',
    mesh: {
      points: [[0, 0, 0], [1, 0, 0], [0, 1, 0], [1, 1, 0], [2, 1, 0], [1, 2, 0]],
      faces: ids.map((ids) => ({ ids, normal: [0, 0, 1] })),
      component_ids: [0, 0, 1].slice(0, ids.length),
      count: ids.length || 1,
      binary: true,
      groups: {
        multi: [], open: [], winding: [], duplicate: [],
        flat: total ? [] : [{ ids: [0, 0, 0] }],
        contact: total === 2 ? [{ ids: [3] }] : [],
      },
      assessment: { edge_valid: false, edge_connected_components: total },
    },
  })
  const selection = { ...initialSelection(model), component }
  return { model, selection, camera: fit(model), overlay: true, xray: false }
}

function markup(scene: Scene, overrides: Partial<State> = {}) {
  const state = { ...ui.snapshot(), scene, ...overrides }
  const html = renderToStaticMarkup(<Panel ui={ui} state={state} />)
  const browser = html.match(/<section [^>]*id="shell-browser".*?<\/section>/s)?.[0]
  assert.ok(browser, 'Shells section available on the displayed mesh')
  return { html, browser }
}

test('before scanning, keyboard navigation is available with no shell preselected', () => {
  const { html, browser } = markup(scene('source', 2))
  assert.match(html, /Not scanned/)
  assert.match(browser, /aria-label="Shells"/)
  assert.match(browser, /All 2 shells/)
  for (const [id, label] of [['prev', 'Previous'], ['next', 'Next']]) {
    const button = browser.match(new RegExp(`<button [^>]*id="component-${id}"[^>]*>`))?.[0]
    assert.ok(button)
    assert.ok(button.includes(`aria-label="${label} component"`))
    assert.match(button, /aria-describedby="component-detail"/)
    assert.doesNotMatch(button, /disabled/)
  }
  assert.match(browser, /id="component-focus"[^>]*disabled/)
  assert.match(browser, /id="show-all"[^>]*disabled/)
})

test('selection announces position and drawable faces while retaining the vertex finding', () => {
  const { html, browser } = markup(scene('source', 2, 0))
  assert.match(browser, /role="status" aria-atomic="true">Shell 1 of 2 · 2 faces/)
  assert.match(browser, /id="component-focus" aria-label="Focus component"/)
  assert.match(browser, /id="show-all"[^>]*>Show all/)
  assert.doesNotMatch(browser, /disabled/)
  assert.match(html, /id="issue-contact"[^>]*aria-pressed="true"/)
  assert.match(markup(scene('source', 2, 1)).browser, /Shell 2 of 2 · 1 face</)
})

test('all-flat input explains zero shells and disables all browser actions', () => {
  const { browser } = markup(scene('flat', 0))
  assert.match(browser, /0 shells · No drawable faces/)
  assert.equal(browser.match(/<button[^>]*disabled/g)?.length, 4)
})

test('comparison uses each side’s selection and keeps a single shell selectable', () => {
  const original = scene('source', 2, 1)
  const repaired = scene('copy', 1)
  const preview = {
    original, candidate: repaired.model, before: original.selection, after: repaired.selection,
  }
  assert.match(markup(original, { preview }).browser, /Shell 2 of 2 · 1 face/)
  const { browser, html } = markup(repaired, { preview })
  assert.match(browser, /1 shell/)
  assert.doesNotMatch(browser, /id="component-next"[^>]*disabled/)
  assert.match(html, /id="save"(?![^>]*disabled)/)
})

test('orientation focus has separate navigation and does not select a browser component', () => {
  const source = scene('source', 2)
  source.selection = { kind: null, area: 0, edge: null, shell: { index: 1, drawable: [2] } }
  const result = {
    document: 'source', pairs: 0, faces: 0, examples: [], drawable: [],
    shells: [[0, 1], [2]].map((records) => ({ records, status: 'indeterminate' as const, reason: 'Open' })),
  }
  const { html, browser } = markup(source, { scans: { source: { status: 'complete', result } } })
  assert.match(html, /Shell 2 of 2 · Selected/)
  assert.match(html, /aria-label="Next shell"/)
  assert.match(browser, /aria-label="Next component"/)
  assert.doesNotMatch(browser, /Next shell|Previous shell|Focus shell|Indeterminate|Selected/)
  assert.match(browser, /id="component-focus"[^>]*disabled/)
})
