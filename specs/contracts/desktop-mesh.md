# Desktop, session and mesh engine

## Boundary Rule

The webview invokes `window.go.main.App`. Go owns source and candidate bytes, file dialogs, analysis, [shell membership](../domains/shell-view.md#core-types), verification and publication. The webview owns selection, camera, filtering and area grouping.

## Interfaces

[Intersection scans](../domains/intersections.md), [nearby boundary vertices](../domains/near-vertices.md) and optional [shell orientation results](../domains/shell-orientation.md) identify locations within one document. Scans leave the ordinary assessment and its six finding groups intact.

All app calls return promises. Arguments are strings except for the point indices in `PreviewHole`. Each analyzed document is `{id: string, name: string, mesh: View}`. IDs are nonempty opaque handles with distinct source and candidate roles.

| Method | Fulfilled value | Action |
| --- | --- | --- |
| `Open(job)` | Document or `null` | Native picker, regular local file, bounded read. Picker cancellation returns null. |
| `Sample(job)` | Document | Inspect the packaged `broken.stl` bytes through the normal path. |
| `Drop(job, token)` | Document | Consume the pending one-use native drop handle, then follow the same bounded read as Open. |
| `Import(job, name, base64)` | Document | Decode the dropped file's standard Base64 payload without a data URL prefix. Use a safe basename for display. |
| `Preview(job, source, format)` | Document | Require current source ID. Empty string preserves format. Otherwise accept `ascii` or `binary`. Verify before issuing a fresh candidate ID. |
| `PreviewGuided(job, source, format)` | [`PreviewResult`](#guided-preview) | Use the same source and format checks as Preview. Return the verified candidate or the geometric refusal for this source. |
| `PreviewHole(job, source, format, vertices)` | [`PreviewResult`](#guided-preview) | Verify one [selected triangular opening](#triangular-fill) on the current source. |
| `Scan(job, document)` | `ScanResult` | Check intersections in the retained source or verified candidate by ID. Omit `shells`. |
| `ScanSolids(job, document)` | `ScanResult` | Run the same intersection check plus [independent-solid inspection](#independent-solids) on that snapshot. Include `shells`. |
| `ScanNear(job, document)` | [`NearResult`](#near-vertices) | Run the experimental proximity check alone on the retained source or verified candidate. |
| `Save(candidate)` | `{path: string, warning?: string}` | Require current candidate ID, suggest `<stem>-repaired.stl`, let the user choose a new destination. An empty path means native cancellation. |
| `Cancel(job)` | Void | Cancel matching active work or restore the preceding state for the latest matching commit. Older or unrelated jobs have no effect. |

The table describes the [Go methods](../../app.go). Only Open returns `null` on successful cancellation. The [frontend bridge](../../frontend/src/inspector.ts) uses a shared `Promise<DocumentResult | null>` type for Open, Sample, Drop, Import and Preview. The inspector ignores a null result from any of them and keeps the current scene.

The Go boundary in `internal/mesh` keeps the UI independent of CLI reporting.

```go
Inspect(ctx context.Context, data []byte) (View, error)
Preview(ctx context.Context, data []byte, format string) ([]byte, View, error)
PreviewHole(ctx context.Context, data []byte, format string, vertices []int) ([]byte, View, error)
Publisher.Publish(path string, data []byte) (warning string, err error)
```

Only bytes retained from successful verification reach `Publish`. The webview supplies neither output bytes nor a path to Save.

## Initialization

`main.go` binds a single `App`. Startup wires dialog functions and runtime event emission. Subscribe once via `window.runtime.EventsOn("progress", handler)` and release the subscription when the view unmounts. Events carry `{job: string, stage: string}`. Stage text is informational. Completion is determined by the promise. Subscribe and unsubscribe likewise for `stl-drop`, which carries one token string.

### Input routes

- Native drop uses a single whole-window listener. Go's `queueDrop` retains one absolute path for a single file and emits the token. A later drop expires the previous token. Reject empty, forged and replayed tokens, multiple files, directories and relative paths. Pass only the token to Drop. Disable duplicate webview handling in the native path.
- When an HTML5 File is available as a fallback, check its size before reading, strip the data URL prefix and use Import. Treat the name as untrusted text, strip directory components and reject invalid basenames. Decode at most 24,000,000 bytes. The two routes must trigger a single analysis per gesture.
- Desktop source limits are **24,000,000 bytes** and **150,000 triangle records**, inclusive, for both encodings and all input routes. Check regular file size, read at most one byte beyond the limit to detect growth and preflight complete binary counts. Check the parsed count and require every coordinate component in [−1e40, 1e40] before commit. Direct larger files to the CLI.
- Before committing a source or preview, apply the coordinate bound above and check the largest axis extent (maximum minus minimum). Reject positive extents below `1e-292` model units with a viewer range error and CLI guidance. At or above this floor the projection scale and its double remain finite even at 10⁶ zoom across a signed 32-bit viewport. A collapsed model uses the viewer’s unit span. Keep the previous source and candidate on rejection. These intake limits do not constrain the CLI or certify near-limit bridge performance.
- The desktop app sends the indexed view as JSON. See [Wails bridge and cancellation](../research-wails.md#bridge-and-cancellation).

## Data Flow Across Boundary

### Geometry and findings

| Field | Representation and meaning |
| --- | --- |
| `points` | Array of finite XYZ triples. Face and finding `ids` index these points from zero. |
| `faces` | Array of `{ids: number[], normal: number[]}` with three ordered IDs and a computed unit normal. Includes drawable duplicate records. |
| `component_ids` | Required `View.ComponentIDs []int` in Go and `Mesh.component_ids: number[]` in TypeScript. Entry `i` identifies the shell of `faces[i]`. All-flat input gives `[]`. |
| `flat_records` | `View.FlatRecords []int` lists zero-based flat STL records in ascending order, omitted when empty. Use it to validate [scans](#intersection-scan) and [repair locations](#guided-preview). |
| `count`, `binary` | All STL facet records, including flat ones, and a Boolean encoding flag. |
| `groups` | All six keys below. Each value is a non-null array of `{ids: number[], uses?: number}` before area grouping. |
| `assessment` | Go sends the complete [CLI assessment](cli-mesh.md#data-flow-across-boundary) using the same snake_case fields. |

| Group | Panel label | IDs and uses | Array length equals |
| --- | --- | --- | --- |
| `multi` | Non-manifold edges | 2, uses ≥ 3 | `overincident_edges` |
| `open` | Open boundaries | 2, uses = 1 | `boundary_edges` |
| `winding` | Inconsistent winding | 2, uses = 2 | `inconsistent_winding_edges` |
| `duplicate` | Duplicate faces | 3 | `duplicate_faces` |
| `flat` | Zero-area faces | 3, possibly repeated | `degenerate_faces` |
| `contact` | Vertex contacts | 1 | `disconnected_vertex_links` |

The [TypeScript mesh type](../../frontend/src/mesh.ts) describes the subset used by the inspector. It requires `edge_valid` and allows `stored_normal_mismatches`, `edge_connected_components` and `disconnected_vertex_links` to be omitted in test doubles. The [Go view](../../internal/mesh/view.go) includes all assessment fields even when zero.

`count = assessment.triangles = faces.length + groups.flat.length`. Point count equals `assessment.vertices`. Edge endpoint direction and array order carry no identity across views. Face and contact findings omit `uses`. The frontend derives bounds and [areas](../domains/inspector.md#flow) from points and IDs. Never substitute area counts for findings.

### Shell membership

Every source and verified preview carries one ID per drawable face before any scan. Use the [assessment partition](../domains/mesh.md#flow) across all shared edges. Assign dense IDs from zero in order of first drawable face. Flat records consume no slot. A drawable duplicate repeats its component ID. IDs are local to each view.

The [inspector](../domains/inspector.md#component-selection) groups face indices by ID in encounter order. Reject a length mismatch, invalid ID sequence or disagreement with `assessment.edge_connected_components`. Selection stays local to the viewer. CLI reports and Save inputs stay unchanged.

### Intersection scan

Go exposes `App.Scan(job, document string) (*ScanResult, error)` and `App.ScanSolids(job, document string) (*ScanResult, error)`. The [inspector bridge](../../frontend/src/inspector.ts) uses one result type for both.

```ts
type ShellOrientation = {
  status: 'outward' | 'likely_inverted' | 'indeterminate'
  reason: string
  records: number[]
}
type ScanResult = {
  document: string
  pairs: number
  faces: number
  examples: [number, number][]
  drawable: [number, number][]
  shells?: ShellOrientation[]
}
```

`document` echoes the requested ID. The pair count, distinct affected face count and ordered `examples` equal [deep CLI output](cli-mesh.md#data-flow-across-boundary) for those bytes. For each zero-based STL record in `examples[i]`, the corresponding entry in `drawable[i]` indexes `view.faces` from zero. The inspector validates `flat_records` as in [guided preview](#guided-preview). Each example record must be non-flat and its drawable index must equal the number of preceding non-flat records, including duplicates. Reject the whole scan on any mismatch, even for in-range indices. Both arrays contain `min(pairs, 100)` pairs and serialize as `[]` for zero conflicts.

### Independent solids

`ScanSolids` calls [`Input.InspectSolids`](../domains/shell-orientation.md#core-types). Its `shells` matches [CLI v3](cli-mesh.md#independent-solids) for those bytes, including `[]` when every record is flat. The field is absent on `Scan`. Each shell refers to records in the requested snapshot. For Repaired use the verified serialization, which can have different record numbers from Original.

Require the shell lists together to contain every record outside `flat_records` exactly once and no flat records. For [shell focus](../domains/inspector.md#shell-navigation), map each member to a face `i` by the same non-flat rank as above. Accept the scan only if `component_ids[i]` matches the shell index for every face. The top-level `drawable` array maps intersection examples only.

### Near vertices

`App.ScanNear(job, document string) (*NearResult, error)` parses the requested snapshot and calls [Input.NearVertices](../domains/near-vertices.md#core-types). Return `NearResult{Document string, NearVertices mesh.Proximity}` as `{document, near_vertices}`. Echo the document ID. The nested object matches [CLI v5](cli-mesh.md#near-vertices) for those bytes. Its IDs index this document’s `points` directly. Keep the separate `ScanResult` unchanged.

Before enabling [focus](../domains/inspector.md#nearby-vertices), check the document, threshold, distinct open endpoints, possible pair count and exact example count. Require strictly ordered unique pairs of nonadjacent boundary IDs and matching XYZ triples. Measurements must be null or positive and finite. A present ratio must be within the threshold. Reject a mismatched report in full. Go alone decides exact inclusion.

### Guided preview

`App.PreviewGuided(job, source, format string) (*PreviewResult, error)` uses the existing `mesh.Preview` and verification path. The [frontend bridge](../../frontend/src/inspector.ts) receives a result with exactly one of the two branches below. Omit the other key. `source` echoes the requested source ID. `DocumentResult` is the frontend type for the document above.

```ts
interface PreviewResult {
  source: string
  candidate?: DocumentResult
  refusal?: Refusal
}
```

- A verified candidate follows [ADR 001](../decisions/001-verified-preview.md). Only this branch commits a new candidate ID and enables comparison and Save.
- A geometric refusal identified by `errors.As` returns the same [Refusal and locations](../domains/repair-guidance.md#core-types) as [CLI v4](cli-mesh.md#repair-guidance). It leaves the source available without issuing candidate bytes or a Save target.
- Preserve `Preview` for existing clients. It returns the candidate document on success and rejects with the readable error on refusal. A client using this fallback retains text recovery without a mesh action.

Validate locations against the requested source before [offering focus](../domains/inspector.md#repair-guidance). For non-flat record `r`, subtract the number of flat records below `r` to index `faces`. Drawable duplicates retain their slots. Check that the flat record list is strictly increasing, in range and accounts for the difference between `count` and `faces.length`. Require a valid non-flat record, a recognized kind and the corresponding number of distinct finite XYZ triples from that face. If the mapping is unavailable or any participant fails validation, keep the explanation and action and suppress the entire set of locations. A partial conflict can point at the wrong surface.

### Triangular fill

`App.PreviewHole(job, source, format string, vertices []int) (*PreviewResult, error)` calls `mesh.PreviewHole` on the retained source bytes. The [inspector](../domains/inspector.md#triangular-fill) sends `vertices: number[]` only on **Preview fill**. Supply exactly three distinct zero-based indices into this source’s `View.Points`, in any order. The indices expire with the source ID, even if the replacement has the same coordinates. A candidate ID cannot stand in for the source.

- Go rederives the entire boundary and verifies the [selected cycle and proposed face](../domains/simple-holes.md#flow). Refuse a missing or wrong-length selection, repeated or out-of-range IDs and any set that differs from the boundary. Keep inspection available on failure, including an unavailable method. Never fall back to ordinary repair.
- Use the [guided result](#guided-preview) with the requested `source` and exactly one branch. A geometric refusal, including an invalid selection on a current source, carries `operation: "fill"`, a cause, explanation, action and validated source evidence or `locations: []`. The proposed face has no source record.
- A verified candidate has a fresh ID and a view of the reparsed bytes. The points and ordered source faces retain their indices. The sole new face is `faces[faces.length - 1]`, on the three requested IDs. Its winding opposes the source rim. Keep the original encoding for `format == ""`. Accept `ascii` or `binary` only with exact coordinate preservation. Only Save can publish these retained bytes.

### Job and document lifetime

1. Allocate a unique job ID for each load, preview or scan, including drop processing. Superseding work cancels the previous job. Check the active ID after asynchronous file reads, before calling Import, on progress and on every success, rejection and cleanup.
2. Run analysis outside session locks. Check cancellation during expensive work. Commit only a still-current, uncancelled operation and recheck the source ID at preview commit. A new source replaces both previous snapshots. A new candidate replaces only the prior candidate. Stale, empty and wrong-role handles fail. Dialog cancellation leaves the current document in place.
3. Snapshot the candidate before the save dialog, then recheck its identity after selection and keep it stable through [publication](cli-mesh.md#publication). Serialize native dialogs. Back is a frontend action that exits comparison. The next accepted source or candidate supersedes the old server handle. A current geometric refusal retires any earlier candidate for that source. Save with the retired ID fails before opening a dialog.
4. Cancellation is cooperative. Invalidate the UI job first, abort outstanding browser reads and call Cancel. An operation cancelled before commit must leave the session unchanged. If Go has just installed a result or retired a candidate on refusal and the UI drops its late promise, Cancel for that latest committed job restores the preceding source and candidate together, with their original IDs. Keep exactly one rollback point, consumed once and replaced on the next commit. A repeated or older cancellation cannot undo newer work. This mechanism affects in-memory documents only. Published files remain intact.
5. All scans share progress and Cancel. Validate the document before work and again before returning. Accept the entire result only for the active job and requested document. For each document ID, `Scan` and `ScanSolids` share one state. `ScanNear` has its own. Starting a scan clears temporary focus and replaces only the corresponding state. Cancellation, failure or supersession leaves no verdict from that job. Scans preserve both snapshots, the rollback point and the Save target.
6. Apply the preview job, source and rollback rules to success and refusal from both `PreviewGuided` and `PreviewHole`. Check again after asynchronous work. Cancelled or superseded work and results with a mismatched source cannot install guidance or retire the current candidate, even if record numbers and coordinates match. Reject a response containing both branches or neither. Clear obsolete guidance on retry or source replacement.

## Error Propagation

Malformed STL, unsupported format, unavailable runtime, stale handles and I/O errors reject with a readable diagnostic. `PreviewGuided` and `PreviewHole` deliver geometric refusals as fulfilled results. Cancellation during verification rejects the call. Rejected calls supply no locations. Distinguish native cancellation from rejection. Suppress obsolete job errors. All scan methods reject empty or stale IDs. A completed `indeterminate` result explains a geometric uncertainty. A rejected scan supplies no result. Cancellation and failure discard partial results and allow retry on a current document. Failed preview creates no candidate and leaves inspection available. A successful link returns the destination path even if cleanup fails. In that case show the [cleanup warning](../decisions/002-publication-cleanup.md) alongside the saved path. Cancellation returns an empty path without a warning. A failed save preserves the verified preview for retry while it remains current. Treat file names and diagnostics as text.

## Breaking Change Checklist

- Update Go bindings, frontend consumers and bridge doubles together for any signature, JSON key, nullability or event change.
- Compare [RG1–RG6](../architecture/acceptance.md#repair-guidance) across `Preview`, `PreviewGuided`, CLI v4 and the inspector, including missing evidence, cancellation and retries.
- Compare [NV1–NV5](../architecture/acceptance.md#near-vertices) on the same bytes across CLI and desktop. Check document replacement, retry and independent scan results.
- Exercise [SH1–SH7](../architecture/acceptance.md#triangular-fill) with valid and malformed point sets, changing document IDs and cancellation across result delivery. Retain ordinary open-boundary refusal.
- Check the full Go payload separately from frontend doubles that supply only the consumed fields. Exercise [D1–D5](../architecture/acceptance.md#desktop-boundary), [IX7–IX8](../domains/intersections.md#invariants), [SO1–SO5](../architecture/acceptance.md#desktop-boundary) and [SV1–SV5](../architecture/acceptance.md#viewer-and-comparison) in the [viewer](../domains/inspector.md) with a clean model, an unsafe repair and the real sample. Check the packaged native dialogs separately from bridge doubles.
