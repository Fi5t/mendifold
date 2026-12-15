# Inspection and repair preview

## Purpose

Help people locate damaged areas on a whole model, examine individual elements, compare the actual repair and save a reviewed copy.

## Key Files

- `frontend/src/mesh.ts` derives areas, bounds, selection and camera state from engine data.
- `frontend/src/inspector.ts` and `frontend/src/Panel.tsx` manage asynchronous state and the Problems and comparison panels.
- `frontend/src/Viewport.tsx` schedules input and display updates. `renderer.ts` coordinates `surface.ts` (WebGL 2), `software.ts` (fallback), `projection.ts` (marker visibility) and `viewer.ts` (overlay and shortcuts).
- `frontend/tests/inspector.test.tsx` specifies comparison, focus, recovery and cancellation behavior.
- `frontend/tests/live.mjs` exercises the [desktop workflow](../../docs/desktop.md#try-the-desktop-app) in a browser.

## Core Types

```ts
type Finding = { ids: number[], uses?: number }
type Selection = { kind: Kind | null, area: number, edge: number | null }
type Scene = { model: Model, selection: Selection, camera: Camera,
               overlay: boolean, xray: boolean }
```

`Kind` is one of the six [finding keys](../contracts/desktop-mesh.md#geometry-and-findings). `edge` is the optional index of an edge or face in a selected area. The camera carries orientation, target, zoom, pan and view scale. A model extends a document with bounds and areas.

## Flow

1. **Start or replace.** Always launch empty. Wait for Open STL, a file drop or an explicit Load sample action. Show progress, with cancellation during analysis. Fit a successful load, reset overlays to Highlights on and X-ray off, and select the first nonempty category. Show filename, XYZ dimensions, “mm (assumed)”, record count and encoding. A failure leaves the previous view usable.
2. **Inspect.** Show a shaded two-sided model, XYZ orientation indicator, zoom and navigation hints alongside Problems. List nonzero findings first with counts and explanations. All checks includes zero counts, stored-normal mismatches, edge-connected components and the exact matching method. Show “Edge checks passed” only for the edge predicate. Keep contact warnings visible independently. Omit a grand total and a volume estimate.
3. **Locate.** For each kind separately, union findings transitively by shared point IDs. Keep every record. Sort areas by decreasing item count then decreasing bounding-box diagonal. Preserve encounter order on ties. Show a one-based position, total and XYZ box center. Selecting a row filters the overlay. Clicking a marker selects the same area in Problems. Changing area clears the individual selection. Previous and next cycle through the available areas or vertices.
4. **Examine.** Fixed-size rings and a leader identify subpixel locations. Use dashed hidden geometry in X-ray, visible selection outlines and a contrasting active element. Focus area, edge, face or vertex centers and magnifies that target with Highlights and X-ray on. Use finite fallback zoom for a single point. Step through individual edges or faces. For edges show length and incidence. Contacts navigate by vertex.
5. **Preview.** Choose preserve, ASCII or binary. When the verified result arrives, capture the latest inspection scene, including any camera, selection or overlay changes made while waiting. Present the verified result and compare counts for triangles, contacts and findings present on either side. Original and Repaired share a camera and keep separate selections. Derive increased, decreased, unchanged or absent contact messages from the counts. Show remaining contacts in amber and keep them selectable. An empty result list has no selection and no focus control.
6. **Finish or recover.** Save repaired copy targets only the reviewed candidate. A successful save names the path and displays any temporary file cleanup warning alongside it. A cancelled or failed save leaves comparison ready to retry. Back to inspection restores the captured scene and Preview action. A refused repair shows the reason, keeps the source and offers Focus remaining issue when a source location is available. String errors alone supply no new geometry.

## Invariants

- The panel and canvas describe the same document, kind and selection. Display rounding leaves grouping and counting intact.
- Active controls expose names, visible focus and toggle state. Progress, errors and selection changes are available as text. Red errors and amber contacts also differ by labels and symbols.
- Pointer focus leaves the canvas free of outlines. Keyboard focus stays visible. A stationary click away from markers leaves the camera, mesh and overlay unchanged. Begin a drag after five CSS pixels of travel.
- Coalesce motion before drawing. Clip diagnostic segments before sampling their depth. Keep markers in CSS pixels and preserve the same camera and selection across renderer changes.
- Only a verified current preview offers Save. Changing the requested encoding requires a new verification.

## Configuration

| Input | Effect |
| --- | --- |
| Drag or arrows on viewer | Orbit |
| Shift-drag or Shift-arrows | Pan |
| Wheel, plus or minus, zoom buttons | Zoom. Wheel zoom follows the pointer. |
| F or Fit, X or X-ray, Highlights | Fit, toggle occlusion display, toggle findings |
| Tab and Enter | Navigate and activate panel controls without a pointer |
| Theme switch | Light and dark appearance. Honor local preference when available and tolerate unavailable storage. |

Keep the model and scrollable controls reachable on resize. Run the [browser checks](../../docs/testing.md#browser-and-webview) to capture `inspection.png`, `focused.png` and `preview.png` under `build/bin/validation/`. Compare the selected edge and the before and after counts with [U1–U4](../architecture/acceptance.md#viewer-and-comparison).

## Extension Points

Adding a diagnostic requires a unit, explanation, severity, geometry mapping, keyboard route and zero-result behavior. A different rendering technique must preserve depth cues, alignment and selection at both model and defect scale.

## Related Specs

[Desktop contract](../contracts/desktop-mesh.md) · [Mesh definitions](mesh.md) · [Interaction checks](../architecture/acceptance.md#viewer-and-comparison)
