import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, type ScanResult, type ScanState, type ShellOrientation } from '../src/inspector'
import { fit, initialSelection, prepare, type Scene } from '../src/mesh'
import { Panel } from '../src/Panel'

const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})
const model = prepare({
  id: 'source',
  name: 'two.stl',
  mesh: {
    points: [[0, 0, 0], [1, 0, 0], [0, 1, 0], [0, 0, 1]],
    count: 8,
    binary: true,
    component_ids: [0, 0, 0, 0, 1, 1, 1, 1],
    faces: Array.from({ length: 8 }, () => ({ ids: [0, 1, 2], normal: [0, 0, 0] })),
    groups: { multi: [], open: [], winding: [], duplicate: [], flat: [], contact: [] },
    assessment: { edge_valid: true },
  },
})
const plain: ScanResult = { document: model.id, pairs: 0, faces: 0, examples: [], drawable: [] }
const shells: ShellOrientation[] = [
  { status: 'outward', reason: 'The shell has positive signed volume.', records: [0, 1, 2, 3] },
  { status: 'likely_inverted', reason: 'The shell has negative signed volume.', records: [4, 5, 6, 7] },
]
const complete: ScanState = { status: 'complete', result: { ...plain, shells } }

function markup(scan?: ScanState, selection = initialSelection(model)) {
  const scene: Scene = { model, selection, camera: fit(model), overlay: true, xray: false }
  const scans = { other: complete, ...(scan && { source: scan }) }
  return renderToStaticMarkup(<Panel ui={ui} state={{ ...ui.snapshot(), scene, scans }} />)
}

test('orientation is opt-in and only the displayed, completed scan can supply verdicts', () => {
  const idle = markup()
  assert.match(idle, /<input[^>]*id="independent-solids"/)
  assert.doesNotMatch(idle, /checked=/)
  assert.match(idle, /Treat shells as independent solids/)
  const running = markup({ status: 'running' })
  assert.match(running, /id="independent-solids"[^>]*disabled/)
  for (const html of [
    idle,
    running,
    markup({ status: 'canceled' }),
    markup({ status: 'failed', message: 'Scan interrupted' }),
    markup({ status: 'complete', result: { ...plain, document: 'other', shells } }),
    markup({ status: 'complete', result: plain }),
  ]) {
    assert.doesNotMatch(html, /focus-shell|Likely inverted|Outward|Indeterminate|No shells/)
  }
})

test('a likely inversion is shown first without claiming that it is selected', () => {
  const html = markup(complete)
  assert.match(html, /Shell 2 of 2/)
  assert.match(html, /Likely inverted/)
  assert.match(html, /negative signed volume/i)
  assert.match(html, /4 faces/)
  assert.match(html, /id="focus-shell"/)
  assert.match(html, /aria-label="Previous shell"/)
  assert.match(html, /aria-label="Next shell"/)
  assert.doesNotMatch(html, /· Selected|Back to checks/)
})

test('shell focus announces the selected shell, verdict and route back to checks', () => {
  const html = markup(complete, {
    ...initialSelection(model),
    shell: { index: 0, drawable: shells[0].records },
  })
  assert.match(html, /role="status" aria-atomic="true">Shell 1 of 2 · Selected/)
  assert.match(html, /Outward/)
  assert.match(html, /positive signed volume/i)
  assert.match(html, /Focus likely inversion/)
  assert.match(html, /Back to checks/)
  assert.doesNotMatch(html, /role="status">Edge checks passed\./)
})

test('a single indeterminate shell explains why, and an empty result offers no focus', () => {
  const shell: ShellOrientation = {
    ...shells[0],
    status: 'indeterminate',
    reason: 'The shell is nested with another component.',
  }
  const html = markup({ status: 'complete', result: { ...plain, shells: [shell] } })
  assert.match(html, /Indeterminate/)
  assert.match(html, /The shell is nested with another component\./)
  assert.match(html, /id="focus-shell"/)
  assert.doesNotMatch(html, /Next shell|Previous shell|Likely inverted/)
  const empty = markup({ status: 'complete', result: { ...plain, shells: [] } })
  assert.match(empty, /No shells/)
  assert.doesNotMatch(empty, /focus-shell|Likely inverted|Outward|Indeterminate/)
})

test('pair focus remains available alongside shell results and is announced separately', () => {
  const result: ScanResult = {
    document: model.id,
    pairs: 1,
    faces: 2,
    examples: [[0, 4]],
    drawable: [[0, 4]],
    shells: shells.map(({ records }) => ({ status: 'indeterminate', reason: 'Shells touch.', records })),
  }
  const html = markup(
    { status: 'complete', result },
    { ...initialSelection(model), intersection: { index: 0, drawable: result.drawable[0] } }
  )
  assert.match(html, /Example 1 of 1 · Selected/)
  assert.match(html, /id="focus-pair"/)
  assert.match(html, /id="focus-shell"/)
  assert.match(html, /Shell 1 of 2 · 4 faces/)
  assert.equal(html.match(/Back to checks/g)?.length, 1)
})
