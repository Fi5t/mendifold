# Acceptance and traceability

## Context

These are acceptance criteria. A test name points to a place to check, without asserting the test passed. Use the [design](sdd.md) to locate the owning boundary. Record the revision, working-tree changes and build identities for each verification run.

## Engine and command

Use [mesh guards](../domains/mesh.md#configuration) and [process semantics](../contracts/cli-mesh.md#error-propagation) as thresholds. Compare decoded coordinates, oriented triples and independent incidence counts alongside command output.

| ID | Stimulus and expected observation | Evidence path or test |
| --- | --- | --- |
| F1 | Inspect one tetrahedron as binary with a `solid` header and as ASCII with CRLF and exponents, under misleading extensions. Both pass with 4 faces and 6 opposed edges. Also accept mixed-case ASCII keywords in both clients. | `TestMixedCaseASCIIKeywords`, `cmd/mendifold/cli_test.go`, desktop Import |
| F2 | Empty, truncated, excessive declared count, trailing bytes, malformed facet, nonfinite vertex or mismatched footer. Exit 2, diagnostic only on stderr, no artifact. | `TestMalformedEncoding` |
| T1 | Cube missing one quad gives 4 boundary edges. Two closed tetrahedra sharing only one edge give one four-use edge and zero duplicates or degenerates. Both exit 1. | `TestInspectEncodingAndTopology` |
| T2 | Two separated closed tetrahedra and two touching at one point both pass with two edge components. Disconnected links are 0 and 1 respectively. A reversed duplicate and a collinear record on a sound shell count separately. | `cmd/mendifold/cli_test.go`, `internal/mesh/view_test.go` |
| T3 | Intersecting closed shells without shared vertices and a wholly reversed closed tetrahedron can pass edge checks. Neither yields a global orientation or intersection guarantee. | Independent geometry examples and UI copy |
| R1 | Reverse one tetrahedron face and zero its stored normals. Three winding conflicts form one area. Repair restores opposed uses and regenerates normals. Zero normals alone leave edge validity unchanged. | `TestRepairSupportedDefects`, U2 |
| R1 precision | Use a thin ASCII tetrahedron with cancellation in one cross-product component. Find three stored-normal mismatches before repair and zero after. Check preview and saved directions independently and refuse publication after reversing a normal. | `TestIllConditionedNormal`, `TestIllConditionedPreviewAndPublish`, `test/check_normals.py` |
| R2 | Remove a duplicate and flat record while preserving the shell. A tiny tetrahedron sharing only a short overloaded parent edge is pruned when eligible. A detached version survives intact. | `TestRepairSupportedDefects` |
| R3 | Repair already valid separated and vertex-touching shells twice. Canonical oriented facets, relative placement, components and links survive. | `cmd/mendifold/repair_test.go` |
| R4 | Convert both ways and inspect the saved bytes. Make two ASCII positions at 1 and 1 + 1e-10 merge in binary32. Refuse even if closed shells would still pass the edge predicate. | `TestSerializedRepairAndConversion`, `TestPreviewRefusesLossyConversion` |
| R5 | Refuse an open triangle, ambiguous attached shells, a thin oversize patch, a 20-face patch, 23 small patches and violations of each per-parent budget. | `TestRepairRefusals`, `TestPatchGuards`, `TestAggregateDiscardGuard` |
| R5 scale | Uniformly scale ASCII patches across dimensional underflow and overflow. Above-limit individual or aggregate volume ratios still cause refusal. Controls inside both bounds still pass. | `TestPatchVolumeGuardsAcrossScales` |
| R6 | Split four-use edges with two opposed pairs, including multiple edits on one source face. Check ancestry, distinct encoded midpoints and winding. Refuse ties, collisions, 20 edges, 72 touched faces or a new contact despite acceptable displacement. | `internal/mesh/guards_test.go`, independent contact check |
| C1 | A nonexistent input file, existing destination, aliases, dangling symlink or injected publication error give exit 4. Malformed input takes priority over destination preflight. An unusable destination precedes a repair refusal. Race two writers to a free path. One exits 0, the other 4. Reopen one complete file and find no staging names. | `TestCLISafety`, `TestDestinationPrecedesRepair`, `TestPublicationFailureAfterVerification` |
| C1 cleanup | Inject a temporary file removal failure after the exclusive link succeeds. Require exit 0, the normal repaired report with the destination and verified assessment, and a warning on stderr in text and JSON modes. Check the saved bytes and refuse a second write to the same name. | `TestRepairCleanupWarning` |
| C1 arguments | Inspect and repair with an empty argument before or after a valid path, with and without `--`. Require exit 2, stderr only and no destination. A single valid path after `--` succeeds. | `TestEmptyPositionalPath`, `TestValidPathAfterSeparator` |
| C1 version | `--version` alone prints the build identity and exits 0. Extra arguments give exit 2. | `TestCLIVersion`, `make package` |
| C1 stdout | Run a valid repair with a closed stdout reader in both reporting modes. Exit 4 with published path and write error on stderr. The verified copy remains. | `cmd/mendifold/cli_pipe_unix_test.go`, `cmd/mendifold/review_regression_test.go` |
| C2 | With runtime networking unavailable, repeat the same command, build and bytes to distinct destinations. Compare STL bytes and JSON modulo paths. Check help and text output as well. | `test/cli_test.go`, `TestCLIHelpAndText`, B1 |

For every geometric refusal expect exit 3, `unresolved`, an actionable reason, no output path or new file and no desktop Save action for that attempt. For every file operation compare source and pre-existing destination hashes before and after.

## Desktop boundary

Check the [session contract](../contracts/desktop-mesh.md) against the [desktop entry points](../../app.go). Exercise Go with injected pickers and progress callbacks. Exercise the frontend with deferred promises. Repeat actual dialogs and drop in a packaged app.

| ID | Stimulus and expected observation | Evidence path |
| --- | --- | --- |
| D1 | Send identical bytes through Open, Import and native Drop. Require identical mesh views, including point indices and all six finding arrays. Compare the source assessment with CLI JSON `before` and the `binary` flag with `input_format` (`binary` or `ascii`). Add a collinear record to a visible mesh. Total and flat counts rise by one, drawable count stays fixed and the flat record has no filled surface. All-flat input has an empty face array. | `TestDesktopCLIParity`, `internal/mesh/view_test.go`, `app_test.go` |
| D2 | Drop one Unicode path with spaces. Exactly one job loads. Reject replay, forged or superseded tokens, multiple paths, directory, malformed Base64 and malformed STL. Check valid inputs at 24,000,000 bytes and 150,000 records separately, then one above each. Reject coordinates beyond ±1e40 with a CLI alternative. A rejection keeps the old source. Record peak memory and responsiveness at both limits. | `TestViewerInclusiveLimits`, `drop_test.go`, frontend tests and native run |
| D2 range | With a valid preview open, import an ASCII tetrahedron spanning `1e-307` on each axis. Expect a range error with CLI guidance. The previous source and preview remain usable. Accept an extent of `1e-292` and preserve the fallback for coincident points. | `TestViewerExtent`, `TestUnrenderableRangeKeepsSelection`, `desktop_smoke.go` |
| D3 | Start A, cancel, start B. Deliver A progress and success or failure in separate runs while B is pending and after B completes. Only B controls stage, busy state, errors, selection, model and Save target. Cancel just after Go commits A and before the UI receives it. Previous IDs work again. Repeat Cancel and cancel A after B commits. B stays current. | `TestCancelDuringResultDelivery`, `TestCancelDuringWork`, `frontend/tests/inspector.test.tsx` |
| D4 | Change the file on disk after Open. Preview still uses loaded bytes. Reject candidate-as-source, source-as-candidate, old IDs, a candidate superseded while the save dialog is open and an existing target even after Replace. Open returning null and Save returning an empty path preserve the scene and permit retry. | `TestNativeSaveVerifiedSnapshot`, `TestChangedSelectionDuringSave`, native run |
| D4 cleanup | Fail cleanup after linking the reviewed bytes. Save returns the published path and a warning. Show both without prompting a retry. | `TestSaveCleanupWarning`, `frontend/tests/inspector.test.tsx`, `desktop_smoke.go` |
| D5 | For the sample and a repairable non-sample run preserve, ASCII and binary where safe. Compare the preview assessment with CLI JSON `after`. Require byte-identical desktop and CLI output at fresh paths for the same input and format. Reinspect the saved file and match the preview. Open triangle and lossy conversion expose a reason and no new candidate. | `TestDesktopCLIParity`, `TestPreviewReflectsVerifiedBytes`, `TestDroppedOpenSurface`, end-to-end comparison |

## Viewer and comparison

Use the [inspector flow](../domains/inspector.md#flow) and [browser and webview checks](../../docs/testing.md#browser-and-webview). Verify a real canvas and keyboard in addition to rendered markup.

| ID | Stimulus and expected observation | Reference |
| --- | --- | --- |
| U1 | Start empty, open the sample, check automatic fit, binary encoding, 28,192 triangles, 52.232 × 42.757 × 37.598 mm assumed. Problems shows 128 non-manifold edges and 8 contacts. All checks includes passed categories. | [Desktop guide](../../docs/desktop.md#try-the-desktop-app), `frontend/tests/live.mjs` |
| U1 input | Launch at the default URL. Keyboard focus shows a ring. Clicking the canvas clears it. A stationary click or slight pointer jitter away from markers causes no paint. | `desktop_smoke.go`, `frontend/tests/live.mjs`, `frontend/tests/interaction.mjs` |
| U1 rendering | Toggling highlights keeps the mesh intact. A wheel burst accumulates zoom in one frame without uploading geometry. Verify fit, focused edges, maximum zoom, software rendering and recovery after WebGL loss. | `viewer_perf.go`, `frontend/tests/interaction.mjs`, `frontend/tests/viewer.test.tsx` |
| U2 | Select non-manifold edges. Expect 29 areas, 9 edges in the largest, 4 uses each. Click a marker and cycle areas and items. Highlight, coordinates and panel stay synchronized. Nearly coincident findings without common IDs stay separate. A shared-ID chain joins transitively within one kind. | [Area grouping](../../frontend/src/mesh.ts), `frontend/tests/live.mjs` |
| U3 | Locate a tiny ring, focus, switch Highlights and X-ray, step to one edge. Read length and uses, distinguish hidden dashed segments and outlined selection. Orbit, pan, zoom, Fit and repeat with keyboard. Check focus, names, status announcements, both themes and access to actions at minimum window size. | `frontend/tests/live.mjs` (`focused.png`), `frontend/tests/viewer.test.tsx`, native run |
| U4 | Preview the sample. Observe 128 → 0, 8 → 23 and 28,192 → 28,070. Each remaining contact can be focused. On a clean tetrahedron no contact is selected. Exercise unchanged and decreasing counts without a false increase. On refusal, focus a known source finding when available. | `frontend/tests/live.mjs` (`preview.png`), `frontend/tests/inspector.test.tsx` |
| U5 | Start Preview from a focused item. Change the selection, zoom and X-ray while it runs. Record the inspection scene when Preview completes. During comparison, move the camera, switch both ways and compare orientation, target, pan and scale. Selections remain specific to each mesh. Save while showing Original still uses candidate bytes. Back restores the scene recorded at completion and removes Save. | `frontend/tests/inspector.test.tsx`, native run |

## B1 fixture verification

Run [TestFixtureRepair](../../internal/mesh/fixture_test.go) with the [independent Python checker](../../internal/mesh/verify/fixture.py) as described in [Sample geometry](../../docs/testing.md#sample-geometry). The two input files are under `internal/mesh/testdata/`.

| Role | SHA-256 or derivation | Triangles | Four-use edges | Disconnected links |
| --- | --- | ---: | ---: | ---: |
| `broken.stl` | `e4e124b78e04949180d8b99182ee892c72197bb45d9afb148b233710507eeb85` | 28,192 | 128 | 8 |
| `fixed.stl` comparison | `72715330ced5c33fed039f51aafd273f3efb9ea5c09ad06f1190ab80edaeda65` | 28,402 | 0 | 71 |
| Go preview regression | Repair broken input with default binary output | 28,070 | 0 | 23 |

The source also has 42,032 two-use edges. The Go row pins the expected sample behavior. Compute live counts for every input. The comparison file is calibration data. The independent release checks additionally require the following.

- Run the checker self-tests and confirm source rejection. Independently parse serialized output, require edge validity, one edge-connected component, zero stored-normal mismatches and zero unexpected contacts involving changed facets. Match disconnected-link coordinates and the edit ledger to the actual output.
- Check each bounding-box endpoint within 0.003 model units of source. Bound relative total area and signed-volume-sum drift separately by 0.01% using stable sums in a common frame. Sample all vertices and face centroids against the other surface, both directions. Require each maximum ≤ 0.012 model units and record the witnesses.
- Validate localized drift and exact survival outside authorized edits. Reference footprint is 22 patches, 198 discarded faces, 19 residual four-use edges and 71 source faces replaced by 147. Record region measurements and candidate-to-reference comparisons. Compare repeat and re-repair bytes.

## Verification procedure

Run from the repository root with the [testing prerequisites](../../docs/testing.md) installed. Use distinct temporary destinations for filesystem checks. The [Makefile](../../Makefile) supplies the platform-specific desktop build flags.

```sh
make check race
make desktop
make cli
python3 -B test/check_normals.py build/bin/cli/mendifold
MENDIFOLD_RUN_LIMITS=1 go test -count=1 -v . -run '^TestViewerInclusiveLimits$'
MENDIFOLD_RUN_FIXTURES=1 go test -count=1 -v ./internal/mesh -run '^TestFixtureRepair$'
```

On Windows append `.exe` to the CLI path. For R1 precision require 84 repairs and 336 positive alignments. For D2 require `PASS: TestViewerInclusiveLimits` with both byte and triangle cases.

For B1 require both `PASS: TestFixtureRepair` and the independent JSON report. A skipped or unmatched test, missing input or changed hash supplies no fixture evidence. Set `MENDIFOLD_FIXTURE_ARTIFACTS` to an existing empty directory before running B1 to retain outputs and the edit ledger.

Record checker, compiler and build identities, hashes, commands, actual exit codes, measurements and screenshots or observations for native cases. State which checks were blocked, skipped or performed with doubles.

## Invariants

- Each verdict identifies the input, build, expected observation and actual evidence.
- The independent checker evaluates saved bytes and the edit ledger separately from production predicates.

## Anti-Patterns

- A green unit suite can skip B1 and cannot establish native dialog or drop behavior.
- A screenshot count from another slicer cannot replace the measured edge histogram.
- Sampled distances bound those samples only. Edited-contact checks cover pairs involving edits only.
