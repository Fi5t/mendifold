import {
  bounds,
  faceBounds,
  fit,
  focusAt,
  holeVertices,
  initialSelection,
  norm,
  passed,
  prepare,
  vec,
} from './mesh'
import type { DocumentResult, Kind, Model, Pair, RepairLocation, Scene, Selection } from './mesh'

export type { RepairLocation }

export interface Refusal {
  operation: string
  cause: string
  explanation: string
  action: string
  locations: RepairLocation[]
}

interface PreviewResult {
  source: string
  candidate?: DocumentResult
  refusal?: Refusal
}

// Go preserves STL order, including duplicate faces, and skips only flat records.
function drawableLookup({ count, faces, flat_records: flat = [] }: Model) {
  if (!Array.isArray(flat) || flat.length + faces.length !== count) return null
  const indices = flat.length ? new Int32Array(count) : null
  if (indices) {
    let skipped = 0
    for (let record = 0; record < count; record++) {
      if (record === flat[skipped]) {
        indices[record] = -1
        skipped++
      } else indices[record] = record - skipped
    }
    // The walk consumes every entry only for strictly increasing, in-range IDs.
    if (skipped !== flat.length) return null
  }
  return (record: number) => {
    if (!Number.isSafeInteger(record) || record < 0 || record >= count) return -1
    return indices ? indices[record] : record
  }
}

// A refused candidate has its own face order. Only accept locations that
// identify the exact vertices of the specified original STL record.
function checkedRefusal(refusal: Refusal, model: Model): Refusal {
  const { operation, cause, explanation, action, locations } = refusal
  if (![operation, cause, explanation, action].every((v) => typeof v === 'string' && v.trim()))
    throw Error('Repair stopped without a complete explanation. Check the original file.')
  if (Array.isArray(locations) && !locations.length) return refusal
  const drawable = drawableLookup(model)
  const valid = (location: RepairLocation) => {
    if (!location) return false
    const { kind, record, points } = location
    const size = { point: 1, edge: 2, face: 3, region: 3 }[kind]
    if (!drawable || !Array.isArray(points) || points.length !== size) return false
    const ids = model.faces[drawable(record)]?.ids
    if (!ids) return false
    const matched = new Set<number>()
    for (const point of points) {
      if (!Array.isArray(point) || point.length !== 3 || !point.every(Number.isFinite)) return false
      const id = ids.find((i) => point.every((v, axis) => v === model.points[i][axis]))
      if (id === undefined || matched.has(id)) return false
      matched.add(id)
    }
    return true
  }
  if (Array.isArray(locations) && locations.every(valid)) return refusal
  return {
    ...refusal,
    explanation:
      explanation.replace(/([^.?!])$/, '$1.') +
      ' The reported locations could not be matched to this source.',
    locations: [],
  }
}

export type Format = '' | 'ascii' | 'binary'
type Result = Promise<DocumentResult | null>

export interface ShellOrientation {
  status: 'outward' | 'likely_inverted' | 'indeterminate'
  reason: string
  records: number[]
}

export interface ScanResult {
  document: string
  pairs: number
  faces: number
  examples: Pair[]
  drawable: Pair[]
  shells?: ShellOrientation[]
}

export interface NearPair {
  ids: Pair
  points: number[][]
  distance: number | null
  scale: number | null
  ratio: number | null
}
export interface Proximity {
  threshold: number
  boundary_vertices: number
  pairs: number
  examples: NearPair[]
}
export interface NearResult {
  document: string
  near_vertices: Proximity
}
type CheckState<T> =
  | { status: 'running' | 'canceled' }
  | { status: 'failed'; message: string }
  | { status: 'complete'; result: T }

export type ScanState = CheckState<ScanResult>
export type NearState = CheckState<NearResult>

