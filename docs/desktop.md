# Desktop guide

## Try the desktop app

1. Choose **Load sample**, open an STL, or drop a single file into the window.
2. Select a finding in **Problems**. Step through areas and individual edges. Use **Focus** to magnify a defect and **X-ray** to see hidden edges.
3. Choose the output format and select **Preview repair**. Switch between Original and Repaired to compare them from the same camera position.
4. Review the amber vertex contacts. **Save repaired copy** writes the verified result even while Original is visible. Choose a new filename on a filesystem that supports hard links.

![Mendifold highlighting non-manifold edges on the bundled STL sample](images/sample.png)

The sample illustrates why vertex contacts deserve a second look.

| Sample | Triangles | Non-manifold edges | Vertex contacts |
| --- | ---: | ---: | ---: |
| Original | 28,192 | 128 in 29 areas | 8 |
| Repaired | 28,070 | 0 | 23 |

With the viewer focused, drag or use the arrow keys to orbit. Hold Shift to pan. Zoom with the wheel or + / −, press F to fit the model, and X to toggle X-ray.

The desktop app accepts up to 24,000,000 bytes and 150,000 triangles, with coordinate magnitudes up to 10⁴⁰. It assumes millimetres for display without rescaling. Use the CLI for larger inputs or for a model whose largest dimension is positive but smaller than 10⁻²⁹² model units. A range error leaves the current view intact.

## What a passing result means

Each edge has exactly two faces traversing it in opposite directions, with no duplicate or zero-area triangles. Separate shells and vertex contacts can still pass. Mendifold removes redundant faces, corrects winding, regenerates normals, and can repair certain four-use edges within [strict limits](repair.md#repair-limits).

Open boundaries, ambiguous edits, or precision loss can prevent repair. Mendifold checks for intersections involving changed geometry. It cannot establish global orientation, rule out intersections between unchanged faces, or guarantee printability.

## Desktop architecture

The root Go package embeds the frontend and binds one [App](../app.go) through Wails. The [React inspector](../frontend/src/inspector.ts) manages the camera, selection, and comparison. Go owns file access, geometry, and the bytes that can be saved. Both clients call [internal/mesh](../internal/mesh) directly.

## From input to saved copy

1. **Load.** `Open(job)` uses a native picker. `Sample(job)` reads the embedded [sample](../internal/mesh/testdata/broken.stl). Native drop emits `stl-drop` with a one-use token for `Drop(job, token)`. A later drop invalidates the token. The HTML file fallback sends `Import(job, name, base64)` with a display name and the Base64 payload.
2. **Inspect.** Go validates the [desktop limits](#try-the-desktop-app), reads a snapshot, and issues a document `{id, name, mesh}`. Subsequent changes to the input path cannot change the loaded bytes. A new source supersedes the previous source and preview.
3. **Preview.** `Preview(job, source, format)` accepts the current source ID and an empty string, `ascii`, or `binary`. Go retains the verified candidate bytes and returns a new document decoded from them. A refusal leaves the original available.
4. **Compare.** Original and Repaired share a camera and keep separate selections. Back restores the inspection scene as it was when Preview finished, including any changes made while waiting. A new output encoding requires another preview.
5. **Save.** `Save(candidate)` checks the candidate ID before and after the native dialog. Go [publishes](cli.md#saving-a-copy) the exact reviewed bytes, even if the viewer displays Original. Cancelling the picker returns `null` for Open or an empty `path` for Save. A successful save returns `path` and an optional `warning`. If cleanup fails, the app shows the saved path and identifies the temporary file that remains. No retry is needed. A failed save allows a retry while the preview remains current.

### Cancellation

Each load or preview has a unique job ID. The inspector ignores late progress events and responses from superseded jobs. `Cancel(job)` interrupts active work. If a result has just committed while its response is still in transit, cancellation can restore the preceding source and candidate together. One rollback point is available for the latest commit. Older jobs cannot undo a newer result. Published files remain intact.

## Geometry and findings

Each view contains `points` (XYZ triples), `faces` (ordered point IDs and computed normals), `count` (all facet records), `binary` (encoding), `groups`, and the [CLI assessment](cli.md#json-v1). Point IDs are zero-based and local to the view. Flat faces count toward `count` and appear only in `groups.flat`. All six groups are arrays, including when empty.

| Group | Selection | Assessment count |
| --- | --- | --- |
| `multi` | Two endpoints, at least three uses | `overincident_edges` |
| `open` | Two endpoints, one use | `boundary_edges` |
| `winding` | Two endpoints, two uses | `inconsistent_winding_edges` |
| `duplicate` | Three face vertices | `duplicate_faces` |
| `flat` | Three possibly repeated vertices | `degenerate_faces` |
| `contact` | One vertex | `disconnected_vertex_links` |

[Area grouping](../frontend/src/mesh.ts) joins findings of the same kind transitively through shared point IDs. Areas sort by decreasing finding count, then bounding-box diagonal, with encounter order breaking ties. Display rounding never joins distinct points.

## Rendering

The [viewport](../frontend/src/Viewport.tsx) coalesces updates into animation frames. WebGL 2 retains the geometry and shades both sides. A separate overlay draws markers, so changing highlights can leave the mesh untouched. Projected triangle tiles supply depth information for hidden strokes.

The [renderer](../frontend/src/renderer.ts) switches to a double-precision software rasterizer if WebGL is unavailable, loses its context, or the model spans at least 2²² CSS pixels. It reduces resolution during motion and restores detail after 120 ms of inactivity. Camera and selection survive renderer changes.
