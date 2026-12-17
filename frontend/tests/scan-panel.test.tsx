import assert from 'node:assert/strict'
import test from 'node:test'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Inspector, type ScanResult, type State } from '../src/inspector'
import { fit, initialSelection, prepare, type Scene } from '../src/mesh'
import { Panel } from '../src/Panel'

function scene(id: string, valid: boolean): Scene {
  const model = prepare({
    id,
    name: id + '.stl',
    mesh: {
      points: [[0, 0, 0], [1, 0, 0], [0, 1, 0]],
      count: 102,
      binary: true,
      component_ids: Array(102).fill(0),
      faces: Array.from({ length: 102 }, () => ({ ids: [0, 1, 2], normal: [0, 0, 1] })),
      groups: {
        multi: [],
        open: valid ? [] : [{ ids: [0, 1] }],
        winding: [],
        duplicate: [],
        flat: [],
        contact: [],
      },
      assessment: { edge_valid: valid },
    },
  })
  return { model, selection: initialSelection(model), camera: fit(model), overlay: true, xray: false }
}

const source = scene('source', false)
const repaired = scene('repaired', true)
const ui = new Inspector(() => {
  throw Error('Unexpected bridge call')
})
const crossing: ScanResult = {
  document: 'source',
  pairs: 1,
  faces: 2,
  examples: [[1, 3]],
  drawable: [[1, 3]],
}

function markup(scans: State['scans'], overrides: Partial<State> = {}) {
  const state = { ...ui.snapshot(), scene: source, scans, ...overrides }
  return renderToStaticMarkup(<Panel ui={ui} state={state} />)
}

test('only a completed scan reports totals and allows pair focus', () => {
  const idle = markup({})
  const running = markup({ source: { status: 'running' } }, { job: 'scan' })
  const canceled = markup({ source: { status: 'canceled' } })
  const failed = markup({ source: { status: 'failed', message: 'Invalid <mesh>' } })
  assert.match(idle, /Not scanned/)
  assert.match(idle, /aria-label="Scan for self-intersections"/)
  assert.match(running, /Scanning…/)
  assert.match(running, /id="scan"[^>]*aria-disabled="true"/)
  assert.match(canceled, /Scan canceled/)
  assert.match(failed, /Scan failed.*Invalid &lt;mesh&gt;/)
  for (const html of [idle, running, canceled, failed]) {
    assert.match(html, /id="scan"/)
    assert.doesNotMatch(html, /0 pairs|0 faces|focus-pair/)
  }
})

test('comparison displays the active document scan and keeps Save available', () => {
  const preview = {
    original: source, candidate: repaired.model, before: source.selection, after: repaired.selection,
  }
  const scans: State['scans'] = {
    source: { status: 'complete', result: crossing },
    repaired: {
      status: 'complete',
      result: { document: 'repaired', pairs: 0, faces: 0, examples: [], drawable: [] },
    },
  }
  const before = markup(scans, { preview })
  assert.match(before, /1 pair · 2 faces/)
  assert.match(before, /STL records 1 and 3 \(zero-based\)/)
  assert.match(before, /id="focus-pair"/)
  assert.doesNotMatch(before, /Next pair|Previous pair|0 pairs/)
  const after = markup(scans, { preview, scene: repaired })
  assert.match(after, /0 pairs · 0 faces/)
  assert.doesNotMatch(after, /focus-pair|STL records/)
  for (const html of [before, after]) {
    assert.match(html, /id="scan"/)
    assert.match(html, /id="save"(?![^>]*disabled)/)
  }
})

test('pair focus announces the selected example without claiming an edge pass', () => {
  const examples = Array.from({ length: 100 }, (_, i): [number, number] => [0, i + 1])
  const result = { document: 'source', pairs: 101, faces: 102, examples, drawable: examples }
  const intersection = { index: 99, drawable: examples[99] }
  const selection = { ...source.selection, kind: null, intersection }
  const html = markup({ source: { status: 'complete', result } }, { scene: { ...source, selection } })
  assert.match(html, /101 pairs · 102 faces/)
  assert.match(html, /First 100 of 101 pairs/)
  assert.match(html, /STL records 0 and 100/)
  assert.match(html, /aria-label="Previous pair"/)
  assert.match(html, /aria-label="Next pair"/)
  assert.match(html, /Back to checks/)
  assert.match(html, /id="focus-pair"/)
  assert.match(html, /role="status"[^>]*>Example 100 of 100 · Selected/)
  assert.match(html, /id="issue-open"/)
  assert.doesNotMatch(html, /Edge checks passed|Selected location/)
})

test('ordinary checks and the completed scan remain available together after leaving pair focus', () => {
  const html = markup({ source: { status: 'complete', result: crossing } })
  assert.match(html, /id="issue-open"[^>]*aria-pressed="true"/)
  assert.match(html, /Selected location/)
  assert.match(html, /id="focus-pair"/)
  assert.match(html, /1 pair · 2 faces/)
  assert.doesNotMatch(html, /Back to checks|Edge checks passed/)
})
