import { useEffect, useMemo, useRef, useState } from 'react'
import { Icon } from './Icon'
import type { Format, Inspector, ShellOrientation, State } from './inspector'
import { checks, holeVertices, kinds, norm, number, passed, plural, vec } from './mesh'
import type { Scene } from './mesh'

type Props = { ui: Inspector; state: State }

function HoleWarning({ filled = false }: { filled?: boolean }) {
  return (
    <p id="hole-warning">
      <Icon name="warning" color="var(--amber)" />
      {filled && <strong>1 face added. </strong>}
      This triangular opening may be intentional.
    </p>
  )
}

function Compare({ ui, state }: Props) {
  const { original, candidate, hole } = state.preview!
  const after = state.scene!.model === candidate
  const beforeCount = original.model.groups.contact.length
  const afterCount = candidate.groups.contact.length
  const trend =
    afterCount > beforeCount ? 'increased' : afterCount < beforeCount ? 'decreased' : 'are unchanged'
  const rows = kinds
    .filter((k) => k === 'contact' || original.model.groups[k].length || candidate.groups[k].length)
    .map((k) => ({
      label: checks[k][0] as string,
      before: original.model.groups[k].length,
      after: candidate.groups[k].length,
    }))
  rows.push({ label: 'Triangles', before: original.model.count, after: candidate.count })
  return (
    <>
      <h1>Repair preview</h1>
      <div className="switch" role="group" aria-label="Displayed mesh">
        <button id="before" aria-pressed={!after} onClick={() => ui.compare(false)}>
          Original
        </button>
        <button
          id="after"
          aria-pressed={after}
          aria-describedby={hole ? 'hole-warning' : undefined}
          onClick={() => ui.compare(true)}
        >
          Repaired
        </button>
      </div>
      {hole && (
        <>
          <HoleWarning filled />
          <button id="focus-hole" onClick={() => ui.focusHole()}>
            <Icon name="target" />
            {after ? 'Focus added face' : 'Focus opening'}
          </button>
        </>
      )}
      <div className="compare">
        {rows.map(({ label, before, after }) => (
          <div key={label} className="row">
            <span>{label}</span>
            <b>
              <span className="sr-only">Original </span>
              {number(before)}
              <span aria-hidden="true">　→　</span>
              <span className="sr-only"> Repaired </span>
              {number(after)}
            </b>
          </div>
        ))}
      </div>
      {after ? (
        <>
          <Passed />
          <p>
            {afterCount
              ? 'Vertex contacts ' + trend + '. Review these points before printing.'
              : 'No vertex contacts remain.'}
          </p>
        </>
      ) : (
        <>
          <b>Original mesh</b>
          <p>Showing problems before repair.</p>
        </>
      )}
      <hr />
    </>
  )
}

function Passed() {
  return (
    <div className="row ok">
      <Icon name="check" />
      <b>Edge checks passed</b>
    </div>
  )
}

function Navigation({
  index,
  total,
  unit,
  pick,
  id,
}: {
  index: number
  total: number
  unit: string
  pick: (i: number) => void
  id?: string
}) {
  if (total <= 1) return null
  return (
    <span className="nav">
      <button
        id={id && id + '-prev'}
        aria-label={'Previous ' + unit}
        onClick={() => pick((index + total - 1) % total)}
      >
        <Icon name="prev" />
      </button>
      <button id={id && id + '-next'} aria-label={'Next ' + unit} onClick={() => pick((index + 1) % total)}>
        <Icon name="next" />
      </button>
    </span>
  )
}

const repairStages: Record<string, string> = {
  cleanup: 'Removing unusable faces',
  fill: 'Filling the opening',
  orient: 'Orienting faces',
  discard: 'Removing small patches',
  split: 'Splitting a shared edge',
  convert: 'Converting the STL',
  verify: 'Verifying the result',
}

function sentence(text: string) {
  const start = text.charAt(0).toUpperCase() + text.slice(1)
  return /[.!?]$/.test(text) ? start : start + '.'
}

