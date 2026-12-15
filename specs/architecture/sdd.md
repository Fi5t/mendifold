# Mendifold software design document

## Context

A user needs to locate defects too small to see at model scale, decide whether a local repair is acceptable, and save a separate STL. A command-line user needs the same diagnosis and verified repair in a script. Both workflows run locally. The successful outcome is **edge checks passed**. On the supplied sample, repairing 128 four-use edges still leaves 23 vertex contacts to review.

The [mesh specification](../domains/mesh.md) defines geometry and preservation rules. The [inspector specification](../domains/inspector.md) defines interaction and visual feedback. The [CLI](../contracts/cli-mesh.md) and [desktop](../contracts/desktop-mesh.md) contracts define the two interfaces to the shared engine. [ADR 001](../decisions/001-verified-preview.md) records why both clients use that engine. The [acceptance matrix](acceptance.md) maps each flow to observable checks.

## Components and dependency direction

```text
React webview   --> Wails App / local session --> internal/mesh <-- cmd/mendifold
   |                        |                       |
camera, areas        dialogs, job identity     parse, assess, edit,
and selection        and document lifetime     encode, verify, publish
```

| Owner | Responsibility | Boundary |
| --- | --- | --- |
| Desktop entry | `main.go` embeds the frontend build, binds `App` and supplies its runtime context on startup. `wails.json` connects the Vite build. | Wails v2.16.0, declared in `go.mod` |
| [Inspector](../domains/inspector.md) | Operates the viewer, compares two views, groups locations and manages accessible controls. | [Desktop contract](../contracts/desktop-mesh.md) |
| App session | Acquires local bytes, starts cancellable work, emits progress, validates handles and holds the source and verified candidate. | Native dialogs choose paths. Geometry decisions belong to Go. |
| [Mesh engine](../domains/mesh.md) | Supplies exact diagnoses and locations, deterministic bounded edits, byte verification and exclusive publication. | Independent of Wails, DOM, CLI flags and process exit |
| [Command](../contracts/cli-mesh.md) | Maps arguments, streams, assessment reports and errors to the existing process contract. | Runs independently of the webview and demo |

## Data lifetime and control flow

1. Open, drop or load the bundled source. Analyze a snapshot. Only successful current work installs a new source and invalidates the previous candidate. Keep one prior state so cancellation that crosses a completed result in transit can restore it. A filename is display text. A local file changed later cannot silently change the preview.
2. Show the entire model. View indices identify exact positions within that document. Area indices and camera state stay in the frontend. Keep the scene interactive while Preview runs.
3. Preview selects an encoding, repairs from the current source, serializes, reparses and verifies. When a successful result arrives, capture the current inspection scene for Back. The result has its own identity and a view derived from those bytes. A refusal gives a reason and leaves the source inspectable.
4. Compare either mesh with one camera. Save passes the current candidate ID even while viewing Original. Only explicit Save publishes. Back restores inspection. Release superseded snapshots beyond the single rollback point. End active work with the session.
5. The CLI follows the same analysis and verification path without the interactive pause. A destination appears only through exclusive atomic publication. Reporting happens afterwards.

## Viewer rendering

Camera changes update the live scene immediately for preview and comparison. The zoom readout subscribes independently. The panel keeps a stable snapshot during camera motion. One resize observer and one pending animation frame serve the mounted viewport. Pointer capture and the drag threshold live outside React state.

WebGL 2 retains geometry for the displayed model. One pass shades both sides and records depth. A second pass computes relief from neighboring depths. A separate transparent canvas holds the diagnostic marks and handles input. Projected triangle tiles answer depth queries at marker and stroke locations without reading back GPU pixels. Changes to highlights leave the mesh surface intact.

If WebGL is unavailable, loses its context or lacks the precision for a close-up, a software scanline renderer uses double precision and its own depth buffer. At 2²² CSS pixels per model span, one 24-bit depth interval represents a quarter pixel. At or above this threshold the software renderer handles the view. It reduces resolution during motion and restores detail after 120 ms of inactivity. Restoring the graphics context rebuilds resources from the current model.

## Risks and scope

| Risk | Design response | Check |
| --- | --- | --- |
| A newer load wins while an older operation finishes | Scope progress and completion by job. Check the active document again when committing a result or publishing. | D3, D4 |
| Valid counts hide lossy rounding or a crossing | Verify decoded geometry, provenance and contacts involving edits. Independently measure the fixture. | R4–R6, B1 |
| Large JSON arrays, Base64 copies and dense drawing consume memory | Bound desktop intake, check before expanding payloads where possible, keep work off the UI thread and allow cancellation. Measure both input and generated view sizes. | D2, D3 |
| Oversized or nearly coincident coordinates mislead a renderer | Keep identity in Go. Bounds and display rounding affect only visualization. Report unsupported display ranges explicitly. | F1, U2, D1 |
| Destination appears during a dialog or a write | Use a same-directory temporary file and exclusive publication. Filesystems without hard-link support can refuse the save. | C1, D4 |
| A green label implies a printable solid | Keep contact warnings separate. Global orientation, untouched intersections, general hole filling, Boolean union, remeshing and printability certification are outside this release. | T2, T3, U4 |

## Invariants

- The same input and output format use one set of geometric decisions across both clients.
- Source bytes remain intact. Each saved copy contains the bytes that passed verification.
- Model data stays local. Production operation uses packaged assets and local computation.
- A document ID names one snapshot. A job ID correlates one operation.

## Anti-Patterns

- Welding close vertices for display changes counts and destroys the mapping to actual locations.
- Re-running repair at Save makes the displayed result an unreliable promise.
- Treating vertex warnings, edge failures and triangle counts as one total double-counts defects and conceals units.
