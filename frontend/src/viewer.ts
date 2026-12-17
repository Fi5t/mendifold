import { clamp, fit, zoomBy } from './mesh'
import type { Projection } from './projection'
import type { Point, Scene } from './mesh'

export type Marker = { x: number; y: number; i: number }

export function hitTest(markers: Marker[], x: number, y: number) {
  let best: number | null = null,
    distance = 14
  for (const marker of markers) {
    const d = Math.hypot(x - marker.x, y - marker.y)
    if (d < distance) {
      distance = d
      best = marker.i
    }
  }
  return best
}

type Key = Pick<KeyboardEvent, 'key' | 'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey'>
export function keyboard(scene: Scene, e: Key) {
  if (e.metaKey || e.ctrlKey || e.altKey) return null
  const { camera } = scene
  const dx = Number(e.key === 'ArrowRight') - Number(e.key === 'ArrowLeft')
  const dy = Number(e.key === 'ArrowDown') - Number(e.key === 'ArrowUp')
  if (dx || dy) {
    return {
      camera: e.shiftKey
        ? { ...camera, x: camera.x + dx * 24, y: camera.y + dy * 24 }
        : { ...camera, az: camera.az + dx * 0.14, el: camera.el + dy * 0.14 },
    }
  }
  if (e.key === '+' || e.key === '=' || e.key === '-')
    return { camera: zoomBy(camera, e.key === '-' ? 0.8 : 1.25) }
  if (e.key.toLowerCase() === 'f') return { camera: fit(scene.model) }
  if (e.key.toLowerCase() === 'x') return { xray: !scene.xray }
  return null
}

// Liang-Barsky clipping in CSS pixels, including depth. Never hand a
// million-pixel dashed line to the canvas or sample its offscreen length.
export function clipSegment(a: Point, b: Point, w: number, h: number, pad = 0) {
  let start = 0,
    end = 1
  for (let i = 0; i < 2; i++) {
    const max = (i === 0 ? w : h) + pad
    const delta = b[i] - a[i]
    if (!delta) {
      if (a[i] < -pad || a[i] > max) return null
      continue
    }
    const l = (-pad - a[i]) / delta,
      r = (max - a[i]) / delta
    start = Math.max(start, Math.min(l, r))
    end = Math.min(end, Math.max(l, r))
    if (start > end) return null
  }
  const point = (t: number) => a.map((v, i) => v + (b[i] - v) * t)
  return [start === 0 ? a : point(start), end === 1 ? b : point(end)]
}