function RepairGuidance({ ui, state, offerFill }: Props & { offerFill: boolean }) {
  const { operation, cause, explanation, action, locations } = state.refusal!
  const selected = state.scene!.selection.guidance
  const index = selected?.index ?? 0
  const location = locations[index]

  const detail = location && (
    <>
      Location {number(index + 1)} of {number(locations.length)}
      {selected && ' · Selected'}
      <p>
        {location.kind === 'region' ? 'Approximate source region' : 'Source ' + location.kind}
        {' · STL record '}
        {number(location.record)} (zero-based)
      </p>
    </>
  )
  return (
    <section id="repair-guidance" aria-labelledby="guidance-heading">
      <div className="row">
        <h2 id="guidance-heading">
          <Icon name="error" color="var(--red)" />
          Repair refused
        </h2>
        <button
          id="dismiss-guidance"
          className="flat"
          aria-label="Dismiss guidance"
          onClick={(event) => {
            const restoreFocus = event.currentTarget === document.activeElement
            ui.dismiss()
            if (restoreFocus) document.getElementById('repair')?.focus()
          }}
        >
          Dismiss
        </button>
      </div>
      <div role="alert">
        <b>{repairStages[operation] ?? operation}</b>
        <p>{sentence(explanation)}</p>
        <p>
          {offerFill && cause === 'open_boundary'
            ? 'If this opening is unintended, choose Preview fill to see whether one face can close it.'
            : sentence(action)}
        </p>
      </div>
      {location && (
        <div id="guidance-detail">
          <div className="row">
            <button id="focus-guidance" onClick={() => ui.focusGuidance(index)}>
              <Icon name="target" />
              Focus location
            </button>
            <Navigation
              id="guidance"
              index={index}
              total={locations.length}
              unit="location"
              pick={(i) => ui.focusGuidance(i)}
            />
          </div>
          {!selected && detail}
          <div role="status" aria-atomic="true">
            {selected && detail}
          </div>
          {location.points.map((point, i) => (
            <div className="coords" key={i}>
              {point.map((x, axis) => (
                <span key={axis}>{'XYZ'[axis] + ' ' + x}</span>
              ))}
            </div>
          ))}
        </div>
      )}
    </section>
  )
}

function ShellBrowser({ ui, scene }: { ui: Inspector; scene: Scene }) {
  const { components } = scene.model
  const index = scene.selection.component
  const total = components.length
  const next = useRef<HTMLButtonElement>(null)
  let status: string
  if (!total) status = '0 shells · No drawable faces'
  else if (index === undefined) status = total === 1 ? '1 shell' : 'All ' + plural(total, 'shell')
  else {
    const faces = plural(components[index].length, 'face')
    status = `Shell ${number(index + 1)} of ${number(total)} · ${faces}`
  }
  return (
    <section id="shell-browser" aria-label="Shells">
      <div className="row">
        <h2>Shells</h2>
        <p id="component-detail" role="status" aria-atomic="true">
          {status}
        </p>
      </div>
      <div className="row">
        <span
          className="nav"
          onKeyDown={(event) => {
            if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
            if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
            event.preventDefault()
            ui.stepComponent(event.key === 'ArrowLeft' ? -1 : 1)
          }}
        >
          <button
            id="component-prev"
            aria-label="Previous component"
            aria-describedby="component-detail"
            disabled={!total}
            onClick={() => ui.stepComponent(-1)}
          >
            <Icon name="prev" />
          </button>
          <button
            id="component-next"
            aria-label="Next component"
            aria-describedby="component-detail"
            ref={next}
            disabled={!total}
            onClick={() => ui.stepComponent(1)}
          >
            <Icon name="next" />
          </button>
        </span>
        <button
          id="component-focus"
          aria-label="Focus component"
          aria-describedby="component-detail"
          disabled={index === undefined}
          onClick={() => ui.focusComponent()}
        >
          <Icon name="target" />
          Focus
        </button>
        <button
          id="show-all"
          disabled={index === undefined}
          onClick={() => {
            ui.showAll()
            next.current?.focus()
          }}
        >
          Show all
        </button>
      </div>
    </section>
  )
}

