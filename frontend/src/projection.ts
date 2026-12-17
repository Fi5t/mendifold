import { cross } from './mesh'
import type { Camera, Model, Point } from './mesh'

// X, Y and depth use CSS pixels, independent of the backing buffer resolution.
export function projection(camera: Camera, w: number, h: number) {
  const { az, el, at, z, x, y } = camera
  const right = [Math.cos(az), Math.sin(az), 0]
  const eye = [right[1] * Math.cos(el), -right[0] * Math.cos(el), Math.sin(el)]
  const up = cross(eye, right)
  const scale = (Math.min(w, h) * z) / camera.span
  const project = (p: Point, out: Point = [0, 0, 0]) => {
    const a = p[0] - at[0],
      b = p[1] - at[1],
      c = p[2] - at[2]
    out[0] = w / 2 + x + (a * right[0] + b * right[1]) * scale
    out[1] = h / 2 + y - (a * up[0] + b * up[1] + c * up[2]) * scale
    out[2] = (a * eye[0] + b * eye[1] + c * eye[2]) * scale
    return out
  }
  return { w, h, camera, right, up, eye, scale, project }
}
export type Projection = ReturnType<typeof projection>

// Index projected triangles in tiles. Only test depth where a marker or
// stroke needs it. Reading the GPU depth buffer would stall both threads.
export class Visibility {
  private points: Point[] = []
  private tiles: number[][] = []
  private large: number[] = []
  build(model: Model, view: Projection) {
    const { points, tiles, large } = this
    const { w, h, project } = view
    const size = 48,
      cols = Math.ceil(w / size),
      rows = Math.ceil(h / size)
    for (const tile of tiles) tile.length = 0
    while (tiles.length < cols * rows) tiles.push([])
    large.length = 0
    points.length = model.points.length
    for (let i = 0; i < points.length; i++) points[i] = project(model.points[i], points[i])
    const faces = model.faces
    for (let i = 0; i < faces.length; i++) {
      const ids = faces[i].ids
      const a = points[ids[0]],
        b = points[ids[1]],
        c = points[ids[2]]
      const l = Math.max(0, Math.floor(Math.min(a[0], b[0], c[0]) / size))
      const r = Math.min(cols - 1, Math.floor(Math.max(a[0], b[0], c[0]) / size))
      const t = Math.max(0, Math.floor(Math.min(a[1], b[1], c[1]) / size))
      const d = Math.min(rows - 1, Math.floor(Math.max(a[1], b[1], c[1]) / size))
      if (l > r || t > d) continue
      // Bound storage even with many screen-filling triangles at high zoom.
      if ((r - l + 1) * (d - t + 1) > 32) large.push(i)
      else for (let y = t; y <= d; y++) for (let x = l; x <= r; x++) tiles[y * cols + x].push(i)
    }
    function behind(p: Point, indices: number[]) {
      for (let i = 0; i < indices.length; i++) {
        const ids = faces[indices[i]].ids
        const a = points[ids[0]],
          b = points[ids[1]],
          c = points[ids[2]]
        if (faceDepth(a, b, c, p[0], p[1]) > p[2] + 2) return true
      }
      return false
    }
    return (p: Point) => {
      if (p[0] < 0 || p[1] < 0 || p[0] >= w || p[1] >= h) return false
      const tile = tiles[Math.floor(p[1] / size) * cols + Math.floor(p[0] / size)]
      return behind(p, tile) || behind(p, large)
    }
  }
}

function faceDepth(a: Point, b: Point, c: Point, x: number, y: number) {
  const u = b[0] - a[0],
    v = b[1] - a[1],
    l = c[0] - a[0],
    m = c[1] - a[1]
  const det = u * m - v * l
  if (!det) return -Infinity
  x -= a[0]
  y -= a[1]
  const s = (x * m - y * l) / det,
    r = (y * u - x * v) / det
  if (s < -1e-8 || r < -1e-8 || s + r > 1.00000001) return -Infinity
  return a[2] + s * (b[2] - a[2]) + r * (c[2] - a[2])
}

// Pick on pointer release only. Test both windings and resolve ties in face
// order, independent of the GPU, current highlight and STL stored normals.
export function pickComponent(model: Model, view: Projection, x: number, y: number) {
  let component: number | undefined
  let depth = -Infinity
  const a: Point = [],
    b: Point = [],
    c: Point = []
  for (let i = 0; i < model.faces.length; i++) {
    const { ids } = model.faces[i]
    view.project(model.points[ids[0]], a)
    view.project(model.points[ids[1]], b)
    view.project(model.points[ids[2]], c)
    const z = faceDepth(a, b, c, x, y)
    if (z > depth) {
      depth = z
      component = model.component_ids[i]
    }
  }
  return component
}
