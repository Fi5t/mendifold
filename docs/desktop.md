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

## Browse shells

Click a face to select its shell. The viewer picks the frontmost face. Clicking a problem marker still selects that problem. You can also use the arrows under **Shells** or press `[` and `]` with the viewer focused. The controls wrap around, so pressing `[` from the initial view selects the last shell.

The panel shows the selected shell’s position and face count. Highlights gives it an amber surface and outlined edges. Selecting a shell keeps the current camera. Choose **Focus** to frame the shell and turn on X-ray, or **Show all** to clear the selection and fit the model.

A shell consists of triangles connected by shared edges. Two parts that meet at a single vertex remain separate. Faces sharing a non-manifold edge belong to the same shell. Duplicate faces count, zero-area faces do not. An open surface can be a shell.

- Browsing works immediately on load. It makes no assumption about which parts are solids.
- Problems and markers still refer to the full file. Focusing a scan result temporarily replaces the shell highlight. **Back to checks** restores it.
- **Original** and **Repaired** keep separate selections. Repair and Save always use the whole model.

## Scan for self-intersections

Choose **Scan** under **Self-intersections**. The scan checks the displayed model, including separate shells. You can orbit the model while it runs. Use **Cancel** or Esc to stop. A canceled or failed scan has no counts. Retry with **Scan**.

The panel reports the total number of conflicting pairs and the number of distinct faces involved. One face can belong to several pairs. Choose **Focus pair** to frame both triangles in amber and cyan with Highlights and X-ray enabled. Dashed segments are hidden behind the surface. Use the previous and next buttons to step through up to 100 examples, or Tab to a button and press Enter. **Back to checks** restores the ordinary selection.