// Coordinates must correspond to this document, even when point IDs
// happen to be reused. The engine alone decides numerical inclusion.
function checkNear(result: NearResult, model: Model) {
  const invalid = Error('The boundary vertex report does not match this model. Try scanning again.')
  const { threshold, boundary_vertices: count, pairs, examples } = result.near_vertices
  const boundary = new Set<number>()
  for (const { ids } of model.groups.open) for (const id of ids) boundary.add(id)
  if (
    result.document !== model.id ||
    threshold !== 2 ** -20 ||
    count !== boundary.size ||
    !Number.isSafeInteger(pairs) ||
    pairs < 0 ||
    pairs > (count * (count - 1)) / 2 ||
    !Array.isArray(examples) ||
    examples.length !== Math.min(100, pairs)
  )
    throw invalid
  if (!pairs) return
  // Point IDs are bounded by the desktop triangle limit.
  const key = (a: number, b: number) => Math.min(a, b) * model.points.length + Math.max(a, b)
  const seen = new Set<number>()
  let previous = -1
  for (const { ids, points, distance, scale, ratio } of examples) {
    if (
      !Array.isArray(ids) ||
      ids.length !== 2 ||
      ids[0] >= ids[1] ||
      !Array.isArray(points) ||
      points.length !== 2 ||
      [distance, scale, ratio].some((x) => x !== null && (!Number.isFinite(x) || x <= 0)) ||
      (ratio !== null && ratio > threshold)
    )
      throw invalid
    for (const [i, id] of ids.entries()) {
      const p = points[i]
      if (
        !boundary.has(id) ||
        !Array.isArray(p) ||
        p.length !== 3 ||
        p.some((v, k) => v !== model.points[id][k])
      )
        throw invalid
    }
    const pair = key(ids[0], ids[1])
    if (pair <= previous) throw invalid
    seen.add(pair)
    previous = pair
  }
  for (const { ids } of model.faces) {
    for (let i = 0; i < 3; i++) if (seen.has(key(ids[i], ids[(i + 1) % 3]))) throw invalid
  }
}

function checkShells(shells: ShellOrientation[] | undefined, model: Model, face: (record: number) => number) {
  const invalid = Error('The shell records do not match this model. Try scanning again.')
  if (!Array.isArray(shells) || shells.length !== model.components.length) throw invalid
  for (const [index, { status, reason, records }] of shells.entries()) {
    const component = model.components[index]
    if (
      !['outward', 'likely_inverted', 'indeterminate'].includes(status) ||
      typeof reason !== 'string' ||
      !reason.trim() ||
      !Array.isArray(records) ||
      records.length !== component.length
    )
      throw invalid
    for (let i = 0; i < records.length; i++) {
      if (face(records[i]) !== component[i]) throw invalid
    }
  }
}

function checkScan(result: ScanResult, model: Model, solids: boolean) {
  const { pairs, faces, examples, drawable } = result
  const face = drawableLookup(model)
  const valid = (pair: Pair, count: number) =>
    Array.isArray(pair) &&
    pair.length === 2 &&
    pair.every(Number.isSafeInteger) &&
    pair[0] >= 0 &&
    pair[0] < pair[1] &&
    pair[1] < count
  if (
    result.document !== model.id ||
    !face ||
    !Number.isSafeInteger(pairs) ||
    pairs < 0 ||
    !Number.isSafeInteger(faces) ||
    faces < (pairs ? 2 : 0) ||
    faces > Math.min(2 * pairs, model.faces.length) ||
    !Array.isArray(examples) ||
    !Array.isArray(drawable) ||
    examples.length !== Math.min(100, pairs) ||
    examples.length !== drawable.length ||
    examples.some(
      (pair, i) =>
        !valid(pair, model.count) ||
        !valid(drawable[i], model.faces.length) ||
        face(pair[0]) !== drawable[i][0] ||
        face(pair[1]) !== drawable[i][1]
    )
  )
    throw Error('The scan result does not match this model. Try scanning again.')
  if (solids) checkShells(result.shells, model, face)
  else if (result.shells !== undefined) throw Error('Unexpected shell orientation result.')
}

export interface Bridge {
  Open(job: string): Result
  Sample(job: string): Result
  Drop(job: string, token: string): Result
  Import(job: string, name: string, data: string): Result
  Preview(job: string, source: string, format: Format): Result
  PreviewHole?(job: string, source: string, format: Format, vertices: number[]): Promise<PreviewResult>
  PreviewGuided?(job: string, source: string, format: Format): Promise<PreviewResult>
  Scan(job: string, document: string): Promise<ScanResult>
  ScanSolids(job: string, document: string): Promise<ScanResult>
  ScanNear?(job: string, document: string): Promise<NearResult>
  Cancel(job: string): Promise<void>
  Save(candidate: string): Promise<{ path: string; warning?: string }>
}

type Progress = { job: string; stage: string }
interface Runtime {
  EventsOn(name: 'progress', callback: (p: Progress) => void): void | (() => void)
  EventsOn(name: 'stl-drop', callback: (token: string) => void): void | (() => void)
  EventsOff?(name: string): void
}
declare global {
  interface Window {
    go?: { main: { App: Bridge } }
    runtime?: Runtime
  }
}

