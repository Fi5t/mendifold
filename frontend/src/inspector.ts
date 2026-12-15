import { bounds, fit, focusAt, initialSelection, norm, passed, prepare, vec } from './mesh'
import type { DocumentResult, Kind, Model, Scene, Selection } from './mesh'

export type Format = '' | 'ascii' | 'binary'
type Result = Promise<DocumentResult | null>

export interface Bridge {
  Open(job: string): Result
  Sample(job: string): Result
  Drop(job: string, token: string): Result
  Import(job: string, name: string, data: string): Result
  Preview(job: string, source: string, format: Format): Result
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

interface Preview {
  original: Scene
  candidate: Model
  before: Selection
  after: Selection
}

export interface State {
  scene: Scene | null
  sample: boolean
  preview: Preview | null
  job: string | null
  stage: string
  saving: boolean
  notice: string | null
  warning: string | null
  error: string | null
  repairFailed: boolean
}

type Source = 'Sample' | 'Open' | File | { token: string }
const message = (error: unknown) => (error instanceof Error ? error.message : String(error))

export class Inspector {
  private state: State = {
    scene: null,
    sample: false,
    preview: null,
    job: null,
    stage: '',
    saving: false,
    notice: null,
    warning: null,
    error: null,
    repairFailed: false,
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
    this.set({ notice: null, error: null, repairFailed: false })
  }
  progress({ job, stage }: Progress) {
    if (job === this.state.job) this.set({ stage })
  }

  cancel() {
    const { job } = this.state
    if (!job) return
    const serial = this.serial
    // Invalidate first. Even a rejected Cancel or late successful result is stale.
    this.set({ job: null, stage: '', notice: 'Canceled.' })
    this.reader?.abort()
    void this.bridge()
      .Cancel(job)
      .catch((error) => {
        if (this.serial === serial && this.state.notice === 'Canceled.')
          this.set({ notice: null, error: 'Could not stop processing. ' + message(error) })
      })
  }

  private async run(action: 'load' | 'sample' | 'preview', stage: string, request: (job: string) => Result) {
    if (this.state.saving) return
    this.cancel()
    const job = 'viewer-' + Date.now() + '-' + ++this.serial
    this.set({ job, stage, error: null, notice: null, repairFailed: false })
    try {
      const result = await request(job)
      if (job !== this.state.job || !result) return
      const model = prepare(result)
      const selection = initialSelection(model)
      if (action !== 'preview') {
        this.set({
          scene: { model, selection, camera: fit(model), overlay: true, xray: false },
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
      this.set({
        scene: { ...original, model, selection, overlay: true },
        preview: { original, candidate: model, before: original.selection, after: selection },
      })
    } catch (error) {
      if (job === this.state.job) this.set({ error: message(error), repairFailed: action === 'preview' })
    } finally {
      if (job === this.state.job) this.set({ job: null, stage: '' })
    }
  }

  drop(files: FileList) {
    if (files.length === 1) return this.load(files[0])
    this.set({ error: 'Drop one STL at a time.', notice: null, repairFailed: false })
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
    return this.run('preview', 'Preparing repair…', (job) =>
      this.bridge().Preview(job, scene.model.id, format)
    )
  }

  compare(after: boolean) {
    const { scene, preview } = this.state
    if (!scene || !preview) return
    const wasAfter = scene.model === preview.candidate
    if (wasAfter === after) return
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
    this.set({ scene: preview.original, preview: null, error: null, notice: null })
  }

  async save() {
    const { preview, saving, job } = this.state
    if (!preview || saving || job) return
    this.set({ saving: true, error: null, notice: null })
    try {
      const { path, warning } = await this.bridge().Save(preview.candidate.id)
      if (path) this.set({ notice: 'Saved repaired copy to ' + path, warning: warning ?? null })
    } catch (error) {
      this.set({ error: message(error) })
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
      s.area === t.area &&
      s.edge === t.edge
    if (cameraOnly && next.camera === a) return
    this.set({ scene: next }, cameraOnly)
  }
  select(kind: Kind, area: number) {
    const scene = this.state.scene
    if (!scene) return
    const { model, camera } = scene
    const box = model.areas[kind][area]
    if (!box) return
    this.updateScene({
      selection: { kind, area, edge: null },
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
      selection: { kind, area, edge },
      ...(item && focus ? focusAt(scene.camera, bounds(item.ids.map((id) => scene.model.points[id]))) : {}),
    })
  }
}
