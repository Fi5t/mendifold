import test from 'node:test'
import assert from 'node:assert/strict'
import { fit, prepare } from '../src/mesh'
import { projection } from '../src/projection'
import { Software } from '../src/software'

test('software renderer tints selected faces and exposes a hidden shell only with X-ray', () => {
  const points = [
    [-1, -1, 0],
    [1, -1, 0],
    [0, 1, 0],
  ]
  const model = prepare({
    id: 'test',
    name: 'parallel.stl',
    mesh: {
      points: [...points, ...points.map(([x, y]) => [x, y, 1])],
      count: 2,
      binary: false,
      component_ids: [0, 1],
      faces: [
        [0, 1, 2],
        [3, 4, 5],
      ].map((ids) => ({ ids, normal: [0, 0, 1] })),
      groups: { multi: [], open: [], winding: [], duplicate: [], flat: [], contact: [] },
      assessment: { edge_valid: false },
    },
  })
  const view = projection({ ...fit(model), az: 0, el: Math.PI / 2 }, 100, 100)
  const renderer = new Software()
  let pixels: Uint8ClampedArray
  const canvas = {
    getContext: () => ({
      createImageData(width: number, height: number) {
        pixels = new Uint8ClampedArray(width * height * 4)
        return { width, height, data: pixels }
      },
      putImageData() {},
    }),
  } as unknown as HTMLCanvasElement
  function tinted(shell?: number[], xray = false) {
    renderer.draw(canvas, model, view, false, shell, xray)
    const k = 4 * (100 * 200 + 100)
    assert.equal(pixels[k + 3], 255)
    return pixels[k] > pixels[k + 2]
  }
  assert.ok(tinted([1]))
  const outline = () =>
    pixels.some((r, i) => i % 4 === 0 && r === 255 && pixels[i + 1] === 214 && pixels[i + 2] === 87)
  assert.ok(outline(), 'visible shell has a gold silhouette')
  assert.ok(!tinted([0]))
  assert.ok(!outline(), 'occluded faces have no outline')
  assert.ok(tinted([0], true))
  assert.ok(!tinted())
})