export function subscribeRuntime(ui: Inspector, runtime: Runtime) {
  const offProgress = runtime.EventsOn('progress', (p) => ui.progress(p))
  const offDrop = runtime.EventsOn('stl-drop', (token) => ui.load({ token }))
  return () => {
    if (offProgress) offProgress()
    else runtime.EventsOff?.('progress')
    if (offDrop) offDrop()
    else runtime.EventsOff?.('stl-drop')
  }
}

// Point IDs follow first use. An append-only fill must preserve every
// original ID in order, even if the output encoding was changed.
function matchesFill(source: Model, candidate: Model) {
  const vertices = holeVertices(source)
  const ids = candidate.faces.at(-1)?.ids
  return (
    vertices &&
    ids?.length === 3 &&
    vertices.every((id) => ids.includes(id)) &&
    candidate.count === source.count + 1 &&
    candidate.faces.length === candidate.count &&
    candidate.components.length === source.components.length &&
    !candidate.groups.contact.length &&
    candidate.points.length === source.points.length &&
    source.points.every((p, i) => p.every((v, j) => v === candidate.points[i][j])) &&
    source.faces.every(({ ids }, i) => ids.every((id, j) => id === candidate.faces[i].ids[j]))
  )
}

interface Preview {
  hole?: boolean
  original: Scene
  candidate: Model
  before: Selection
  after: Selection
}

export interface State {
  scans: Record<string, ScanState>
  near: Record<string, NearState>
  scene: Scene | null
  sample: boolean
  preview: Preview | null
  job: string | null
  stage: string
  saving: boolean
  notice: string | null
  warning: string | null
  error: string | null
  refusal: Refusal | null
}

type Source = 'Sample' | 'Open' | File | { token: string }
const message = (error: unknown) => (error instanceof Error ? error.message : String(error))

export class Inspector {
  private state: State = {
    scans: {},
    near: {},
    scene: null,
    sample: false,
    preview: null,
    job: null,
    stage: '',
    saving: false,
    notice: null,
    warning: null,
    error: null,
    refusal: null,
  }
  private listeners = new Set<() => void>()
  private serial = 0
  private reader?: FileReader
  private bridge: () => Bridge