function Location({ ui, scene }: { ui: Inspector; scene: Scene }) {
  const {
    model,
    selection: { kind, area, edge },
  } = scene
  if (!kind) return null
  const boxes = model.areas[kind],
    box = boxes[area],
    count = box.list.length
  const unit = checks[kind][2],
    title = unit === 'vertex' ? 'Vertex' : 'Area'
  const uses = box.list[0].uses
  const item = box.list[edge ?? 0]
  const [a, b] = item.ids.map((id) => model.points[id])
  return (
    <section aria-label="Selected location">
      <hr />
      <div className="row">
        <h2 aria-live="polite">
          {title} {number(area + 1)} <span className="muted">of {number(boxes.length)}</span>
        </h2>
        <Navigation
          index={area}
          total={boxes.length}
          unit={title.toLowerCase()}
          pick={(i) => ui.select(kind, i)}
        />
      </div>
      <div id="loc">
        {unit !== 'vertex' && plural(count, unit)}
        {kind === 'multi' &&
          uses &&
          box.list.every((e) => e.uses === uses) &&
          ' · ' + plural(uses, 'triangle') + ' per edge'}
        <div className="coords">{box.mid.map((x, i) => 'XYZ'[i] + ' ' + x.toFixed(3)).join('　')}</div>
      </div>
      <button id="locate" onClick={() => ui.focus()}>
        <Icon name="target" />
        Focus {title.toLowerCase()}
      </button>
      {unit !== 'vertex' && (
        <details open={edge !== null}>
          <summary
            onClick={(e) => {
              e.preventDefault()
              ui.pick(edge === null ? 0 : null)
            }}
          >
            Inspect individual {unit}s
          </summary>
          {edge !== null && (
            <>
              <div className="row item">
                <span aria-live="polite">
                  {unit === 'edge' ? 'Edge ' : 'Face '}
                  {number(edge + 1)} of {number(count)}
                </span>
                <Navigation index={edge} total={count} unit={unit} pick={(i) => ui.pick(i, true)} />
              </div>
              {unit === 'edge' && (
                <p id="length" aria-live="polite">
                  {norm(vec(a, b)).toPrecision(4)} mm
                  {item.uses !== undefined && ' · ' + plural(item.uses, 'triangle')}
                </p>
              )}
              <button id="focusEdge" className="flat" onClick={() => ui.pick(edge, true)}>
                <Icon name="target" />
                Focus {unit}
              </button>
            </>
          )}
        </details>
      )}
    </section>
  )
}

function AllChecks({ scene }: { scene: Scene }) {
  const { groups, assessment } = scene.model
  return (
    <details>
      <summary>All checks</summary>
      {kinds.map((k) => (
        <p key={k}>
          {checks[k][0]}　{number(groups[k].length)}
        </p>
      ))}
      {assessment.stored_normal_mismatches !== undefined && (
        <p>Stored normal mismatches　{number(assessment.stored_normal_mismatches)}</p>
      )}
      {assessment.edge_connected_components !== undefined && (
        <p>Edge-connected components　{number(assessment.edge_connected_components)}</p>
      )}
      <p>
        Vertices match by exact coordinates. Areas group defects that share vertices. X-ray shows hidden
        locations with dashed outlines.
      </p>
      <p>Edge checks cannot rule out self-intersections or global orientation problems.</p>
    </details>
  )
}

const verdicts = {
  outward: 'Outward',
  likely_inverted: 'Likely inverted',
  indeterminate: 'Indeterminate',
}

function Orientation({
  ui,
  shells,
  selected,
}: {
  ui: Inspector
  shells: ShellOrientation[]
  selected?: number
}) {
  const focusButton = useRef<HTMLButtonElement>(null)
  const inverted = useMemo(
    () => shells.flatMap((shell, i) => (shell.status === 'likely_inverted' ? [i] : [])),
    [shells]
  )
  const index = selected ?? inverted[0] ?? 0
  const shell = shells[index]
  if (!shell) return <p>No shells to inspect.</p>
  const jump = inverted.length > 1 || (inverted.length === 1 && index !== inverted[0])
  return (
    <section className="orientation" aria-label="Shell orientation">
      <h2>
        Shell orientation <span className="muted">· Independent solids</span>
      </h2>
      <p id="shell-detail" role="status" aria-atomic="true">
        Shell {number(index + 1)} of {number(shells.length)}
        {selected !== undefined && ' · Selected'} · {plural(shell.records.length, 'face')}
        <br />
        {shell.status === 'likely_inverted' && <Icon name="warning" color="var(--amber)" />}
        <b>{verdicts[shell.status]}</b> · {shell.reason}
      </p>
      <div className="row">
        <button
          id="focus-shell"
          ref={focusButton}
          aria-describedby="shell-detail"
          onClick={() => ui.focusShell(index)}
        >
          <Icon name="target" />
          Focus shell
        </button>
        <Navigation index={index} total={shells.length} unit="shell" pick={(i) => ui.focusShell(i)} />
      </div>
      {jump && (
        <button
          className="flat"
          onClick={() => {
            ui.focusShell(inverted.find((i) => i > index) ?? inverted[0])
            if (inverted.length === 1) focusButton.current?.focus()
          }}
        >
          <Icon name="warning" color="var(--amber)" />
          {inverted.length === 1
            ? 'Focus likely inversion'
            : 'Next likely inversion (' + number(inverted.length) + ')'}
        </button>
      )}
      {selected !== undefined && (
        <button
          className="flat"
          onClick={() => {
            ui.clearShell()
            focusButton.current?.focus({ preventScroll: true })
          }}
        >
          Back to checks
        </button>
      )}
    </section>
  )
}

