import type { Scene, Point } from './mesh'
import { projection, Visibility } from './projection'
import { createSurface } from './surface'
import { Software } from './software'
import { drawOverlay } from './viewer'
import type { Marker } from './viewer'

// One renderer owns the three canvas layers for the lifetime of a viewer.
// A change of selection or contrast invalidates only the transparent overlay.
export function renderer(
  surface: HTMLCanvasElement,
  fallback: HTMLCanvasElement,
  overlay: HTMLCanvasElement,
  invalidate: () => void
) {
  let gpu: ReturnType<typeof createSurface> = null
  let software: Software | undefined
  let previous: Scene | undefined
  let wasDark = false,
    wasMoving = false
  let view: ReturnType<typeof projection> | undefined
  let hidden: ((p: Point) => boolean) | undefined
  const visibility = new Visibility()
  let markers: Marker[] = []
  function init() {
    try {
      gpu = createSurface(surface)
    } catch {
      gpu = null
    }
    previous = undefined
  }
  function lost(e: Event) {
    e.preventDefault()
    gpu = null
    previous = undefined
    invalidate()
  }
  function restored() {
    init()
    invalidate()
  }
  init()
  surface.addEventListener('webglcontextlost', lost)
  surface.addEventListener('webglcontextrestored', restored)
  return {
    dispose() {
      surface.removeEventListener('webglcontextlost', lost)
      surface.removeEventListener('webglcontextrestored', restored)
      gpu?.release()
    },
    paint(scene: Scene, dark: boolean, moving: boolean) {
      const w = overlay.clientWidth,
        h = overlay.clientHeight
      if (!w || !h) return []
      const { model, camera } = scene
      const changed = previous?.model !== model || previous.camera !== camera || view?.w !== w || view.h !== h
      if (changed || !view) {
        view = projection(camera, w, h)
        hidden = undefined
      }
      // A 24-bit depth interval reaches 1/4 CSS pixel at 2^22 pixels per
      // model span. Beyond this, use float64 projection and depth together.
      let accelerated = !!gpu && view.scale * model.span < 2 ** 22
      if (changed && accelerated) {
        const ratio = Math.min(2, 2200 / Math.max(w, h))
        try {
          gpu!.draw(model, view, Math.max(1, Math.round(w * ratio)), Math.max(1, Math.round(h * ratio)))
        } catch {
          gpu?.release()
          gpu = null
          accelerated = false
        }
      }
      const qualityChanged = !accelerated && wasMoving !== moving
      if (changed || qualityChanged) {
        if (!accelerated) {
          software ??= new Software()
          hidden = software.draw(fallback, model, view, moving)
        } else software = undefined
        surface.style.display = accelerated ? 'block' : 'none'
        fallback.style.display = accelerated ? 'none' : 'block'
      }
      if (changed || previous?.xray !== scene.xray) {
        const active = accelerated ? surface : fallback
        active.style.opacity = scene.xray ? '0.6157' : '1'
      }
      if (
        changed ||
        qualityChanged ||
        previous?.selection !== scene.selection ||
        previous.overlay !== scene.overlay ||
        previous.xray !== scene.xray ||
        wasDark !== dark
      ) {
        if (scene.overlay && (scene.selection.kind || scene.selection.intersection) && !hidden) hidden = visibility.build(model, view)
        markers = drawOverlay(overlay, scene, view, hidden ?? (() => false), dark)
      }
      previous = scene
      wasDark = dark
      wasMoving = moving
      return markers
    },
  }
}