export function drawOverlay(
  canvas: HTMLCanvasElement,
  scene: Scene,
  view: Projection,
  hidden: (p: Point) => boolean,
  dark: boolean
): Marker[] {
  const {
    model,
    selection: { kind, area, edge },
    overlay,
    xray: xr,
  } = scene
  const { w, h, scale, right, up, project } = view
  const ctx = canvas.getContext('2d')!
  const ratio = Math.min(2, 2200 / Math.max(w, h))
  const W = Math.round(w * ratio),
    H = Math.round(h * ratio)
  if (canvas.width !== W) canvas.width = W
  if (canvas.height !== H) canvas.height = H
  ctx.setTransform(W / w, 0, 0, H / h, 0, 0)
  ctx.clearRect(0, 0, w, h)
  function line(a: Point, b: Point, color: string, width: number, dashed = false) {
    ctx.beginPath()
    ctx.strokeStyle = color
    ctx.lineWidth = width
    ctx.lineCap = 'round'
    ctx.setLineDash(dashed ? [4, 4] : [])
    ctx.moveTo(a[0], a[1])
    ctx.lineTo(b[0], b[1])
    ctx.stroke()
    ctx.setLineDash([])
  }
  function ring(
    x: number,
    y: number,
    r: number,
    fill: string,
    stroke: string,
    width: number,
    dashed = false
  ) {
    ctx.beginPath()
    ctx.arc(x, y, r, 0, 2 * Math.PI)
    ctx.fillStyle = fill
    ctx.fill()
    ctx.strokeStyle = stroke
    ctx.lineWidth = width
    ctx.setLineDash(dashed ? [3, 3] : [])
    ctx.stroke()
    ctx.setLineDash([])
  }
  function outline(ids: number[], color: string, chosen: boolean) {
    outlinePoints(
      ids.map((j) => model.points[j]),
      color,
      chosen
    )
  }
  function outlinePoints(points: Point[], color: string, chosen: boolean) {
    const ps = points.map((p) => project(p))
    for (let j = 0; j < (ps.length === 2 ? 1 : ps.length); j++) {
      const segment = clipSegment(ps[j], ps[(j + 1) % ps.length], w, h, 5)
      if (!segment) continue
      const [a, b] = segment
      const dist = Math.hypot(a[0] - b[0], a[1] - b[1])
      const steps = clamp(Math.ceil(dist / 3), 1, 1200)
      let start = a,
        occluded
      for (let k = 0; k <= steps; k++) {
        const q = a.map((v, d) => v + ((b[d] - v) * k) / steps)
        const now = hidden(q)
        if (k === 0) {
          occluded = now
          continue
        }
        if (now !== occluded || k === steps) {
          if (!occluded || xr) {
            line(start, q, chosen ? '#202b39' : '#fff', chosen ? 7 : 5, occluded)
            line(start, q, color, chosen ? 4 : 3, occluded)
          }
          start = q
          occluded = now
        }
      }
    }
  }
  const markers: Marker[] = []
  if (overlay && scene.selection.near) {
    // Keep both markers at their true projected locations. When the gap
    // is subpixel the rings nest and the ID labels still point to each end.
    const ids = scene.selection.near.ids
    const ps = ids.map((id) => project(model.points[id]))
    const close = Math.hypot(ps[0][0] - ps[1][0], ps[0][1] - ps[1][1]) < 20
    ctx.font = '600 12px -apple-system, sans-serif'
    for (let i = 0; i < 2; i++) {
      const p = ps[i]
      const [x, y] = p
      if (x < -14 || x > w + 14 || y < -14 || y > h + 14) continue
      const behind = hidden(p)
      if (behind && !xr) continue
      const color = i === 0 ? '#ffb328' : '#42d9ff'
      const label = 'ID ' + ids[i]
      const width = ctx.measureText(label).width + 18
      const side = x < ps[1 - i][0] || (x === ps[1 - i][0] && i === 0) ? -1 : 1
      const tx = clamp(x + (side < 0 ? -width - 28 : 28), 4, Math.max(4, w - width - 4))
      const ty = clamp(y + (i === 0 ? -38 : 38), 18, h - 18)
      line(p, [tx + width / 2, ty], '#202b39', 3, behind)
      line(p, [tx + width / 2, ty], color, 1.5, behind)
      ctx.fillStyle = '#202b39'
      ctx.beginPath()
      if (ctx.roundRect) ctx.roundRect(tx, ty - 13, width, 26, 6)
      else ctx.rect(tx, ty - 13, width, 26)
      ctx.fill()
      ctx.fillStyle = color
      ctx.fillText(label, tx + 9, ty + 4)
      const radius = close ? (i === 0 ? 12 : 5) : 8
      ring(x, y, radius, 'transparent', '#202b39', 6, behind)
      ring(x, y, radius, 'transparent', color, 3, behind)
    }
  }
  if (overlay && scene.selection.cap) {
    outline(model.faces[scene.selection.cap[0]].ids, '#ffb328', true)
  }
  if (overlay && scene.selection.guidance) {
    const { kind, points } = scene.selection.guidance.location
    const color = kind === 'region' ? '#42d9ff' : '#ffb328'
    if (points.length > 1) outlinePoints(points, color, true)
    if (points.length <= 2) {
      for (const point of points) {
        const p = project(point)
        const behind = hidden(p)
        if (behind && !xr) continue
        ring(p[0], p[1], kind === 'point' ? 10 : 5, color, '#202b39', 2, behind)
        if (kind === 'point') ring(p[0], p[1], 3, '#202b39', '#fff', 1)
      }
    }
  }
  if (overlay && scene.selection.intersection) {
    const [first, second] = scene.selection.intersection.drawable
    outline(model.faces[first].ids, '#ffb328', true)
    outline(model.faces[second].ids, '#42d9ff', true)
  }
  if (overlay && kind) {
    const areas = model.areas[kind],
      color = kind === 'contact' ? '#ae6200' : '#ec3927'
    const current = areas[area]
    const visible: { cx: number; cy: number; i: number; behind: boolean; active: boolean }[] = []
    areas.forEach((box, i) => {
      const p = project(box.mid),
        [cx, cy] = p
      if (cx < 0 || cx > w || cy < 0 || cy > h) {
        const radius = box.diam * scale * 0.5 + 5
        if (cx < -radius || cx > w + radius || cy < -radius || cy > h + radius) return
      }
      const behind = hidden(p)
      const active = i === area
      if ((active || xr || !behind) && cx >= 0 && cx <= w && cy >= 0 && cy <= h) {
        const marker = { cx, cy, i, behind, active }
        visible.push(marker)
      }
      if (kind === 'contact' || (!active && box.diam * scale < 6)) return
      for (const e of box.list) {
        const chosen = active && edge !== null && current.list[edge] === e
        outline(e.ids, chosen ? '#ffb328' : color, chosen)
      }
    })
    for (const { cx, cy, i, behind, active } of visible.sort((a, b) => Number(a.active) - Number(b.active))) {
      if (areas[i].diam * scale > 42 && !(active && behind && !xr)) continue
      markers.push({ x: cx, y: cy, i })
      if (active) {
        ring(cx, cy, 11, '#ffffff77', '#fff', 4)
        ring(cx, cy, 11, 'transparent', '#172739', 2, behind)
      }
      ring(cx, cy, active ? 6 : 4.8, behind ? 'white' : color, behind ? color : 'white', 2, behind)
      if (active) {
        const label =
          (kind === 'contact' ? 'Vertex ' : 'Area ') +
          String(i + 1).padStart(2, '0') +
          (behind ? ' · hidden' : '')
        ctx.font = '600 12px -apple-system, sans-serif'
        const width = ctx.measureText(label).width + 20,
          side = cx + width + 42 < w ? 1 : -1
        const tx = cx + side * 32 - (side === 1 ? 0 : width),
          ty = cy + (cy > 104 ? -36 : 36)
        line([cx + side * 9, cy + Math.sign(ty - cy) * 8], [cx + side * 37, ty], '#202b39', 1.5)
        ctx.fillStyle = '#202b39'
        ctx.beginPath()
        if (ctx.roundRect) ctx.roundRect(tx, ty - 14, width, 28, 6)
        else ctx.rect(tx, ty - 14, width, 28)
        ctx.fill()
        if (dark) {
          ctx.strokeStyle = '#96a6ba'
          ctx.lineWidth = 1
          ctx.stroke()
        }
        ctx.fillStyle = 'white'
        ctx.fillText(label, tx + 10, ty + 4)
      }
    }
  }
  // Orientation triad
  if (w > 280) {
    ctx.font = '600 11px -apple-system, sans-serif'
    ;[...'XYZ'].forEach((label, i) => {
      const col = dark ? ['#ff9086', '#60dfb6', '#92baff'][i] : ['#c33f39', '#087656', '#2559c6'][i]
      line([54, h - 54], [54 + right[i] * 27, h - 54 - up[i] * 27], col, 2)
      ctx.fillStyle = col
      ctx.fillText(label, 50 + right[i] * 39, h - 50 - up[i] * 39)
    })
    ring(54, h - 54, 3, '#405064', 'white', 1)
  }

  return markers
}