function Intersections({ ui, state }: Props) {
  const { model, selection } = state.scene!
  const [optedIn, setOptedIn] = useState<{ original?: string; candidate?: string }>({})
  const side = model === state.preview?.candidate ? 'candidate' : 'original'
  const independent = optedIn[side] === model.id
  const scan = state.scans[model.id]
  const result = scan?.status === 'complete' && scan.result.document === model.id ? scan.result : null
  const busy = !!state.job || state.saving || scan?.status === 'running'
  const focused = selection.intersection
  const index = focused?.index ?? 0
  const pair = result?.examples[index]
  const focusButton = useRef<HTMLButtonElement>(null)
  let status = 'Not scanned'
  if (scan?.status === 'running') status = 'Scanning…'
  if (scan?.status === 'canceled') status = 'Scan canceled'
  if (scan?.status === 'failed') status = 'Scan failed. ' + scan.message
  if (result) status = plural(result.pairs, 'pair') + ' · ' + plural(result.faces, 'face')

  return (
    <section className="intersections" aria-label="Self-intersections and shell orientation">
      <label className="scan-option">
        <input
          type="checkbox"
          id="independent-solids"
          disabled={busy}
          checked={independent}
          onChange={(e) => setOptedIn({ ...optedIn, [side]: e.target.checked ? model.id : undefined })}
          aria-describedby="orientation-hint"
        />
        Treat shells as independent solids
      </label>
      <span className="sr-only" id="orientation-hint">
        Include shell orientation in the next scan.
      </span>
      <div className="row">
        <div>
          <b>Self-intersections</b>
          <p role="status" aria-atomic="true">
            <span className="sr-only">Self-intersections. </span>
            {scan?.status === 'failed' || result?.pairs ? <Icon name="error" color="var(--red)" /> : null}
            {status}
            {result?.shells && (
              <span className="sr-only"> Shell orientation. {plural(result.shells.length, 'shell')}.</span>
            )}
          </p>
        </div>
        <button
          id="scan"
          aria-label={
            (result ? 'Scan again' : 'Scan') +
            ' for self-intersections' +
            (independent ? ' and shell orientation' : '')
          }
          aria-disabled={busy}
          onClick={() => {
            if (busy) return
            if (independent) ui.scan(true)
            else ui.scan()
          }}
        >
          {result ? 'Scan again' : 'Scan'}
        </button>
      </div>
      {result && pair && (
        <>
          {result.pairs > result.examples.length && (
            <p>
              First {number(result.examples.length)} of {number(result.pairs)} pairs available for review.
            </p>
          )}
          <p role="status" aria-atomic="true">
            Example {number(index + 1)} of {number(result.examples.length)}
            {focused && ' · Selected'}
            <br />
            STL records {number(pair[0])} and {number(pair[1])} (zero-based)
          </p>
          <div className="row">
            <button id="focus-pair" ref={focusButton} onClick={() => ui.focusPair(index)}>
              <Icon name="target" />
              Focus pair
            </button>
            <Navigation
              index={index}
              total={result.examples.length}
              unit="pair"
              pick={(i) => ui.focusPair(i)}
            />
          </div>
          {focused && (
            <button
              className="flat"
              onClick={() => {
                ui.clearPair()
                focusButton.current?.focus({ preventScroll: true })
              }}
            >
              Back to checks
            </button>
          )}
        </>
      )}
      {result?.shells && <Orientation ui={ui} shells={result.shells} selected={selection.shell?.index} />}
    </section>
  )
}

