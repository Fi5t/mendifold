import { dot } from './mesh'
import type { Model, Point } from './mesh'
import type { Projection } from './projection'

// Keep a bounded fallback for WebViews without WebGL and views beyond
// float32 precision. Scan only the covered part of each clipped row.
export class Software {
  private points: Point[] = []
  private image?: ImageData
  private depth = new Float64Array(0)

  draw(
    canvas: HTMLCanvasElement,
    model: Model,
    view: Projection,
    moving: boolean,
    shell?: number[],
    xray = false
  ) {
    const { w, h, eye, right, up, project } = view
    const ratio = Math.min(moving ? 0.75 : 2, (moving ? 540 : 1440) / Math.max(w, h))
    const W = Math.max(1, Math.round(w * ratio)),
      H = Math.max(1, Math.round(h * ratio))
    const ctx = canvas.getContext('2d')!
    if (this.image?.width !== W || this.image.height !== H) {
      canvas.width = W
      canvas.height = H
      this.image = ctx.createImageData(W, H)
      this.depth = new Float64Array(W * H)
    }
    const pixels = this.image.data
    pixels.fill(0)
    const depth = this.depth
    depth.fill(-Infinity)
    const points = this.points
    points.length = model.points.length
    for (let i = 0; i < points.length; i++) {
      const p = (points[i] = project(model.points[i], points[i]))
      p[0] *= W / w
      p[1] *= H / h
    }
    // Drawable indices arrive in face order. Only a focused shell in X-ray
    // may override occlusion from other shells.
    let next = 0
    for (let i = 0; i < model.faces.length; i++) {
      const { ids, normal } = model.faces[i]
      const selected = shell?.[next] === i
      if (selected) next++
      let a = points[ids[0]],
        b = points[ids[1]],
        c = points[ids[2]]
      if (Math.max(a[0], b[0], c[0]) < 0 || Math.min(a[0], b[0], c[0]) >= W) continue
      if (a[1] > b[1]) [a, b] = [b, a]
      if (a[1] > c[1]) [a, c] = [c, a]
      if (b[1] > c[1]) [b, c] = [c, b]
      const first = Math.max(0, Math.ceil(a[1] - 0.5)),
        end = Math.min(H, Math.ceil(c[1] - 0.5))
      if (first >= end) continue
      const dx = b[0] - a[0],
        dy = b[1] - a[1],
        ex = c[0] - a[0],
        ey = c[1] - a[1]
      const det = dx * ey - dy * ex
      if (!det) continue
      const slope = ex / ey,
        dz = ((b[2] - a[2]) * ey - (c[2] - a[2]) * dy) / det
      const d = dot(eye, normal)
      const lit = Math.sign(d) * (0.55 * d + 0.69 * dot(normal, up) - 0.44 * dot(normal, right))
      const shade = 105 + 89 * lit + 25 * Math.max(0, lit) ** 9 + 24 * (1 - Math.abs(d)) ** 3
      const red = selected ? 145 + 0.65 * shade : shade - 12
      const green = selected ? 60 + 0.65 * shade : shade + 3
      const blue = selected ? 0.2 * shade : shade + 17
      const origin = a[2] + (selected && xray ? model.span * view.scale : 0)
      for (let y = first; y < end; y++) {
        const row = y + 0.5 - a[1]
        const left = a[0] + row * slope
        const other = row < dy ? a[0] + (row * dx) / dy : b[0] + ((row - dy) * (ex - dx)) / (ey - dy)
        const lo = Math.max(0, Math.ceil(Math.min(left, other) - 0.5))
        const hi = Math.min(W, Math.ceil(Math.max(left, other) - 0.5))
        let z = origin + ((c[2] - a[2]) * row) / ey + (lo + 0.5 - left) * dz
        for (let x = lo, k = y * W + lo; x < hi; x++, k++, z += dz) {
          if (z <= depth[k]) continue
          depth[k] = z
          pixels[k * 4] = red
          pixels[k * 4 + 1] = green
          pixels[k * 4 + 2] = blue
          pixels[k * 4 + 3] = 255
        }
      }
    }
    if (shell) outlineShell(pixels, W, H, Math.max(1, Math.round(W / w)))
    ctx.putImageData(this.image, 0, 0)
    return (p: Point) => {
      const x = Math.floor((p[0] * W) / w),
        y = Math.floor((p[1] * H) / h)
      return x >= 0 && y >= 0 && x < W && y < H && depth[y * W + x] > p[2] + 2
    }
  }
}

// The amber fill and both rim colours have red > blue, unlike the grey
// surface or clear pixels. This lets us outline the visible part in place.
function outlineShell(pixels: Uint8ClampedArray, w: number, h: number, radius: number) {
  const inside = (i: number) => pixels[i] > pixels[i + 2]
  function atRim(i: number, x: number, y: number, r: number) {
    const dx = 4 * r,
      dy = dx * w
    return (
      (x >= r && !inside(i - dx)) ||
      (x < w - r && !inside(i + dx)) ||
      (y >= r && !inside(i - dy)) ||
      (y < h - r && !inside(i + dy))
    )
  }
  for (let y = 0; y < h; y++) {
    for (let x = 0, i = 4 * y * w; x < w; x++, i += 4) {
      if (!inside(i) || !atRim(i, x, y, 2 * radius)) continue
      const dark = atRim(i, x, y, radius)
      pixels[i] = dark ? 120 : 255
      pixels[i + 1] = dark ? 60 : 214
      pixels[i + 2] = dark ? 12 : 87
    }
  }
}
