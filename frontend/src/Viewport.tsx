import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import type { PointerEvent } from 'react'
import { Icon } from './Icon'
import type { Inspector } from './inspector'
import { clamp, fit, number, zoomBy } from './mesh'
import type { Camera, Scene } from './mesh'
import { pickComponent, projection } from './projection'
import { renderer } from './renderer'
import { hitTest, keyboard } from './viewer'
import type { Marker } from './viewer'

interface Drag {
  id: number
  x: number
  y: number
  pan: boolean
  moved: boolean
  initial: Camera
  document: string
}

function ZoomLevel({ ui }: { ui: Inspector }) {
  const value = useSyncExternalStore(ui.subscribe, () =>
    Math.round((ui.snapshot().scene?.camera.z ?? 1) * 100)
  )
  return <span id="scale">{number(value)}%</span>
}

export function Viewer({ ui, scene, dark }: { ui: Inspector; scene: Scene; dark: boolean }) {
  const { overlay, xray } = scene
  const canvas = useRef<HTMLCanvasElement>(null)
  const markers = useRef<Marker[]>([])
  const surface = useRef<HTMLCanvasElement>(null)
  const fallback = useRef<HTMLCanvasElement>(null)
  const drag = useRef<Drag | null>(null)
  const [renderError, setRenderError] = useState(false)
  const requestDraw = useRef(() => {})
  const theme = useRef(dark)
  const interacting = useRef(() => {})

  useEffect(() => {
    const element = canvas.current!
    let frame = 0,
      timer = 0,
      moving = false,
      failed = false
    const schedule = () => {
      if (frame) return
      frame = requestAnimationFrame(() => {
        frame = 0
        const current = ui.snapshot().scene
        if (!current) return
        try {
          markers.current = display.paint(current, theme.current, moving)
          if (failed) {
            failed = false
            setRenderError(false)
          }
        } catch {
          markers.current = []
          if (!failed) {
            failed = true
            setRenderError(true)
          }
        }
      })
    }
    const display = renderer(surface.current!, fallback.current!, element, schedule)
    requestDraw.current = schedule
    interacting.current = () => {
      moving = true
      clearTimeout(timer)
      timer = window.setTimeout(() => {
        moving = false
        schedule()
      }, 120)
    }
    const observer = new ResizeObserver(schedule)
    observer.observe(element)
    let shown = ui.snapshot().scene
    const unsubscribe = ui.subscribe(() => {
      const next = ui.snapshot().scene
      if (next !== shown) {
        shown = next
        schedule()
      }
    })
    schedule()
    return () => {
      unsubscribe()
      observer.disconnect()
      cancelAnimationFrame(frame)
      clearTimeout(timer)
      display.dispose()
    }
  }, [ui])
  useEffect(() => {
    theme.current = dark
    requestDraw.current()
  }, [dark])

  useEffect(() => {
    const element = canvas.current!
    function wheel(e: WheelEvent) {
      const scene = ui.snapshot().scene
      if (!scene) return
      e.preventDefault()
      const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? element.clientHeight : 1
      if (!e.deltaY) return
      const factor = Math.exp(-clamp(e.deltaY * unit, -120, 120) * 0.003)
      interacting.current()
      ui.updateScene({
        camera: zoomBy(
          scene.camera,
          factor,
          e.offsetX - element.clientWidth / 2,
          e.offsetY - element.clientHeight / 2
        ),
      })
    }
    function keydown(e: KeyboardEvent) {
      if (e.target instanceof HTMLSelectElement || e.target instanceof HTMLInputElement) return
      if (e.target !== element && !['x', 'f'].includes(e.key.toLowerCase())) return
      const scene = ui.snapshot().scene
      if (!scene) return
      if ((e.key === '[' || e.key === ']') && !e.altKey && !e.metaKey && !e.ctrlKey) {
        e.preventDefault()
        ui.stepComponent(e.key === ']' ? 1 : -1)
        return
      }
      const change = keyboard(scene, e)
      if (change) {
        e.preventDefault()
        ui.updateScene(change)
      }
    }
    element.addEventListener('wheel', wheel, { passive: false })
    window.addEventListener('keydown', keydown)
    return () => {
      element.removeEventListener('wheel', wheel)
      window.removeEventListener('keydown', keydown)
    }
  }, [ui])

  function pointerDown(e: PointerEvent<HTMLCanvasElement>) {
    if (!e.isPrimary) return
    e.currentTarget.focus({ preventScroll: true })
    e.currentTarget.setPointerCapture(e.pointerId)
    drag.current = {
      moved: false,
      id: e.pointerId,
      x: e.clientX,
      y: e.clientY,
      pan: e.shiftKey || e.button !== 0,
      document: scene.model.id,
      initial: ui.snapshot().scene!.camera,
    }
  }
  function pointerMove(e: PointerEvent<HTMLCanvasElement>) {
    const gesture = drag.current
    if (!gesture || e.pointerId !== gesture.id || gesture.document !== scene.model.id) return
    const dx = e.clientX - gesture.x,
      dy = e.clientY - gesture.y,
      initial = gesture.initial
    if (!gesture.moved && dx * dx + dy * dy < 25) return
    gesture.moved = true
    interacting.current()
    ui.updateScene({
      camera: gesture.pan
        ? { ...initial, x: initial.x + dx, y: initial.y + dy }
        : { ...initial, az: initial.az - dx * 0.008, el: initial.el + dy * 0.008 },
    })
  }
  function pointerUp(e: PointerEvent<HTMLCanvasElement>) {
    const gesture = drag.current
    if (!gesture || e.pointerId !== gesture.id) return
    drag.current = null
    const current = ui.snapshot().scene
    if (
      !current ||
      current.model.id !== gesture.document ||
      gesture.pan ||
      gesture.moved ||
      Math.hypot(e.clientX - gesture.x, e.clientY - gesture.y) >= 5
    )
      return
    const rect = e.currentTarget.getBoundingClientRect()
    const x = e.clientX - rect.left,
      y = e.clientY - rect.top
    const kind = current.selection.kind
    if (current.overlay && kind) {
      const index = hitTest(markers.current, x, y)
      if (index !== null) {
        ui.select(kind, index)
        return
      }
    }
    const view = projection(current.camera, rect.width, rect.height)
    const component = pickComponent(current.model, view, x, y)
    if (component !== undefined) ui.selectComponent(component)
  }
  return (
    <>
      <canvas id="surface" aria-hidden="true" ref={surface} />
      <canvas id="fallback" aria-hidden="true" ref={fallback} />
      <canvas
        tabIndex={0}
        id="view"
        ref={canvas}
        onPointerDown={pointerDown}
        onPointerMove={pointerMove}
        onPointerUp={pointerUp}
        onLostPointerCapture={() => {
          drag.current = null
        }}
        onPointerCancel={() => {
          drag.current = null
        }}
        onContextMenu={(e) => e.preventDefault()}
        aria-label="3D model. Orbit with arrow keys, Shift and arrows to pan, plus and minus to zoom, F to fit, X for X-ray. Click a face or use the bracket keys to select a shell."
      />
      {renderError && (
        <div className="render-error" role="alert">
          Cannot display this mesh. Try fitting the model or reducing the window size.
        </div>
      )}
      <div className="tools" id="display" role="group" aria-label="Display options">
        <button id="overlay" aria-pressed={overlay} onClick={() => ui.updateScene({ overlay: !overlay })}>
          <Icon name="edge" />
          Highlights
        </button>
        <div className="divider" />
        <button
          id="xray"
          aria-pressed={xray}
          title="Show hidden locations with dashed outlines (X)"
          onClick={() => ui.updateScene({ xray: !xray })}
        >
          <Icon name="layers" />
          X-ray
        </button>
      </div>
      <div id="hint">Click a shell　·　Drag to orbit　·　Scroll to zoom</div>
      <div className="tools" id="zoom" role="group" aria-label="Zoom controls">
        <button
          aria-label="Zoom out"
          onClick={() => ui.updateScene({ camera: zoomBy(ui.snapshot().scene!.camera, 1 / 1.4) })}
        >
          <Icon name="minus" />
        </button>
        <ZoomLevel ui={ui} />
        <button
          aria-label="Zoom in"
          onClick={() => ui.updateScene({ camera: zoomBy(ui.snapshot().scene!.camera, 1.4) })}
        >
          <Icon name="plus" />
        </button>
        <div className="divider" />
        <button
          id="fit"
          title="Fit model (F)"
          aria-label="Fit model"
          onClick={() => ui.updateScene({ camera: fit(scene.model) })}
        >
          <Icon name="fit" />
        </button>
      </div>
    </>
  )
}