  constructor(bridge: () => Bridge) {
    this.bridge = bridge
  }
  snapshot = () => this.state
  // Only the viewport reads a live camera. Keep the surrounding React tree
  // stable during gestures, while preview and save always see current state.
  private panel = this.state
  panelSnapshot = () => this.panel
  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }
  private set(patch: Partial<State>, cameraOnly = false) {
    if (patch.notice === null) patch.warning = null
    this.state = { ...this.state, ...patch }
    if (!cameraOnly) this.panel = this.state
    for (const notify of this.listeners) notify()
  }
  dismiss() {
    if (this.state.scene?.selection.guidance) this.clearPair()
    this.set({ notice: null, error: null, refusal: null })
  }
  progress({ job, stage }: Progress) {
    if (job === this.state.job) this.set({ stage })
  }

  cancel() {
    const { job, scene, scans, near } = this.state
    if (!job) return
    const serial = this.serial
    // Invalidate first. Even a rejected Cancel or late successful result is stale.
    const id = scene?.model.id
    this.set({
      job: null,
      stage: '',
      notice: 'Canceled.',
      scans: id && scans[id]?.status === 'running' ? { ...scans, [id]: { status: 'canceled' } } : scans,
      near: id && near[id]?.status === 'running' ? { ...near, [id]: { status: 'canceled' } } : near,
    })
    this.reader?.abort()
    void this.bridge()
      .Cancel(job)
      .catch((error) => {
        if (this.serial === serial && this.state.notice === 'Canceled.')
          this.set({ notice: null, error: 'Could not stop processing. ' + message(error) })
      })
  }

  private async run(
    action: 'load' | 'sample' | 'preview' | 'fill',
    stage: string,
    request: (job: string) => Promise<DocumentResult | PreviewResult | null>
  ) {
    if (this.state.saving) return
    this.cancel()
    if (this.state.scene?.selection.guidance) this.clearPair()
    const job = 'viewer-' + Date.now() + '-' + ++this.serial
    this.set({ job, stage, error: null, notice: null, refusal: null })
    try {
      const result = await request(job)
      if (job !== this.state.job || !result) return
      const hole = action === 'fill'
      const previewing = action === 'preview' || hole
      if (hole && !('source' in result)) throw Error('Missing fill verification. The original is still open.')
      let document: DocumentResult
      if ('source' in result) {
        const model = this.state.scene?.model
        if (!previewing || !model || result.source !== model.id || !!result.candidate === !!result.refusal)
          throw Error('The repair result does not match this model. Try previewing again.')
        if (result.refusal) {
          this.set({ refusal: checkedRefusal(result.refusal, model) })
          return
        }
        document = result.candidate!
      } else document = result
      const model = prepare(document)
      const selection = initialSelection(model)
      if (!previewing) {
        this.set({
          scene: { model, selection, camera: fit(model), overlay: true, xray: false },
          scans: {},
          near: {},
          preview: null,
          sample: action === 'sample',
        })
        return
      }
      // The user may have moved the camera or selected another edge while Go was busy.
      const original = this.state.scene!
      const contacts = model.assessment.disconnected_vertex_links
      if (
        !passed(model) ||
        (hole && !matchesFill(original.model, model)) ||
        model.id === original.model.id ||
        (contacts !== undefined && contacts !== model.groups.contact.length)
      )
        throw Error('Repair failed verification. The original is still open.')
      // Preserve the comparison camera, including its world-to-screen scale.
      const camera = original.camera
      if (selection.kind === 'contact' && camera.z > 1.5) {
        const boxes = model.areas.contact
        selection.area = boxes.reduce(
          (best, box, i) =>
            norm(vec(box.mid, camera.at)) < norm(vec(boxes[best].mid, camera.at)) ? i : best,
          0
        )
      }
      if (hole) selection.cap = [model.faces.length - 1]
      this.set({
        scene: { ...original, model, selection, overlay: true, xray: hole || original.xray },
        preview: {
          original,
          candidate: model,
          before: original.selection,
          after: selection,
          hole,
        },
      })
    } catch (error) {
      if (job === this.state.job) this.set({ error: message(error) })
    } finally {
      if (job === this.state.job) this.set({ job: null, stage: '' })
    }
  }

  drop(files: FileList) {
    if (files.length === 1) return this.load(files[0])
    this.dismiss()
    this.set({ error: 'Drop one STL at a time.', notice: null, refusal: null })
  }

  load(source: Source) {
    return this.run(
      source === 'Sample' ? 'sample' : 'load',
      source === 'Open' ? 'Opening STL…' : 'Reading STL…',
      async (job) => {
        const app = this.bridge()
        if (typeof source === 'string') return app[source](job)
        if ('token' in source) return app.Drop(job, source.token)
        if (source.size > 24_000_000)
          throw Error('The viewer supports STL files up to 24 MB. Use the CLI for larger files.')
        const reader = (this.reader = new FileReader())
        try {
          const data = await new Promise<string>((resolve, reject) => {
            reader.onerror = () => reject(reader.error || Error('Cannot read this file. Try Open STL.'))
            reader.onabort = () => reject(Error('Canceled'))
            reader.onload = () => resolve(String(reader.result).split(',')[1])
            reader.readAsDataURL(source)
          })
          return this.state.job === job ? app.Import(job, source.name, data) : null
        } finally {
          if (this.reader === reader) this.reader = undefined
        }
      }
    )
  }

  preview(format: Format) {
    const { scene, preview } = this.state
    if (!scene || preview) return
    return this.run('preview', 'Preparing repair…', (job) => {
      const bridge = this.bridge()
      return bridge.PreviewGuided
        ? bridge.PreviewGuided(job, scene.model.id, format)
        : bridge.Preview(job, scene.model.id, format)
    })
  }

  previewHole(format: Format) {
    const { scene, preview, job } = this.state
    if (!scene || preview || job) return
    const vertices = holeVertices(scene.model)
    if (!vertices) return
    return this.run('fill', 'Checking the proposed face…', (job) => {
      const bridge = this.bridge()
      if (!bridge.PreviewHole) throw Error('Fill preview is unavailable in this desktop version.')
      return bridge.PreviewHole(job, scene.model.id, format, vertices)
    })
  }

  focusHole() {
    const { scene, preview } = this.state
    if (!scene || !preview?.hole) return
    const { candidate } = preview
    const cap: [number] = [candidate.faces.length - 1]
    const selection = initialSelection(scene.model)
    if (scene.model === candidate) selection.cap = cap
    this.updateScene({ selection, ...focusAt(scene.camera, faceBounds(candidate, cap)) })
  }

  scan(solids = false) {
    return this.runScan<ScanResult>(
      solids ? 'Checking intersections and shell orientation…' : 'Scanning for intersections…',
      (state, id) => ({ scans: { ...this.state.scans, [id]: state } }),
      async (bridge, token, model) => {
        const result = await (solids ? bridge.ScanSolids(token, model.id) : bridge.Scan(token, model.id))
        checkScan(result, model, solids)
        return result
      }
    )
  }

  scanNear() {
    return this.runScan<NearResult>(
      'Checking boundary vertices for small gaps…',
      (state, id) => ({ near: { ...this.state.near, [id]: state } }),
      async (bridge, token, model) => {
        if (!bridge.ScanNear) throw Error('Vertex proximity is unavailable in this desktop version.')
        const result = await bridge.ScanNear(token, model.id)
        checkNear(result, model)
        return result
      }
    )
  }

  private async runScan<T>(
    stage: string,
    update: (state: CheckState<T>, id: string) => Partial<State>,
    request: (bridge: Bridge, token: string, model: Model) => Promise<T>
  ) {
    const { scene, saving, job } = this.state
    if (!scene || saving || job) return
    const { model } = scene
    const token = 'viewer-' + Date.now() + '-' + ++this.serial
    this.clearPair()
    this.set({
      job: token,
      stage,
      error: null,
      notice: null,
      refusal: null,
      ...update({ status: 'running' }, model.id),
    })
    let outcome: CheckState<T>
    try {
      const result = await request(this.bridge(), token, model)
      outcome = { status: 'complete', result }
    } catch (error) {
      outcome = { status: 'failed', message: message(error) }
    }
    if (this.state.job !== token || this.state.scene?.model !== model) return
    this.set({ job: null, stage: '', ...update(outcome, model.id) })
  }

  focusNear(index: number) {
    const { scene, near, job } = this.state
    if (!scene || job) return
    const scan = near[scene.model.id]
    if (scan?.status !== 'complete') return
    const pair = scan.result.near_vertices.examples[index]
    if (!pair) return
    this.updateScene({
      selection: {
        kind: null,
        area: 0,
        edge: null,
        near: { index, ids: pair.ids },
        previous: scene.selection.previous ?? scene.selection,
      },
      ...focusAt(scene.camera, bounds(pair.points)),
    })
  }

  focusGuidance(index: number) {
    const { scene, refusal, job } = this.state
    const location = refusal?.locations[index]
    if (!scene || !location || job) return
    const { selection, camera } = scene
    this.updateScene({
      selection: {
        kind: null,
        area: 0,
        edge: null,
        guidance: { index, location },
        previous: selection.previous ?? selection,
      },
      ...focusAt(camera, bounds(location.points)),
    })
  }

  focusPair(index: number) {
    const { scene, scans } = this.state
    if (!scene) return
    const scan = scans[scene.model.id]
    if (scan?.status !== 'complete') return
    const drawable = scan.result.drawable[index]
    if (!drawable) return
    this.focusScan(scene, { intersection: { index, drawable } })
  }

  focusShell(index: number) {
    const { scene, scans } = this.state
    if (!scene) return
    const scan = scans[scene.model.id]
    if (scan?.status !== 'complete') return
    if (!scan.result.shells?.[index]) return
    const drawable = scene.model.components[index]
    if (drawable) this.focusScan(scene, { shell: { index, drawable } })
  }

  private focusScan(
    scene: Scene,
    target:
      { intersection: NonNullable<Selection['intersection']> } | { shell: NonNullable<Selection['shell']> }
  ) {
    const { drawable } = 'shell' in target ? target.shell : target.intersection
    const { model, selection } = scene
    this.updateScene({
      selection: {
        kind: null,
        area: 0,
        edge: null,
        ...target,
        previous: selection.previous ?? selection,
      },
      ...focusAt(scene.camera, faceBounds(model, drawable)),
    })
  }

  clearShell() {
    this.clearPair()
  }

  clearPair() {
    const previous = this.state.scene?.selection.previous
    if (previous) this.updateScene({ selection: previous })
  }

  compare(after: boolean) {
    const { scene, preview } = this.state
    if (!scene || !preview) return
    const wasAfter = scene.model === preview.candidate
    if (wasAfter === after) return
    if (
      this.state.scans[scene.model.id]?.status === 'running' ||
      this.state.near[scene.model.id]?.status === 'running'
    )
      this.cancel()
    this.set({
      preview: { ...preview, [wasAfter ? 'after' : 'before']: scene.selection },
      scene: {
        ...scene,
        model: after ? preview.candidate : preview.original.model,
        selection: after ? preview.after : preview.before,
      },
    })
  }

  back() {
    const { preview, saving, job } = this.state
    if (!preview || saving || job) return
    const scans = { ...this.state.scans }
    delete scans[preview.candidate.id]
    const near = { ...this.state.near }
    delete near[preview.candidate.id]
    const original = preview.original
    const previous = original.selection.previous
    // A rescan during comparison may have invalidated the prior highlight.
    const scan = scans[original.model.id]
    const stale = original.selection.near
      ? near[original.model.id]?.status !== 'complete'
      : scan?.status !== 'complete' || (original.selection.shell && !scan.result.shells)
    const scene = previous && stale ? { ...original, selection: previous } : original
    this.set({ scene, preview: null, scans, near, error: null, notice: null })
  }

  async save() {
    const { preview, saving, job } = this.state
    if (!preview || saving || job) return
    this.set({ saving: true, error: null, notice: null })
    try {
      const { path, warning } = await this.bridge().Save(preview.candidate.id)
      if (path) this.set({ notice: 'Saved repaired copy to ' + path, warning: warning ?? null })
    } catch (error) {
      this.set({ error: message(error) + ' Try saving to a new filename in a writable folder.' })
    } finally {
      this.set({ saving: false })
    }
  }

  updateScene(patch: Partial<Omit<Scene, 'model'>>) {
    const { scene } = this.state
    if (!scene) return
    const next = { ...scene, ...patch }
    const a = scene.camera,
      b = next.camera
    if (
      a.x === b.x &&
      a.y === b.y &&
      a.az === b.az &&
      a.el === b.el &&
      a.z === b.z &&
      a.span === b.span &&
      (a.at === b.at || a.at.every((v, i) => v === b.at[i]))
    )
      next.camera = a
    const s = scene.selection,
      t = next.selection
    const cameraOnly =
      scene.overlay === next.overlay &&
      scene.xray === next.xray &&
      s.kind === t.kind &&
      s.intersection === t.intersection &&
      s.near === t.near &&
      s.shell === t.shell &&
      s.cap === t.cap &&
      s.guidance === t.guidance &&
      s.component === t.component &&
      s.area === t.area &&
      s.edge === t.edge
    if (cameraOnly && next.camera === a) return
    this.set({ scene: next }, cameraOnly)
  }
  selectComponent(index: number) {
    const scene = this.state.scene
    if (!scene?.model.components[index]) return
    const selection = scene.selection.previous ?? scene.selection
    this.updateScene({ selection: { ...selection, cap: undefined, component: index }, overlay: true })
  }

  stepComponent(delta: number) {
    const scene = this.state.scene
    const total = scene?.model.components.length
    if (!scene || !total) return
    const current = scene.selection.component ?? (delta > 0 ? -1 : 0)
    this.selectComponent((current + delta + total) % total)
  }

  focusComponent() {
    const scene = this.state.scene
    const index = scene?.selection.component
    if (!scene || index === undefined) return
    const box = faceBounds(scene.model, scene.model.components[index])
    this.updateScene(focusAt(scene.camera, box))
  }

  showAll() {
    const scene = this.state.scene
    if (scene?.selection.component === undefined) return
    this.updateScene({ selection: { ...scene.selection, component: undefined }, camera: fit(scene.model) })
  }

  select(kind: Kind, area: number) {
    const scene = this.state.scene
    if (!scene) return
    const { model, camera } = scene
    const box = model.areas[kind][area]
    if (!box) return
    this.updateScene({
      selection: {
        kind,
        area,
        edge: null,
        component: (scene.selection.previous ?? scene.selection).component,
      },
      ...(camera.z > 1.5
        ? focusAt(camera, box)
        : { overlay: true, camera: { ...camera, x: 0, y: 0, z: 1, at: model.mid } }),
    })
  }
  focus() {
    const scene = this.state.scene
    if (!scene || !scene.selection.kind) return
    const { kind, area } = scene.selection
    this.updateScene(focusAt(scene.camera, scene.model.areas[kind][area]))
  }
  pick(edge: number | null, focus = false) {
    const scene = this.state.scene
    if (!scene || !scene.selection.kind) return
    const { kind, area } = scene.selection
    const item = edge === null ? null : scene.model.areas[kind][area].list[edge]
    this.updateScene({
      selection: { ...scene.selection, edge },
      ...(item && focus ? focusAt(scene.camera, bounds(item.ids.map((id) => scene.model.points[id]))) : {}),
    })
  }
}
