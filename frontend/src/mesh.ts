export const checks = {
  multi: ['Non-manifold edges', 'Three or more triangles share an edge.', 'edge'],
  open: ['Open boundaries', 'Only one triangle uses each edge.', 'edge'],
  winding: ['Inconsistent winding', 'Two triangles follow the edge in the same direction.', 'edge'],
  duplicate: ['Duplicate faces', 'These triangles repeat an earlier face.', 'face'],
  flat: ['Zero-area faces', 'These triangles collapse to a line or point.', 'face'],
  contact: ['Vertex contacts', 'Separate patches meet at a single point.', 'vertex'],
} as const
export type Kind = keyof typeof checks
export const kinds = Object.keys(checks) as Kind[]
export type Point = number[]
export interface Finding {
  ids: number[]
  uses?: number
}
export interface Mesh {
  points: Point[]
  faces: { ids: number[]; normal: Point }[]
  component_ids: number[]
  flat_records?: number[]
  count: number
  binary: boolean
  groups: Record<Kind, Finding[]>
  assessment: {
    edge_valid: boolean
    stored_normal_mismatches?: number
    edge_connected_components?: number
    disconnected_vertex_links?: number
  }
}
export interface DocumentResult {
  id: string
  name: string
  mesh: Mesh
}

export const number = (n: number) => n.toLocaleString('en-US')
export const plural = (n: number, unit: string) =>
  number(n) + ' ' + (n === 1 ? unit : unit === 'vertex' ? 'vertices' : unit + 's')
export const vec = (a: Point, b: Point) => [a[0] - b[0], a[1] - b[1], a[2] - b[2]]
export const cross = ([x, y, z]: Point, [u, v, w]: Point) => [y * w - z * v, z * u - x * w, x * v - y * u]
export const dot = (a: Point, b: Point) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
export const norm = (p: Point) => Math.hypot(...p)
export const clamp = (x: number, a: number, b: number) => Math.min(b, Math.max(a, x))

export function bounds(points: Iterable<Point>) {
  const lo = [Infinity, Infinity, Infinity],
    hi = [-Infinity, -Infinity, -Infinity]
  for (const p of points)
    for (let i = 0; i < 3; i++) {
      lo[i] = Math.min(lo[i], p[i])
      hi[i] = Math.max(hi[i], p[i])
    }
  const size = vec(hi, lo)
  return { size, mid: lo.map((v, i) => v + size[i] / 2), diam: norm(size) }
}

export type Box = ReturnType<typeof bounds>
export type Area = Box & { list: Finding[] }
export type Model = Mesh &
  Box & {
    id: string
    name: string
    span: number
    components: number[][]
    areas: Record<Kind, Area[]>
  }

// Connectivity is exact and transitive within a check. Never merge nearby coordinates.
function cluster(items: Finding[], points: Point[]): Area[] {
  const parents = new Map<number, number>()
  function root(i: number) {
    if (!parents.has(i)) parents.set(i, i)
    while (parents.get(i) !== i) {
      parents.set(i, parents.get(parents.get(i)!)!)
      i = parents.get(i)!
    }
    return i
  }
  for (const { ids } of items) {
    const first = root(ids[0])
    for (let i = 1; i < ids.length; i++) parents.set(root(ids[i]), first)
  }
  const areas = new Map<number, Finding[]>()
  for (const item of items) {
    const k = root(item.ids[0])
    if (!areas.has(k)) areas.set(k, [])
    areas.get(k)!.push(item)
  }
  function* vertices(list: Finding[]) {
    for (const { ids } of list) for (const id of ids) yield points[id]
  }
  return Array.from(areas.values(), (list) => ({ list, ...bounds(vertices(list)) })).sort(
    (a, b) => b.list.length - a.list.length || b.diam - a.diam
  )
}