function NearbyVertices({ ui, state }: Props) {
  const { model, selection } = state.scene!
  const scan = state.near?.[model.id]
  const result =
    scan?.status === 'complete' && scan.result.document === model.id ? scan.result.near_vertices : null
  const busy = !!state.job || state.saving || scan?.status === 'running'
  const index = selection.near?.index ?? 0
  const pair = result?.examples[index]
  const focusButton = useRef<HTMLButtonElement>(null)
  let status = 'Not scanned'
  if (scan?.status === 'running') status = 'Scanning…'
  if (scan?.status === 'canceled') status = 'Scan canceled · Incomplete'
  if (scan?.status === 'failed') status = 'Scan failed. ' + scan.message
  if (result) {
    const count = result.boundary_vertices
    const vertices = count === 1 ? '1 boundary vertex' : number(count) + ' boundary vertices'
    status = plural(result.pairs, 'pair') + ' · ' + vertices
  }

  return (
    <section className="nearby" aria-label="Nearby vertices">
      <div className="row">
        <div>
          <h2>Nearby vertices</h2>
          <p>Experimental advisory</p>
        </div>
        <button
          id="scan-near"
          aria-label={(result ? 'Scan again' : 'Scan') + ' for nearby vertices'}
          aria-describedby="near-hint"
          aria-disabled={busy}
          onClick={() => {
            if (!busy) ui.scanNear()
          }}
        >
          {result ? 'Scan again' : 'Scan'}
        </button>
      </div>
      <p id="near-hint">
        Gaps may be intentional. The scan shows nonadjacent boundary vertices where{' '}
        <span aria-hidden="true">0 &lt; d/L ≤ 2⁻²⁰</span>
        <span className="sr-only">
          d divided by L is positive and at most two to the power of minus twenty
        </span>
        . Here d is the gap in model units and L is the shortest positive edge length at either vertex.
      </p>
      <p role="status" aria-atomic="true">
        <span className="sr-only">Nearby vertices. </span>
        {status}
        {result && result.pairs > result.examples.length && (
          <> · First {number(result.examples.length)} of {number(result.pairs)} pairs available for review.</>
        )}
      </p>
      {result && pair && (
        <>
          <div id="near-detail" role="status" aria-atomic="true">
            Example {number(index + 1)} of {number(result.examples.length)}
            {selection.near && ' · Selected'}
            <p>
              Distance d {pair.distance ?? 'unavailable'}
              <br />
              Scale L {pair.scale ?? 'unavailable'}
              <br />
              Ratio d/L {pair.ratio ?? 'unavailable'}
            </p>
            {pair.points.map((point, i) => (
              <div className="coords" key={pair.ids[i]}>
                <b>Vertex ID {pair.ids[i]}</b>
                {point.map((x, axis) => (
                  <span key={axis}>{'XYZ'[axis] + ' ' + x}</span>
                ))}
              </div>
            ))}
          </div>
          <div className="row">
            <button
              id="focus-near"
              ref={focusButton}
              aria-describedby="near-detail"
              onClick={() => ui.focusNear(index)}
            >
              <Icon name="target" />
              Focus nearby pair
            </button>
            <Navigation
              id="near"
              index={index}
              total={result.examples.length}
              unit="nearby pair"
              pick={(i) => ui.focusNear(i)}
            />
          </div>
          {selection.near && (
            <button
              id="clear-near"
              className="flat"
              onClick={() => {
                ui.clearPair()
                focusButton.current?.focus()
              }}
            >
              Back to checks
            </button>
          )}
        </>
      )}
    </section>
  )
}

