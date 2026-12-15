// Injected by viewer_perf.go. Measure delivered frames, including the time
// spent waiting on the compositor, with a fixed number of inputs per burst.
void (async () => {
  const report = (...args) => window.runtime.EventsEmit('timings', ...args)
  const find = (selector) => document.querySelector(selector)
  const frame = () => new Promise((resolve) => requestAnimationFrame(() => resolve(performance.now())))
  const until = async (predicate) => {
    const start = performance.now()
    while (!predicate()) {
      if (performance.now() - start > 8000) throw Error(document.body.innerText.slice(0, 200))
      await frame()
    }
  }
  if (window.forceSoftware) {
    const original = HTMLCanvasElement.prototype.getContext
    HTMLCanvasElement.prototype.getContext = function (type, ...args) {
      return type.startsWith('webgl') ? null : original.call(this, type, ...args)
    }
  }
  await until(() => find('#demo') || find('#view'))
  if (find('#demo') && !find('#demo').disabled) find('#demo').click()
  await until(() => find('#view') && find('#repair'))
  const canvas = find('#view')
  const rect = canvas.getBoundingClientRect()
  let paints = 0,
    uploads = 0
  const count = (type, method, record) => {
    const original = type.prototype[method]
    type.prototype[method] = function (...args) {
      record()
      return original.apply(this, args)
    }
  }
  count(CanvasRenderingContext2D, 'putImageData', () => paints++)
  if (window.WebGL2RenderingContext) {
    count(WebGL2RenderingContext, 'drawArrays', () => paints++)
    count(WebGL2RenderingContext, 'bufferData', () => uploads++)
  }
  const zoom = (deltaY) =>
    canvas.dispatchEvent(
      new WheelEvent('wheel', {
        deltaY,
        cancelable: true,
        clientX: rect.left + rect.width / 2,
        clientY: rect.top + rect.height / 2,
      })
    )
  async function measure(label) {
    for (let i = 0; i < 5; i++) await frame()
    const times = []
    const before = uploads
    let start = await frame()
    for (let i = 0; i < 24; i++) {
      for (let j = 0; j < 3; j++) zoom(i < 12 ? -2 : 2)
      const end = await frame()
      times.push(end - start)
      start = end
    }
    times.sort((a, b) => a - b)
    report(
      label,
      'median ms',
      times[12].toFixed(1),
      'p95 ms',
      times[22].toFixed(1),
      'uploads',
      uploads - before
    )
    if (uploads !== before) throw Error('wheel reuploaded geometry')
  }
  await measure('fit')
  find('#fit').click()
  find('#loc + button').click()
  find('#pane details summary').click()
  await until(() => find('#focusEdge'))
  find('#focusEdge').click()
  await measure('edge')
  find('[aria-label="Next edge"]').click()
  await measure('tiny edge')
  report('zoom', find('#scale').textContent, 'surface paints', paints)
  if (!paints || find('.render-error')) throw Error('No surface')
})().then(
  () => window.runtime.EventsEmit('finished', 'ok'),
  (e) => window.runtime.EventsEmit('finished', String(e))
)