export function prepare({ id, name, mesh }: DocumentResult): Model {
  if (!id || !mesh.count || !mesh.points.length) throw Error('This STL contains no triangles.')
  const components: number[][] = []
  const ids = mesh.component_ids
  const invalid = Error('Component membership does not match the mesh.')
  if (!Array.isArray(ids) || ids.length !== mesh.faces.length) throw invalid
  for (let i = 0; i < ids.length; i++) {
    const id = ids[i]
    if (!Number.isSafeInteger(id) || id < 0 || id > components.length) throw invalid
    if (id === components.length) components.push([])
    components[id].push(i)
  }
  const count = mesh.assessment.edge_connected_components
  if (count !== undefined && count !== components.length) throw invalid
  const areas = {} as Record<Kind, Area[]>
  for (const k of kinds) areas[k] = cluster(mesh.groups[k], mesh.points)
  const box = bounds(mesh.points)
  const span = mesh.points.reduce((r, p) => Math.max(r, 2.15 * norm(vec(p, box.mid))), 0)
  return { id, name, ...mesh, components, areas, ...box, span }
}

export function passed(model: Model) {
  return model.assessment.edge_valid && kinds.every((k) => k === 'contact' || !model.groups[k].length)
}

// The inspector only offers selection. Go independently checks the loop,
// its incident fans, and the proposed surface before returning any bytes.
export function holeVertices(model: Model): number[] | null {
  const { open } = model.groups
  if (
    model.faces.length < 3 ||
    open.length !== 3 ||
    kinds.some((k) => k !== 'open' && model.groups[k].length)
  )
    return null
  const degree = new Map<number, number>()
  for (const { ids } of open) {
    if (ids.length !== 2 || ids[0] === ids[1]) return null
    for (const id of ids) {
      if (!Number.isInteger(id) || !model.points[id]) return null
      degree.set(id, (degree.get(id) ?? 0) + 1)
    }
  }
  return degree.size === 3 && [...degree.values()].every((n) => n === 2) ? [...degree.keys()] : null
}

export type Pair = [number, number]
export interface RepairLocation {
  kind: 'point' | 'edge' | 'face' | 'region'
  record: number
  points: Point[]
}

export type Selection = {
  kind: Kind | null
  area: number
  edge: number | null
  component?: number
  intersection?: { index: number; drawable: Pair }
  near?: { index: number; ids: Pair }
  shell?: { index: number; drawable: number[] }
  cap?: [number]
  guidance?: { index: number; location: RepairLocation }
  previous?: Selection
}
export function initialSelection(model: Model): Selection {
  return { kind: kinds.find((k) => model.groups[k].length) ?? null, area: 0, edge: null }
}

export function fit(model: Model) {
  return { az: 2.89, el: 0.52, at: model.mid, z: 1, x: 0, y: 0, span: model.span || 1 }
}
export type Camera = ReturnType<typeof fit>
export interface Scene {
  model: Model
  selection: Selection
  camera: Camera
  overlay: boolean
  xray: boolean
}

export function highlightedFaces(scene: Scene) {
  const { selection, model, overlay } = scene
  if (!overlay) return undefined
  if (selection.cap) return selection.cap
  return selection.component === undefined ? selection.shell?.drawable : model.components[selection.component]
}

export function faceBounds(model: Model, drawable: number[]) {
  function* points() {
    for (const face of drawable) for (const id of model.faces[face].ids) yield model.points[id]
  }
  return bounds(points())
}

export function focusAt(camera: Camera, box: Box) {
  const z = clamp((camera.span * 0.34) / (box.diam || camera.span * 0.035), 1, 1e6)
  return { camera: { ...camera, at: box.mid, x: 0, y: 0, z }, overlay: true, xray: true }
}

export function zoomBy(camera: Camera, factor: number, x = 0, y = 0): Camera {
  const z = clamp(camera.z * factor, 0.3, 1e6)
  return { ...camera, x: x + ((camera.x - x) * z) / camera.z, y: y + ((camera.y - y) * z) / camera.z, z }
}
