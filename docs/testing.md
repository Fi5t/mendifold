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

Run `go test -count=1 -v -run '^TestReviewGeometry$' .` for the [CLI and desktop regressions](../review_integration_test.go). Check binary refusal and ASCII success in both record orders. Compare both windings inside whole and split enclosures and outside the split enclosure.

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

## Whole-mesh inspection

Run `go test -count=1 ./internal/mesh ./cmd/mendifold ./test -run 'Intersections|Deep|OpenBoundaryGuidance'` to check pair counting, cancellation, original record IDs, refusal details and the standalone CLI. For [IX6](../specs/domains/intersections.md#invariants), require four explicit [CLI test cases](../cmd/mendifold/deep_test.go) that force failure after assessment. Check exit 4, stderr and empty stdout for `--deep` and `--independent-solids` separately in text and JSON. The process tests build their own executable. With `make cli` you can also run

```sh
build/bin/cli/mendifold inspect --deep --json internal/mesh/testdata/fixed.stl
go test ./internal/mesh -run '^$' -bench '^BenchmarkIntersections$' -benchtime=1x -benchmem -count=3
go test . -run '^$' -bench '^BenchmarkDesktopScan$' -benchtime=1x -benchmem -count=3
```

The comparison file exercises a passing edge verdict with more than 100 conflicts. Check the full pair and face counts separately from the capped examples. Repeat on the binary repair from B1, keeping the two inputs distinct. The independent Python function `contact_pairs` in [the fixture checker](../internal/mesh/verify/fixture.py) can check all records of either of these edge-valid files by passing the set of all face indices. The ordinary B1 run checks edited geometry only.

The engine benchmark times already parsed geometry. The desktop benchmark includes parsing the retained snapshot and mapping examples to the drawable view. It excludes initial import, preview generation, webview transfer and drawing. Use the same files, machine and Go toolchain. Compare time and allocations for `parallel` and `parallel-outlier` to isolate the cost of one distant triangle. Check counts and ordered examples against the original exact scan. Use `go test -count=1 -run '^TestDesktopScan' .` for document lifetime, cancellation and CLI parity.

## Shell orientation

Run `go test -count=1 -run 'Orientation|IndependentSolids' ./internal/mesh ./cmd/mendifold .` for the [orientation controls](../specs/domains/shell-orientation.md#invariants). Check that a reversed closed shell still passes edge inspection, nesting withholds a verdict, and CLI v3 matches the source and saved preview. Run `go test ./internal/mesh -run '^$' -bench '^BenchmarkShellOrientation$' -benchmem -benchtime=1x -count=3` for the combined scan cost.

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
node frontend/tests/scan-live.mjs
node frontend/tests/shell-live.mjs
node frontend/tests/guidance-live.mjs
node frontend/tests/hole-live.mjs
node frontend/tests/near-live.mjs
```

The first test saves screenshots under `build/bin/validation/`, including `inspection.png` for the [desktop guide](desktop.md#try-the-desktop-app). It tolerates a specific Wails development overlay exception. The development server can also log an unknown `runtime:ready` message. The second test checks repaint counts, wheel input, extreme zoom, and WebGL context recovery. The third exercises the real Scan bridge, both outline colors, keyboard focus, comparison, Esc, retry and the 100-example limit. It also checks the independent-solids option on both sides, shell navigation, and visibility of an enclosed shell with X-ray on and off. It saves `orientation.png`, `scan-mapping.png` and `scan-small.png` in the same directory.

The fourth test selects shells by pointer and keyboard, checks the outline on WebGL and software surfaces, and verifies framing, contacts, all-flat inputs and independent selections during comparison. It saves `shells.png`. Run `go test -count=1 -run 'TestViewComponents|TestDesktopShellView' ./internal/mesh .` for membership, cancellation, preview and reimport checks.

The fifth test verifies refusal navigation, exact and approximate highlights, text-only recovery, and retry through the real bridge. It saves `guidance.png` and `guidance-region.png`. Run `go test -count=1 -run 'Guidance' ./internal/mesh ./cmd/mendifold .` for CLI and preview parity, stale results, cancellation and destination protection.

The sixth test checks a gear missing one triangle, an obstructed opening and a lossy conversion. It exercises both renderers and saves `hole.png` and `hole-blocked.png`. Run `go test -count=1 -run 'Hole|Fill' ./internal/mesh .` for the [triangular fill controls](../specs/domains/simple-holes.md#invariants).

The seventh test covers nearby boundary vertices, both markers, the 100-example limit, cancellation, work exhaustion, and switching documents. It saves `near-vertices.png` and `near-small.png`. Run `go test -count=1 -run Near ./internal/mesh ./cmd/mendifold .` for the [proximity controls](../specs/domains/near-vertices.md#invariants). Measure sparse and dense scans with `go test -run '^$' -bench '^BenchmarkNearVertices$' -benchmem -benchtime=1x ./internal/mesh`.

On macOS, run the production webview checks in separate temporary windows.

```sh
make frontend
CGO_LDFLAGS='-framework UniformTypeIdentifiers' go run -tags desktop,production app.go desktop_smoke.go
CGO_LDFLAGS='-framework UniformTypeIdentifiers' go run -tags desktop,production app.go viewer_perf.go
```

Keep the smoke-test window visible for the keyboard and pointer checks. The test supplies picker responses and a native drop event, checks shell focus on the original and a separate intersection scan on the preview, and verifies saved bytes. On a two-part model it browses before scanning and compares actual saved copies with the first shell selected and with **Show all**. It also checks that a new model resets the scan, rejecting a tiny model preserves the preview, and a simulated cleanup failure displays a warning with the saved path. After dismissing the open-boundary refusal, preview a fill on a model distinct from earlier saves. Save from Original and compare the entire file with the verified fill candidate. A facet count alone cannot establish byte identity. The smoke test also steps through two nearby pairs and checks that ordinary repair still refuses the seam. The performance harness measures frame intervals. Repeat it with `SOFTWARE=1` for the fallback renderer.

Before release, exercise real native dialogs and file drops on each target OS. Check a Unicode filename, cancellation during loading and preview, a refused repair, and saving while Original is visible. Confirm that an existing destination remains unchanged and that a new copy reopens with the preview's assessment.
