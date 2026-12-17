import assert from 'node:assert/strict'

export async function dropMesh(page, name, triangles) {
  const facets = triangles.map(
    (face) =>
      'facet normal 0 0 0 outer loop ' +
      face.map((p) => 'vertex ' + p.join(' ')).join(' ') +
      ' endloop endfacet'
  )
  await page.evaluate(
    ({ name, data }) => {
      const transfer = new DataTransfer()
      transfer.items.add(new File([data], name))
      window.dispatchEvent(new DragEvent('drop', { dataTransfer: transfer }))
    },
    { name, data: ['solid', ...facets, 'endsolid'].join('\n') }
  )
  await page.getByText(name, { exact: true }).waitFor()
  assert.match(await page.locator('.intersections').innerText(), /Not scanned/)
}

export function ring(x, radius, teeth) {
  const slices = Array.from({ length: teeth * 4 }, (_, i) => {
    const a = (2 * Math.PI * i) / (teeth * 4)
    const point = (r, h) => [x + r * Math.cos(a), r * Math.sin(a), h]
    const outer = radius + (i % 4 < 2 ? 0 : 1.6)
    return [point(outer, 0), point(outer, 5), point(radius * 0.45, 5), point(radius * 0.45, 0)]
  })
  return slices.flatMap((slice, i) => {
    const next = slices[(i + 1) % slices.length]
    return slice.flatMap((a, j) => {
      const k = (j + 1) % slice.length
      return [
        [a, next[j], next[k]],
        [a, next[k], slice[k]],
      ]
    })
  })
}

export const tetra = (n) => {
  const a = [n, n, n],
    b = [n + 4, n, n],
    c = [n, n + 4, n],
    d = [n, n, n + 4]
  return [
    [a, c, b],
    [a, b, d],
    [c, a, d],
    [b, c, d],
  ]
}
