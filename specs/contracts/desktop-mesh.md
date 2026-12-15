# Desktop, session and mesh engine

## Boundary Rule

The webview invokes `window.go.main.App`. Go owns source and candidate bytes, file dialogs, analysis, verification and publication. The webview owns camera, filtering and grouping.

## Interfaces

All app calls return promises. Arguments below are strings. Each analyzed document is `{id: string, name: string, mesh: View}`. IDs are nonempty opaque handles with distinct source and candidate roles.

| Method | Fulfilled value | Action |
| --- | --- | --- |
| `Open(job)` | Document or `null` | Native picker, regular local file, bounded read. Picker cancellation returns null. |
| `Sample(job)` | Document | Inspect the packaged `broken.stl` bytes through the normal path. |
| `Drop(job, token)` | Document | Consume the pending one-use native drop handle, then follow the same bounded read as Open. |
| `Import(job, name, base64)` | Document | Decode the dropped file's standard Base64 payload without a data URL prefix. Use a safe basename for display. |
| `Preview(job, source, format)` | Document | Require current source ID. Empty string preserves format. Otherwise accept `ascii` or `binary`. Verify before issuing a fresh candidate ID. |
| `Save(candidate)` | `{path: string, warning?: string}` | Require current candidate ID, suggest `<stem>-repaired.stl`, let the user choose a new destination. An empty path means native cancellation. |
| `Cancel(job)` | Void | Cancel matching active work or restore the preceding state for the latest matching commit. Older or unrelated jobs have no effect. |

The table describes the [Go methods](../../app.go). Only Open returns `null` on successful cancellation. The [frontend bridge](../../frontend/src/inspector.ts) uses a shared `Promise<DocumentResult | null>` type for Open, Sample, Drop, Import and Preview. The inspector ignores a null result from any of them and keeps the current scene.

The Go boundary in `internal/mesh` keeps the UI independent of CLI reporting.

```go
Inspect(ctx context.Context, data []byte) (View, error)
Preview(ctx context.Context, data []byte, format string) ([]byte, View, error)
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
| `points` | Array of finite XYZ triples. Every ID below is a zero-based index into this view's points. |
| `faces` | Array of `{ids: number[], normal: number[]}` with three ordered IDs and a computed unit normal. Includes drawable duplicate records. |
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

### Job and document lifetime

1. Allocate a unique job ID for each load or preview, including drop processing. Superseding work cancels the previous job. Check the active ID after asynchronous file reads, before calling Import, on progress and on every success, rejection and cleanup.
2. Run analysis outside session locks. Check cancellation during expensive work. Commit only a still-current, uncancelled operation and recheck the source ID at preview commit. A new source replaces both previous snapshots. A new candidate replaces only the prior candidate. Stale, empty and wrong-role handles fail. Dialog cancellation leaves the current document in place.
3. Snapshot the candidate before the save dialog, then recheck its identity after selection and keep it stable through [publication](cli-mesh.md#publication). Serialize native dialogs. Back is a frontend action that exits comparison. The next accepted source or candidate supersedes the old server handle.
4. Cancellation is cooperative. Invalidate the UI job first, abort outstanding browser reads and call Cancel. An operation cancelled before commit must leave the session unchanged. If Go has just installed a result and the UI drops its late promise, Cancel for that latest committed job restores the preceding source and candidate together, with their original IDs. Keep exactly one rollback point, consumed once and replaced on the next commit. A repeated or older cancellation cannot undo newer work. This mechanism affects in-memory documents only. Published files remain intact.

## Error Propagation

Operations reject with a user-readable string on invalid input, unsupported format, unavailable runtime, refusal, stale handle or I/O error. Distinguish native cancellation from rejection. Suppress obsolete job errors. Failed preview creates no candidate and leaves inspection available. A successful link returns the destination path even if cleanup fails. In that case show the [cleanup warning](../decisions/002-publication-cleanup.md) alongside the saved path. Cancellation returns an empty path without a warning. A failed save preserves the verified preview for retry while it remains current. Treat file names and diagnostics as text.

## Breaking Change Checklist

- Update Go bindings, frontend consumers and bridge doubles together for any signature, JSON key, nullability or event change.
- Check the full Go payload separately from frontend doubles that supply only the consumed fields. Exercise [D1–D5](../architecture/acceptance.md#desktop-boundary) plus the [viewer](../domains/inspector.md) with a clean model, an unsafe repair and the real sample. Check the packaged native dialogs separately from bridge doubles.
