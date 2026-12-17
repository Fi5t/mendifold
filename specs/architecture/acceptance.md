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
| R4 volume | Convert the two widely separated outward tetrahedra in both record orders. Binary rounding loses about 4.63% of the signed volume. Require exit 3 and no file in v1 and v4, `convert/measure_drift` in v4 and guided preview, and no savable candidate. Preserving ASCII succeeds. Separately check that a zero planned sum permits only zero drift. | [TestReviewGeometry/volume](../../review_integration_test.go), [conversion rule](../domains/mesh.md#invariants) |
| R5 | Refuse an open triangle, ambiguous attached shells, a thin oversize patch, a 20-face patch, 23 small patches and violations of each per-parent budget. | `TestRepairRefusals`, `TestPatchGuards`, `TestAggregateDiscardGuard` |
| R5 scale | Uniformly scale ASCII patches across dimensional underflow and overflow. Above-limit individual or aggregate volume ratios still cause refusal. Controls inside both bounds still pass. | `TestPatchVolumeGuardsAcrossScales` |
| R6 | Split four-use edges with two opposed pairs, including multiple edits on one source face. Check ancestry, distinct encoded midpoints and winding. Refuse ties, collisions, 20 edges, 72 touched faces or a new contact despite acceptable displacement. | `internal/mesh/guards_test.go`, independent contact check |
| C1 | A nonexistent input file, existing destination, aliases, dangling symlink or injected publication error give exit 4. Malformed input takes priority over destination preflight. An unusable destination precedes a repair refusal. Race two writers to a free path. One exits 0, the other 4. Reopen one complete file and find no staging names. | `TestCLISafety`, `TestDestinationPrecedesRepair`, `TestPublicationFailureAfterVerification` |
| C1 cleanup | Inject a temporary file removal failure after the exclusive link succeeds. Require exit 0, the normal repaired report with the destination and verified assessment, and a warning on stderr in text and JSON modes. Check the saved bytes and refuse a second write to the same name. | `TestRepairCleanupWarning` |
| C1 arguments | Inspect and repair with an empty argument before or after a valid path, with and without `--`. Require exit 2, stderr only and no destination. A single valid path after `--` succeeds. | `TestEmptyPositionalPath`, `TestValidPathAfterSeparator` |
| C1 version | `--version` alone prints the build identity and exits 0. Extra arguments give exit 2. | `TestCLIVersion`, `make package` |
| C1 stdout | Run a valid repair with a closed stdout reader in both reporting modes. Exit 4 with published path and write error on stderr. The verified copy remains. | `cmd/mendifold/cli_pipe_unix_test.go`, `cmd/mendifold/review_regression_test.go` |
| C2 | With runtime networking unavailable, repeat the same command, build and bytes to distinct destinations. Compare STL bytes and JSON modulo paths. Check help and text output as well. | `test/cli_test.go`, `TestCLIHelpAndText`, B1 |

For a geometric refusal require an actionable reason, no new file and no desktop Save action for that attempt. CLI repair returns exit 3, `unresolved` and no output path. For every file operation compare source and pre-existing destination hashes before and after.

## Mesh improvements

Each linked domain defines the cases for its ID prefix. Rows with a client or engine scope specify required behavior. Planned and research cases describe how to evaluate future work.

| Domain | Scope | Discriminating checks |
| --- | --- | --- |
| [IX](../domains/intersections.md) | Engine, CLI and desktop | IX1–IX5 cover [crossings, skipped records and full counts](../../internal/mesh/intersections_test.go) and [CLI compatibility](../../test/deep_test.go). For IX6 require engine cancellation and [CLI failure tests](../../cmd/mendifold/deep_test.go) after assessment in text and JSON. IX7–IX8 cover the [desktop scan](#desktop-boundary). IX9 checks [exactness and performance](#verification-procedure). |
| [RG](../domains/repair-guidance.md#invariants) | Engine, CLI and desktop | [ADR 005](../decisions/005-repair-guidance.md). Check [RG1–RG6](#repair-guidance) for source attribution, keyboard recovery, fallback and stale jobs. Retain R4–R6, D3, D5 and U4. |
| [SO](../domains/shell-orientation.md#invariants) | Opt-in engine, CLI and desktop | [ADR 004](../decisions/004-independent-solids.md). SO1–SO2 check reversal and record membership. SO3–SO4 withhold verdicts for nesting, defects and contact. Compare both windings inside whole and split enclosures and in isolation under [TestReviewGeometry/enclosure](../../review_integration_test.go). SO5 checks sign reliability. See [engine](../../internal/mesh/orientation_test.go), [CLI](../../cmd/mendifold/orientation_test.go) and [desktop checks](#desktop-boundary). |
| [SV](../domains/shell-view.md#invariants) | Desktop view and inspector | SV1–SV3 compare [face membership](../../internal/mesh/components_view_test.go) and [bridge JSON](../../shell_view_integration_test.go) on vertex contact, a four-use edge, duplicates and flats. SV4–SV5 check [interaction and preservation](#viewer-and-comparison). |
| [SH](../domains/simple-holes.md#invariants) | Engine and explicit desktop preview | [ADR 006](../decisions/006-triangular-fill.md). Check [SH1–SH7](#triangular-fill) for a single selected triangle, exact preservation, obstruction, Save and cancellation. Retain R5 and RG1. |
| [NV](../domains/near-vertices.md#invariants) | Experimental opt-in engine, CLI and desktop | [ADR 007](../decisions/007-near-vertices.md). Check [NV1–NV5](#near-vertices) for local scale, exact identity, navigation and complete counts. Retain R4, U2 and D3–D5. |

For [SO1–SO5](../domains/shell-orientation.md#invariants) compare ordinary inspection (v1), `--deep` alone (v2), `--independent-solids` alone and both flags together (identical v3). Check these [command guarantees](../contracts/cli-mesh.md#data-flow-across-boundary) alongside IX5–IX6.

- Compare v2 with v3 after removing `shells` and normalizing only the version. Check the edge verdict and exit on valid and invalid inputs. Require a nonblank reason on every shell and agreement between text and JSON verdicts. Ordinary repair remains v1. Compare oriented facets under R1 and R3.
- Repeated or valued `--independent-solids`, or use on repair, gives exit 2, stderr only and no file. A failed scan gives exit 4 with empty stdout. Cancel `Input.InspectSolids` before and during inspection. Require a context error and discard partial results.

## Near vertices

Compare the [engine](../../internal/mesh/near_test.go) with independent exact enumeration and check the [CLI](../../cmd/mendifold/near_test.go) and [bridge](../../near_integration_test.go) against the same decoded inputs within desktop limits. Compare every field of [CLI v5](../contracts/cli-mesh.md#near-vertices) `near_vertices` with [ScanNear](../contracts/desktop-mesh.md#near-vertices). Keep the [original scale sweep](../research-mesh.md#proximity-depends-on-feature-scale-and-encoding) as an engine and CLI check.

| ID | Stimulus and expected observation |
| --- | --- |
| NV1 | At each [test scale](../domains/near-vertices.md#invariants) include equality and exclude the next larger float. At unit scale add a nonzero orthogonal component to an exact tie so the displayed length still rounds to the threshold. Exclude it. With a two-use incident edge of length 1/8 and other incident lengths ≥ 1, include `d = 2^-23` and exclude `2^-22`. Exercise overflowing scale and underflowing ratio separately. Only the affected field is null. |
| NV2 | Use triangles `(0,0,0) (1,0,0) (0,1,0)` and `(0,0,d) (-1,0,d) (0,-1,d)` with `d = 2^-20`. Require six boundary IDs and one cross-component pair `[0,3]` with scale 1. Move across a partition, reorder, prepend a flat through both tips and add a remote part. Remap IDs and compare original pairs. Exclude flat-only vertices, exact repeats, adjacent pairs and vertices with no single-use edge. |
| NV3 | Label identical geometry a split seam and an intentional clearance. Expect identical measurements and no change to U2 grouping, repair, fill or Save. At gap `2^-22`, match sites at `y = 0, 1, 2`. Replace the middle vertex on one side by vertices at `0.5` and `1.5`. Only the two ends match. Check focus and clearing below. |
| NV4 | Use two unit-scale triangles with tips at `1` and `1 + 2^-25`. Expect six boundary IDs and one pair in ASCII, five and zero in independently rounded binary32. On otherwise valid closed shells with those tips, require R4 refusal for the same merge. |
| NV5 | Stack 17 identical unit right triangles in parallel planes spaced `2^-25` apart. Require 51 boundary vertices, 408 pairs and exactly the first 100 examples by ascending ID tuples on every run. Exhaust the search budget separately and require an incomplete error suggesting a smaller mesh. Cancel before and during work and require the context error. Both errors return `Proximity{}` and no client report. |

- For each of plain, deep, independent solids and both flags, add `--near-vertices` before or after the path. Only the version and added object differ. Check advisory text against JSON. NV2 exits 1. A sound tetrahedron exits 0 with zero boundary vertices, zero pairs and `[]`. Repeated, valued or repair use exits 2. Incomplete inspection exits 4. Require empty stdout and a diagnostic on stderr for both errors. Retain v1–v4 without the flag.
- Exercise [state](../../frontend/tests/near.test.tsx), [controls](../../frontend/tests/near-panel.test.tsx) and [keyboard navigation](../domains/inspector.md#nearby-vertices). Check unrequested, running, retryable failure and cancellation separately from completed zero. Reject wrong documents, positions, counts, duplicate or adjacent pairs and invalid measurements. Repeat D3 with reused point IDs, switch sides during work and retry. Verify independent intersection results and unchanged verified bytes under D5.
- On open boundaries check zero, one and capped results. In the [live viewer](../../frontend/tests/near-live.mjs) compare active IDs, positions, measurements or unavailable text and both markers during Focus, Previous, Next and Back to checks. Check wrapping, subpixel gaps and restoration of the finding and shell. A closed model has no nearby vertex controls.

## Repair guidance

Use [the six cases](../domains/repair-guidance.md#invariants) with [engine guards](../../internal/mesh/guidance_refusal_test.go), [CLI arguments](../../cmd/mendifold/guidance_test.go) and [CLI and bridge integration](../../guidance_integration_test.go). Compare [guided preview](../contracts/desktop-mesh.md#guided-preview) with [guided repair](../contracts/cli-mesh.md#repair-guidance) for identical bytes and format.

- Under R5 and R6, compare a patch with ambiguous ownership and a tied radial pairing against unambiguous controls. Require `patch_ownership` and `ambiguous_pairing` at the original attachment and shared edge respectively. Check the score tolerance and the text fallback for aggregate limits. Keep existing outcomes and B1 budgets.
- Run repair in text and JSON modes, each with and without `--guidance`. Expect the same readable refusal and exit 3, `unresolved`, no output file and unchanged input. Ordinary JSON stays v1. Guided JSON alone uses v4 and adds `refusal` on refusal. Compare all ordinary fields except the version. Check the last completed `after` or null and `output: null`. Neither text run emits JSON.
- Repeat with a safe input and fresh destinations. Require exit 0, byte-identical repairs and no `refusal` key in either v1 or v4. Preserve v2 and v3 inspection cases. Test `--guidance` before and after the input, invalid use on inspect, duplicate and valued forms. Invalid flags give exit 2 with stderr only and no artifact. Retain C1 error precedence and exit 4 for I/O.
- Require the correct `source` and exactly one branch in guided results. Compare structured refusals field by field. Compare legacy Preview errors with `reason`. A refusal offers no Save. Try an earlier candidate ID after refusal on the same source. Reject it before the dialog. Retry safely and check a fresh candidate ID and D5 byte parity.

Exercise [inspector state](../../frontend/tests/guidance.test.tsx), [panel rendering](../../frontend/tests/guidance-panel.test.tsx) and the [live viewer](../../frontend/tests/guidance-live.mjs). Repeat keyboard and highlight checks in the desktop webview. Use Tab and Enter or Space for focus, Previous, Next and dismissal. Check accessible names, visible keyboard focus, announced location and position, wrapping and return to ordinary inspection. Verify the active highlight at compact size in both themes, with WebGL and the software fallback.

| ID | Discriminating observation |
| --- | --- |
| RG1 | Keep [TestOpenBoundaryGuidance](../../internal/mesh/guidance_test.go). With zero source boundary edges, require “Only one face remains on this edge after cleanup.” Match original record 1 and both exact endpoints in text and structured evidence. |
| RG2 | Start on an unrelated selection. Refusal leaves it and the camera in place. Focus frames only the isolated edge with Highlights and X-ray, including when flat records precede it. Dismiss restores the previous finding and shell. |
| RG3 | In the integration fixture, compare the two distinct point triples on records 2 and 5 before binary rounding. Step to each, read full precision and retry in the original encoding. |
| RG4 | Check approximate regions 0 and 1 and the exact obstacle face. The [engine fixture](../../internal/mesh/guidance_contact_test.go) and integration case use face 11. The live viewer fixture uses face 8. Match each highlight to its own input. |
| RG5 | All-flat input gives an explanation, action and `locations: []`. Supply one invalid participant among valid ones, then a filesystem rejection and a text-only legacy rejection. Each leaves inspection usable without a mesh focus control or guidance marker. |
| RG6 | Repeat D3 for guided preview, including late refusal, progress and failure after cancellation or replacement. Also deliver a mismatched source ID. Check unchanged scene, selection and Save target. Cancel across refusal delivery and verify one-time restoration of the earlier candidate under D3. Retry and confirm the old marker is gone. |

## Triangular fill

Use the [one-face contract](../domains/simple-holes.md#flow), [engine tests](../../internal/mesh/hole_test.go) and [desktop integration](../../hole_integration_test.go). Apply the geometry checks to the plan and independently to reparsed output. For geometric refusals require an unchanged source hash, no partial candidate or output, and an actionable [`fill` refusal](../domains/repair-guidance.md#triangular-fill) with only valid source evidence. Check ordinary repair separately.

| ID | Stimulus and expected observation |
| --- | --- |
| SH1 | Remove `021` from the [research tetrahedron](../research-mesh.md#a-triangular-boundary-can-hide-a-collision). Select its vertices by current point IDs. Require the original three ordered records followed by `021` up to cyclic rotation, four unchanged points, six opposed edges, closed links and aligned normals. Preserve components. Check each shell’s nonzero signed volume, including two disjoint shells whose signed volumes sum to zero. |
| SH2 | Use identical bytes for a missing face and an intentional opening. Load, scan, focus and try ordinary Preview, PreviewGuided and CLI repair. Require zero implicit fills. Ordinary repair refuses with an open boundary, CLI exit 3 and no file. Only **Preview fill** requests a cap. |
| SH3 | Place the [obstructing tetrahedron](../research-mesh.md#a-triangular-boundary-can-hide-a-collision) across the missing face. Expect `cap_contact` identifying the obstruction even though the proposed edges close. Compare with clear controls at 2⁻⁶⁰⁰, 1 and 2⁶⁰⁰ in the engine. At the desktop boundary check piercing, coplanar and clear cases at 2⁻¹⁶, 1 and 2¹⁶. Also refuse two intersecting source shells away from the cap. |
| SH4 | Try a lone face, four open edges, two holes, a pinched fan, overincident edge, inconsistent winding, duplicate, flat record, collinear rim, coplanar overlap and zero-volume shell. Refuse all. For ASCII to binary try a collapse and a coordinate such as 1.1 that rounds without merging, including on an unrelated shell. Require refusal and a successful lossless retry on otherwise valid inputs. |
| SH5 | All six permutations of the source point triple yield identical bytes for one encoding. Try missing, short, extra, repeated, negative, out-of-range and valid but wrong IDs. Reload reordered records and repeat with obsolete indices. Reject stale or candidate source handles even if the same point numbers recur. No fallback to ordinary repair. |
| SH6 | Check [selection and comparison](../domains/inspector.md#triangular-fill) from Open boundaries and from guidance. Show the warning and one **Preview fill** action. On the tetrahedron compare faces (3 → 4) and open edges (3 → 0). Select a shell and an edge. Change the edge while preview is pending. Check both selections on the first switch to Original before **Focus opening**. Focus the rim and cap on their respective sides. Save from either side to fresh paths. Compare file bytes with a snapshot of the verified bytes taken before Save. Independently decode the copy. Reject Save over the source and permit retry. Check preserve, ASCII and binary on lossless inputs. Back restores inspection and removes Save. |
| SH7 | Repeat D3 and D4 for a fill. Cancel during work in one run and replace the source with reused indices in another. For each, deliver late success and refusal separately. Check selection, guidance, candidate and Save target. A current refusal retires the previous candidate. Cancel across either committed branch and verify one-time restoration of prior IDs. Reject a retired ID before opening Save. |

Challenge the serialized result separately in `TestPreviewHoleEncodedGuards`. Once the cap order is fixed in the plan, reject any change to that order, even a cyclic rotation. Also reject reordered source records, extra faces or invalid stored normals despite closed edges.

Exercise [inspector state](../../frontend/tests/hole.test.tsx), [panel controls](../../frontend/tests/hole-panel.test.tsx) and [the live viewer](../../frontend/tests/hole-live.mjs). Check an unavailable method, mismatched source, invalid result branches, moved point, reordered face and wrong cap. Each keeps Save unavailable. Use Tab, Enter and Space to check the warning, visible focus and return from comparison. Verify highlighting with both renderers, compact refusal layout and encoding retry. In the [webview smoke test](../../desktop_smoke.go), use a different shape from earlier saves. Save from Original and check byte identity against the verified fill candidate. Repeat keyboard and file dialog checks in the packaged app.

## Desktop boundary

Check the [session contract](../contracts/desktop-mesh.md) against the [desktop entry points](../../app.go). Exercise Go with injected pickers and progress callbacks. Exercise the frontend with deferred promises. Repeat actual dialogs and drop in a packaged app.

| ID | Stimulus and expected observation | Evidence path |
| --- | --- | --- |
| D1 | Send identical bytes through Open, Import and native Drop. Require identical mesh views, including point indices, [component IDs](../contracts/desktop-mesh.md#shell-membership) and all six finding arrays. Compare the source assessment with CLI JSON `before` and the `binary` flag with `input_format` (`binary` or `ascii`). Add a collinear record to a visible mesh. Total and flat counts rise by one, drawable count stays fixed and the flat record has no filled surface. All-flat input has an empty face array. | `TestDesktopCLIParity`, `internal/mesh/view_test.go`, `app_test.go` |
| D2 | Drop one Unicode path with spaces. Exactly one job loads. Reject replay, forged or superseded tokens, multiple paths, directory, malformed Base64 and malformed STL. Check valid inputs at 24,000,000 bytes and 150,000 records separately, then one above each. Reject coordinates beyond ±1e40 with a CLI alternative. A rejection keeps the old source. Record peak memory and responsiveness at both limits. | `TestViewerInclusiveLimits`, `drop_test.go`, frontend tests and native run |
| D2 range | With a valid preview open, import an ASCII tetrahedron spanning `1e-307` on each axis. Expect a range error with CLI guidance. The previous source and preview remain usable. Accept an extent of `1e-292` and preserve the fallback for coincident points. | `TestViewerExtent`, `TestUnrenderableRangeKeepsSelection`, `desktop_smoke.go` |
| D3 | Start A, cancel, start B. Deliver A progress and success or failure in separate runs while B is pending and after B completes. Only B controls stage, busy state, errors, selection, model and Save target. Cancel just after Go commits A and before the UI receives it. Previous IDs work again. Repeat Cancel and cancel A after B commits. B stays current. | `TestCancelDuringResultDelivery`, `TestCancelDuringWork`, `frontend/tests/inspector.test.tsx` |
| D4 | Change the file on disk after Open. Preview still uses loaded bytes. Reject candidate-as-source, source-as-candidate, old IDs, a candidate superseded while the save dialog is open and an existing target even after Replace. Open returning null and Save returning an empty path preserve the scene and permit retry. | `TestNativeSaveVerifiedSnapshot`, `TestChangedSelectionDuringSave`, native run |
| D4 cleanup | Fail cleanup after linking the reviewed bytes. Save returns the published path and a warning. Show both without prompting a retry. | `TestSaveCleanupWarning`, `frontend/tests/inspector.test.tsx`, `desktop_smoke.go` |
| D5 | Run ordinary repair on the sample and a repairable non-sample in preserve, ASCII and binary modes where safe. Compare the preview assessment with CLI JSON `after`. Require byte-identical desktop and CLI output at fresh paths for the same input and format. Reinspect the saved file and match the preview. Open triangle and lossy conversion expose a reason and no new candidate. | `TestDesktopCLIParity`, `TestPreviewReflectsVerifiedBytes`, `TestDroppedOpenSurface`, end-to-end comparison |

For [IX7–IX8](../domains/intersections.md#invariants) run [scan integration tests](../../scan_integration_test.go), [inspector tests](../../frontend/tests/scan.test.tsx) and [panel tests](../../frontend/tests/scan-panel.test.tsx). Check both the displayed ID and the Save target while switching sides. In a real viewer use the keyboard to focus the mapped pair, clear it and cancel a scan with Esc. Verify both highlights, X-ray and camera behavior.

For IX7 and SO2, prefix flat record 0. Records `[1,2]` map to faces `[0,1]`. In separate runs swap in-range drawable pairs, include a flat record in a pair or replace shell member 1 with record 0. Reject each scan without enabling focus.

For [SO1–SO5](../domains/shell-orientation.md#invariants) use [CLI and bridge tests](../../orientation_integration_test.go), [orientation state tests](../../frontend/tests/orientation.test.tsx) and [panel tests](../../frontend/tests/orientation-panel.test.tsx). Verify the [interaction](../domains/inspector.md#shell-navigation) with a real viewer as well.

- On Original and a fresh Repaired model start unchecked. Default Scan omits `shells`. Opt in and compare `shells` and the intersection data with v3 on each snapshot’s own bytes. Check `[]` on all-flat input. Save still publishes the verified candidate.
- In SO2 focus the second shell by keyboard. Expect drawable indices `[1,3,5,7]` for records `[2,4,6,8]`. Focus the first shell after adding the duplicate and verify that the highlight includes it. Check framing, text, exclusion of pair focus and restoration of ordinary checks on clear. Switch sides and Back. Check for stale focus after replacement.
- Repeat D3 for both scan modes. Start from an existing verdict. Cancel, fail or supersede the next scan and deliver late progress, success and failure. Expect no stale verdict or highlight. Retry, then run intersections alone and confirm orientation is absent.

## Viewer and comparison

Use the [inspector flow](../domains/inspector.md#flow) and [browser and webview checks](../../docs/testing.md#browser-and-webview). Verify a real canvas and keyboard in addition to rendered markup.

| ID | Stimulus and expected observation | Reference |
| --- | --- | --- |
| U1 | Start empty, open the sample, check automatic fit, binary encoding, 28,192 triangles, 52.232 × 42.757 × 37.598 mm assumed. Problems shows 128 non-manifold edges and 8 contacts. All checks includes passed categories. | [Desktop guide](../../docs/desktop.md#try-the-desktop-app), `frontend/tests/live.mjs` |
| U1 input | Launch at the default URL. Keyboard focus shows a ring. Clicking the canvas clears it. A click or slight jitter over empty space causes no paint. On the model, markers take priority over surface selection (SV4). | `desktop_smoke.go`, `frontend/tests/live.mjs`, `frontend/tests/interaction.mjs` |
| U1 rendering | Toggling highlights keeps the mesh intact. A wheel burst accumulates zoom in one frame without uploading geometry. Verify fit, focused edges, maximum zoom, software rendering and recovery after WebGL loss. | `viewer_perf.go`, `frontend/tests/interaction.mjs`, `frontend/tests/viewer.test.tsx` |
| U2 | Select non-manifold edges. Expect 29 areas, 9 edges in the largest, 4 uses each. Click a marker and cycle areas and items. Highlight, coordinates and panel stay synchronized. Nearly coincident findings without common IDs stay separate. A shared-ID chain joins transitively within one kind. | [Area grouping](../../frontend/src/mesh.ts), `frontend/tests/live.mjs` |
| U3 | Locate a tiny ring, focus, switch Highlights and X-ray, step to one edge. Read length and uses, distinguish hidden dashed segments and outlined selection. Orbit, pan, zoom, Fit and repeat with keyboard. Check focus, names, status announcements, both themes and access to actions at minimum window size. | `frontend/tests/live.mjs` (`focused.png`), `frontend/tests/viewer.test.tsx`, native run |
| U4 | Preview the sample. Observe 128 → 0, 8 → 23 and 28,192 → 28,070. Each remaining contact can be focused. On a clean tetrahedron no contact is selected. Exercise unchanged and decreasing counts without a false increase. On refusal, offer focus only for [validated source evidence](#repair-guidance). | `frontend/tests/live.mjs` (`preview.png`), `frontend/tests/inspector.test.tsx` |
| U5 | Start Preview from a focused item. Change the selection, zoom and X-ray while it runs. Record the inspection scene when Preview completes. During comparison, move the camera, switch both ways and compare orientation, target, pan and scale. Selections remain specific to each mesh. Save while showing Original still uses candidate bytes. Back restores the scene recorded at completion and removes Save. | `frontend/tests/inspector.test.tsx`, native run |

For [SV1–SV5](../domains/shell-view.md#invariants) start without a scan. Check [panel states](../../frontend/tests/shell-panel.test.tsx) and [selection and picking](../../frontend/tests/shell-view.test.tsx). Use the [browser](../../frontend/tests/shell-live.mjs) and [desktop webview](../../desktop_smoke.go) for visual checks.

- **SV4** Compare camera state before and after a surface click, `[`, `]` and panel steps. Expect unchanged framing until Focus fits the shell and enables X-ray. Compare screenshots of the amber tint, outline, context and markers across renderers. Keep selection through theme, Highlights and X-ray changes. Verify that Back to checks restores the component after pair or orientation focus. A new shell selection must exit either focus.
- **SV5** Check [preview and save](../../shell_view_integration_test.go) after removing a duplicate from interleaved shells. Match IDs to the new drawable order. Repeat U5 with different selections on each side. Check Back against the captured source and compare saved bytes with a second run using Show all.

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

For [IX9](../domains/intersections.md#invariants) compare the original exact scan and the optimized build on the same host, toolchain and [B1 inputs](#b1-fixture-verification) (`broken.stl` and `fixed.stl`). Repeat the [intersection benchmark](../../docs/testing.md#whole-mesh-inspection) with `-benchmem`. Record time, bytes and allocations per scan for each file. Measure 240 parallel triangles with overlapping bounds alone and again with a distant triangle containing a 2⁻⁶⁰ coordinate. Expect zero conflicts in both runs. Compare deep JSON including example order and rerun cancellation and repair checks. Report improvements against that baseline separately for each fixture.

Record checker, compiler and build identities, hashes, commands, actual exit codes, measurements and screenshots or observations for native cases. State which checks were blocked, skipped or performed with doubles.

## Invariants

- Each verdict identifies the input, build, expected observation and actual evidence.
- The independent checker evaluates saved bytes and the edit ledger separately from production predicates.

## Anti-Patterns

- A green unit suite can skip B1 and cannot establish native dialog or drop behavior.
- A screenshot count from another slicer cannot replace the measured edge histogram.
- Sampled distances bound those samples only. Edited-contact checks cover pairs involving edits only.
