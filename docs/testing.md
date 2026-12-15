# Testing Mendifold

Run commands from the repository root after [installing the build tools](../README.md#build-from-source). Use fresh output paths for repairs.

```sh
make check race
```

`make check` runs Go lint, TypeScript checks, the Go and frontend suites, release script tests, a production frontend build, `go mod tidy -diff`, and `go vet`. The `race` target repeats Go tests with the race detector.

| Focus | Command |
| --- | --- |
| Mesh and CLI packages | `go test -count=1 ./internal/mesh ./cmd/mendifold` |
| Standalone CLI, JSON, exit codes, and independent geometry counts | `go test -count=1 -v ./test` |
| Desktop session and CLI parity | `go test -count=1 .` |
| Frontend state, input, and rendering | `npm test --prefix frontend` |
| Versioning and changelog | `node --test scripts/release.test.mjs` |

The remaining checks run separately. The Python checks use Python 3.8 or newer and its standard library.

## Sample geometry

```sh
MENDIFOLD_RUN_FIXTURES=1 go test -count=1 -v ./internal/mesh -run '^TestFixtureRepair$'
```

Look for the independent JSON report and an explicit `PASS: TestFixtureRepair`. A skipped or unmatched test provides no evidence. To retain the output files and edit ledger, set `MENDIFOLD_FIXTURE_ARTIFACTS` to an existing empty directory.

The test verifies both [fixture hashes](../internal/mesh/fixture_test.go), compares repeated repairs and desktop output, and runs the [Python checker](../internal/mesh/verify/fixture.py) on the serialized geometry. The checker runs synthetic self-tests, reconstructs incidence, validates the edit ledger, and checks contacts involving changed facets independently of Go.

| Model | Triangles | Four-use edges | Vertex contacts |
| --- | ---: | ---: | ---: |
| `broken.stl`, bundled source | 28,192 | 128 | 8 |
| Default binary repair | 28,070 | 0 | 23 |
| `fixed.stl`, comparison only | 28,402 | 0 | 71 |

The sample repair discards 198 faces across 22 patches and replaces 71 faces around 19 edges with 147 triangles. Check for one edge-connected component, zero normal mismatches, and no unexpected contacts involving edited geometry.

The following tolerances apply to this sample independently of the engine's [conversion limits](repair.md#repair-limits).

- Each bounding-box endpoint moves at most 0.003 model units.
- Relative area and signed-volume-sum drift are each at most 0.01%.
- The maximum nearest-surface distance over vertices and face centroids is at most 0.012 model units in each direction. This measures only the sampled points.

## Precision and desktop limits

```sh
make cli
python3 -B test/check_normals.py build/bin/cli/mendifold
MENDIFOLD_RUN_LIMITS=1 go test -count=1 -v . -run '^TestViewerInclusiveLimits$'
```

On Windows append `.exe` to the CLI path. The precision check exercises 84 repairs across permutations, windings, and coordinate scales. It checks 336 normal alignments using rational arithmetic. The desktop test exercises the inclusive byte and triangle limits independently.

## Browser and webview

Install Chrome and add the directory containing `wails` to your path (`GOBIN` or `$(go env GOPATH)/bin`). Start `wails dev -devserver 127.0.0.1:34119`, adding `-tags webkit2_41` on Linux with WebKitGTK 4.1. In a second shell run

```sh
node frontend/tests/live.mjs
node frontend/tests/interaction.mjs
```

The first test saves screenshots under `build/bin/validation/`, including `inspection.png` for the [desktop guide](desktop.md#try-the-desktop-app). It tolerates a specific Wails development overlay exception. The development server can also log an unknown `runtime:ready` message. The second test checks repaint counts, wheel input, extreme zoom, and WebGL context recovery.

On macOS, run the production webview checks in separate temporary windows.

```sh
make frontend
CGO_LDFLAGS='-framework UniformTypeIdentifiers' go run -tags desktop,production app.go desktop_smoke.go
CGO_LDFLAGS='-framework UniformTypeIdentifiers' go run -tags desktop,production app.go viewer_perf.go
```

The smoke test supplies picker responses and a native drop event, then verifies saved bytes. It also checks that rejecting a tiny model preserves the preview and that a simulated cleanup failure displays a warning with the saved path. The performance harness measures frame intervals. Repeat it with `SOFTWARE=1` for the fallback renderer.

Before release, exercise real native dialogs and file drops on each target OS. Check a Unicode filename, cancellation during loading and preview, a refused repair, and saving while Original is visible. Confirm that an existing destination remains unchanged and that a new copy reopens with the preview's assessment.