export function Panel({ ui, state }: Props) {
  const { scene, preview, job, saving, refusal } = state
  const [format, setFormat] = useState<Format>('')
  const pane = useRef<HTMLDivElement>(null)
  const previous = useRef(preview)
  const id = scene?.model.id
  useEffect(() => {
    if (pane.current) pane.current.scrollTop = 0
    if (!!previous.current !== !!preview) {
      const target = preview ? 'after' : previous.current?.hole ? 'preview-hole' : 'repair'
      const button = document.getElementById(target) ?? document.getElementById('repair')
      button?.focus({ preventScroll: true })
    }
    previous.current = preview
  }, [id, preview, refusal])
  if (!scene) return null
  const {
    model,
    selection: { kind, area },
  } = scene
  const busy = !!job || saving
  const offerFill =
    !preview && (kind === 'open' || refusal?.cause === 'open_boundary') && holeVertices(model) !== null
  return (
    <aside aria-label="Inspector">
      <div id="pane" ref={pane}>
        {preview ? (
          <Compare ui={ui} state={state} />
        ) : (
          <>
            <h1>Problems</h1>
            {refusal && <RepairGuidance ui={ui} state={state} offerFill={offerFill} />}
            {passed(model) && (
              <div className="passed">
                <Passed />
                <p>Edge checks do not verify shell orientation.</p>
              </div>
            )}
          </>
        )}
        {kinds.map((k) => {
          const count = model.groups[k].length
          if (!count) return null
          return (
            <button
              key={k}
              id={'issue-' + k}
              className="issue"
              aria-pressed={kind === k}
              onClick={() => ui.select(k, 0)}
            >
              {k === 'contact' ? (
                <Icon name="warning" color="var(--amber)" />
              ) : (
                <Icon name="error" color="var(--red)" />
              )}
              <span>{checks[k][0]}</span>
              <b>{number(count)}</b>
              <small>{checks[k][1]}</small>
            </button>
          )
        })}
        <ShellBrowser ui={ui} scene={scene} />
        <Intersections ui={ui} state={state} />
        {model.groups.open.length > 0 && <NearbyVertices ui={ui} state={state} />}
        <Location ui={ui} scene={scene} />
        {!preview && <AllChecks scene={scene} />}
        <div className="sr-only" role="status">
          {preview ? (model === preview.candidate ? 'Repaired. ' : 'Original. ') : ''}
          {kind
            ? checks[kind][0] +
              ', ' +
              number(model.groups[kind].length) +
              '. ' +
              (kind === 'contact' ? 'Vertex ' : 'Area ') +
              number(area + 1) +
              ' of ' +
              number(model.areas[kind].length)
            : !refusal &&
              !scene.selection.intersection &&
              !scene.selection.near &&
              !scene.selection.shell &&
              passed(model) &&
              'Edge checks passed.'}
        </div>
      </div>
      <div id="actions">
        {preview ? (
          <>
            <button
              id="save"
              className="primary"
              aria-describedby={preview.hole ? 'hole-warning' : undefined}
              disabled={busy}
              onClick={() => ui.save()}
            >
              <Icon name="save" />
              {saving ? 'Saving…' : 'Save repaired copy'}
            </button>
            <button id="cancel" className="flat" disabled={busy} onClick={() => ui.back()}>
              Back to inspection
            </button>
          </>
        ) : (
          <>
            <label className="format">
              Output format
              <select disabled={busy} value={format} onChange={(e) => setFormat(e.target.value as Format)}>
                <option value="">Same as input</option>
                <option value="binary">Binary STL</option>
                <option value="ascii">ASCII STL</option>
              </select>
            </label>
            <div className="row preview-actions">
              <button
                id="repair"
                className="primary"
                aria-disabled={busy}
                onClick={() => {
                  if (!busy) ui.preview(format)
                }}
              >
                <Icon name="tool" />
                Preview repair
              </button>
              {offerFill && (
                <button
                  id="preview-hole"
                  aria-describedby="hole-warning"
                  aria-disabled={busy}
                  onClick={() => {
                    if (!busy) ui.previewHole(format)
                  }}
                >
                  Preview fill
                </button>
              )}
            </div>
            {offerFill && <HoleWarning />}
            <p>Original file stays unchanged.</p>
          </>
        )}
      </div>
    </aside>
  )
}

export function Stats({ scene }: { scene: Scene }) {
  const { model } = scene
  return (
    <footer id="stats">
      <Icon name="cube" />
      {model.size.map((x) => x.toFixed(3)).join(' × ')} mm (assumed)
      <span className="divider" />
      {plural(model.count, 'triangle')}
      <span className="divider" />
      {model.binary ? 'Binary' : 'ASCII'} STL
    </footer>
  )
}