The record numbers match [CLI deep inspection](cli.md#deep-inspection) and start at zero. Flat records and duplicates retain their numbers even though the scan skips flat triangles and tests only the first copy of a repeated face.

In a repair preview, scan **Original** and **Repaired** separately. Each side keeps its own results. Switching sides during a scan cancels it. A scan never edits the mesh, changes the repair decision or changes which copy Save writes.

## Review nearby vertices

On a model with open edges, choose **Scan** under **Nearby vertices**. This experimental check compares distinct boundary vertices that do not share an edge, including vertices on different parts. A split seam and an intentional slot can produce identical results. The scan never joins points.

**Focus nearby pair** centers both endpoints in amber and cyan. The labels show their zero-based point IDs. If the endpoints project to the same pixel, the rings nest around that pixel. Use the arrows to review up to 100 examples, or use Tab and Enter. **Back to checks** restores the previous selection. The scan keeps its own results alongside the intersection scan.

The panel shows the gap `d`, the shortest incident edge length `L` at either endpoint, and their ratio. The [threshold](cli.md#nearby-vertices) is just under one millionth of that local length. A zero count cannot rule out a seam. For example, a vertex opposite the middle of a long edge can have no matching vertex nearby.

Esc cancels a scan. A canceled or incomplete search gives no count. For a work-limit error, inspect a smaller section with both sides of the gap and their incident triangles intact.

## Check shell orientation

If each shell should represent a separate solid, select **Treat shells as independent solids** and choose **Scan**. The option starts off for each new model. Scan each side of a repair preview separately.

The inspector shows the first **Likely inverted** shell if it finds one. Choose **Focus shell** to frame its faces in amber. Use the arrows to review all shells. X-ray reveals a selected shell through surrounding surfaces. Turn it off to check which faces are visible from outside. Choose **Back to checks** to restore the previous selection.

**Outward** and **Likely inverted** describe the winding of an independent closed surface. **Indeterminate** includes a reason. An inner wall may bound a cavity, even when several touching patches form the enclosure. Either winding of that wall is indeterminate. The [orientation check](cli.md#shell-orientation) never flips a shell or changes what Save writes.

## Fill a triangular opening

Use this when one triangle is missing. A deliberate opening can have exactly the same shape. Check the part's design before closing it.

1. Select **Open boundaries**. If the mesh has one three-edge loop and passes the initial checks, **Preview fill** appears beside **Preview repair**. Ordinary repair still stops at openings.
2. Keep **Same as input** unless you need a different encoding. Choose **Preview fill** to test the proposed triangle against the entire mesh. On a large mesh this can take time. Esc cancels the check.
3. Switch to **Original** to see your selection when the preview finished. **Focus opening** frames all three source edges. On **Repaired**, **Focus added face** frames the new triangle in amber. Both views share the same camera.
4. Use **Save repaired copy** to keep the verified result, or **Back to inspection** to leave the preview. Neither changes the original file.

A fill adds one face and moves no vertices. Multiple openings, larger loops and conflicting geometry require a mesh editor. If a proposed face intersects another part, follow **Focus location** to inspect the obstruction. If conversion would move a vertex, retry with **Same as input**. See the [fill checks](repair.md#triangular-fill).

## When repair stops

If **Preview repair** stops at a geometry check, **Repair refused** explains why and suggests a next step. The original stays open. Choose **Focus location** to frame the affected geometry with X-ray enabled. Use the previous and next buttons to visit each location. You can reach them with Tab and activate them with Enter or Space. **Dismiss** returns to your inspection selection.

| Finding | What to check |
| --- | --- |
| Open boundary | Check the highlighted edge. Removing duplicates can expose a boundary. For a missing triangle, use **Preview fill** when available. |
| Precision loss | Retry with **Same as input** if rounding merges points or changes the area or signed volume beyond the [conversion limits](repair.md#repair-limits). |
| Unexpected contact | Inspect both surfaces. Amber marks exact source geometry. Cyan marks an approximate region on a parent triangle used in a proposed edit. |

STL record numbers start at zero and include flat and duplicate triangles. When no reliable location exists, for example when every triangle is flat, the panel gives instructions without a Focus button. Only a successful preview enables Save.

## What a passing result means

Each edge has exactly two faces traversing it in opposite directions, with no duplicate or zero-area triangles. Separate shells and vertex contacts can still pass. Mendifold removes redundant faces, corrects winding, regenerates normals, and can repair certain four-use edges within [strict limits](repair.md#repair-limits).

Open boundaries, ambiguous edits, or precision loss can prevent repair. Repair checks for intersections involving changed geometry. Edge checks can pass even when unchanged faces cross. Use **Scan** to check those pairs. Neither result establishes global orientation or guarantees printability.

## Desktop architecture

The root Go package embeds the frontend and binds one [App](../app.go) through Wails. The [React inspector](../frontend/src/inspector.ts) manages the camera, selection, and comparison. Go owns file access, geometry, and the bytes that can be saved. Both clients call [internal/mesh](../internal/mesh) directly.

## From input to saved copy

1. **Load.** `Open(job)` uses a native picker. `Sample(job)` reads the embedded [sample](../internal/mesh/testdata/broken.stl). Native drop emits `stl-drop` with a one-use token for `Drop(job, token)`. A later drop invalidates the token. The HTML file fallback sends `Import(job, name, base64)` with a display name and the Base64 payload.
2. **Inspect.** Go validates the [desktop limits](#try-the-desktop-app), reads a snapshot, and issues a document `{id, name, mesh}`. Subsequent changes to the input path cannot change the loaded bytes. A new source supersedes the previous source and preview.
3. **Preview.** `PreviewGuided(job, source, format)` accepts the current source ID and an empty string, `ascii`, or `binary`. Go retains the verified candidate bytes and returns a new document decoded from them. A current geometric refusal returns the source ID and [guidance](cli.md#repair-guidance) and retires the previous candidate. Canceled or superseded work cannot retire it. The legacy `Preview` method returns refusals as errors. `PreviewHole(job, source, format, vertices)` is a separate request with the three point IDs of the selected loop. It follows the same preview and cancellation rules.
4. **Compare.** Original and Repaired share a camera and keep separate selections. Back restores the inspection scene as it was when Preview finished, including any changes made while waiting. A new output encoding requires another preview.
5. **Save.** `Save(candidate)` checks the candidate ID before and after the native dialog. Go [publishes](cli.md#saving-a-copy) the exact reviewed bytes, even if the viewer displays Original. Cancelling the picker returns `null` for Open or an empty `path` for Save. A successful save returns `path` and an optional `warning`. If cleanup fails, the app shows the saved path and identifies the temporary file that remains. No retry is needed. A failed save allows a retry while the preview remains current.

### Cancellation

Each load, preview or scan has a unique job ID. The inspector ignores late progress events and responses from superseded jobs. `Cancel(job)` interrupts active work. If a result has just committed while its response is still in transit, cancellation can restore the preceding source and candidate together. One rollback point is available for the latest commit. Older jobs cannot undo a newer result. Published files remain intact.

## Geometry and findings

Each view contains `points` (XYZ triples), `faces` (ordered point IDs and computed normals), `count` (all facet records), `binary` (encoding), `groups`, and the [CLI assessment](cli.md#json-v1). Point IDs are zero-based and local to the view. Flat faces count toward `count` and appear in `groups.flat`. When present, `flat_records` lists their original indices in ascending order so the viewer can map a surviving record to a drawable face. All six groups are arrays, including when empty.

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
