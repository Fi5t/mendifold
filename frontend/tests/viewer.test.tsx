import test from 'node:test'
import assert from 'node:assert/strict'
import { fit, prepare, zoomBy } from '../src/mesh'
import { clipSegment, drawOverlay, hitTest, keyboard } from '../src/viewer'
import { projection, Visibility } from '../src/projection'
import { Software } from '../src/software'

function fixture() {
  const model = prepare({
    id: 'mesh',
    name: 'contact.stl',
    mesh: {
      points: [
        [-1, 0, -1],
        [1, 0, -1],
        [0, 0, 1],
        [0, -1, 0],
        [0, 1, 0],
      ],
      component_ids: [0],
      faces: [{ ids: [0, 1, 2], normal: [0, -1, 0] }],
      count: 1,
      binary: true,
      groups: {
        contact: [{ ids: [3] }, { ids: [4] }],
        flat: [],
        open: [],
        duplicate: [],
        winding: [],
        multi: [],
      },
      assessment: { edge_valid: true },
    },
  })
  const camera = { ...fit(model), az: 0, el: 0 }
  const scene = {
    model,
    camera,
    xray: false,
    overlay: true,
    selection: { kind: 'contact' as const, area: 0, edge: null },
  }
  const dashes: number[][] = []
  const labels: string[] = []
  const context = {
    setTransform() {},
    clearRect() {},
    createImageData(w: number, h: number) {
      return { width: w, height: h, data: new Uint8ClampedArray(w * h * 4) }
    },
    putImageData() {},
    scale() {},
    beginPath() {},
    moveTo() {},
    lineTo() {},
    stroke() {},
    arc() {},
    roundRect() {},
    fill() {},
    setLineDash(dash: number[]) {
      if (dash.length) dashes.push(dash)
    },
    measureText() {
      return { width: 64 }
    },
    fillText(text: string) {
      labels.push(text)
    },
  }
  const canvas = {
    clientWidth: 200,
    clientHeight: 200,
    getContext: () => context,
  } as unknown as HTMLCanvasElement
  return { canvas, scene, dashes, labels }
}

test('clip extreme zoom to the visible interval and interpolate its depth', () => {
  const [a, b] = clipSegment([-1e8, 20, -2e8], [1e8, 20, 2e8], 200, 100)!
  assert.ok(Math.abs(a[0]) < 1e-6 && Math.abs(b[0] - 200) < 1e-6)
  assert.ok(Math.abs(a[2]) < 1e-6 && Math.abs(b[2] - 400) < 1e-6)
  assert.equal(clipSegment([-1, 0, 0], [-1, 100, 0], 200, 100), null)
  assert.deepEqual(clipSegment([50, 20, 4], [50, 20, 6], 200, 100), [
    [50, 20, 4],
    [50, 20, 6],
  ])
})

test('depth visibility is two-sided at maximum zoom with a two CSS pixel bias', () => {
  const { scene } = fixture()
  scene.camera.z = 1e6
  for (const ids of [
    [0, 1, 2],
    [2, 1, 0],
  ]) {
    scene.model.faces[0].ids = ids
    const view = projection(scene.camera, 200, 200)
    const hidden = new Visibility().build(scene.model, view)
    assert.equal(hidden([100, 100, -3]), true)
    assert.equal(hidden([100, 100, -2]), false)
    assert.equal(hidden([100, 100, 3]), false)
    assert.equal(hidden([202, 100, -5]), false)
  }
})

test('software rendering reuses buffers and tests marker visibility against the rendered depth', () => {
  const { canvas, scene } = fixture()
  const software = new Software()
  const ctx = canvas.getContext('2d')!
  const images: ImageData[] = []
  ctx.putImageData = (image: ImageData) => {
    images.push(image)
  }
  for (const moving of [true, true, false]) {
    const view = projection(scene.camera, 200, 200)
    const hidden = software.draw(canvas, scene.model, view, moving)
    assert.equal(hidden([100, 100, -3]), true)
    assert.equal(hidden([100, 100, 3]), false)
    assert.equal(hidden([0, 0, -3]), false)
  }
  assert.equal(images[0], images[1])
  assert.notEqual(images[0], images[2])
})

test('hidden vertex is suppressed until X-ray, then shown dashed. Overlay off removes hit targets', () => {
  const { canvas, scene, dashes, labels } = fixture()
  const view = projection(scene.camera, 200, 200)
  const hidden = new Visibility().build(scene.model, view)
  const draw = (dark: boolean) => drawOverlay(canvas, scene, view, hidden, dark)
  assert.equal(draw(false).length, 1)
  assert.ok(labels.includes('Vertex 01'))
  assert.equal(dashes.length, 0)
  scene.xray = true
  assert.equal(draw(true).length, 2)
  assert.ok(dashes.length > 0)
  scene.overlay = false
  assert.equal(draw(true).length, 0)
})

test('marker picking requires a nearby target and selects the nearest one', () => {
  const targets = [
    { x: 40, y: 30, i: 1 },
    { x: 50, y: 30, i: 2 },
  ]
  assert.equal(hitTest(targets, 49, 29), 2)
  assert.equal(hitTest(targets, 12, 15), null)
})

test('keyboard orbit, pan, zoom, X-ray, fit and modifier safety', () => {
  const { scene } = fixture()
  const key = (key: string, shiftKey = false, ctrlKey = false) =>
    keyboard(scene, { key, shiftKey, ctrlKey, metaKey: false, altKey: false })
  assert.ok(key('ArrowRight')!.camera!.az > 0)
  assert.ok(key('ArrowDown', true)!.camera!.y > 0)
  assert.equal(key('+')!.camera!.z, 1.25)
  assert.equal(key('-')!.camera!.z, 0.8)
  assert.equal(key('x')!.xray, true)
  assert.deepEqual(key('F')!.camera, fit(scene.model))
  assert.equal(key('x', false, true), null)
  assert.equal(key('Tab'), null)
  assert.equal(scene.camera.z, 1)
  const zoom = zoomBy(scene.camera, 2, 20, -10)
  assert.deepEqual([zoom.x, zoom.y], [-20, 10])
})
