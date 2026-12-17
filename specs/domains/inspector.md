# Inspection and repair preview

## Purpose

Help people locate damaged areas on a whole model, examine individual elements, compare the actual repair and save a reviewed copy.

## Key Files

- `frontend/src/mesh.ts` derives areas, bounds, selection and camera state from engine data.
- `frontend/src/inspector.ts` and `frontend/src/Panel.tsx` manage asynchronous state and the Problems and comparison panels.
- `frontend/src/Viewport.tsx` schedules input and display updates. `renderer.ts` coordinates `surface.ts` (WebGL 2), `software.ts` (fallback), `projection.ts` (marker visibility) and `viewer.ts` (overlay and shortcuts).
- `frontend/tests/inspector.test.tsx` specifies comparison, focus, recovery and cancellation behavior.
- [Scan state tests](../../frontend/tests/scan.test.tsx) and [panel tests](../../frontend/tests/scan-panel.test.tsx) cover document lifetime and keyboard interaction.
- [Orientation state tests](../../frontend/tests/orientation.test.tsx) and [panel tests](../../frontend/tests/orientation-panel.test.tsx) exercise the opt-in and shell controls.
- [Proximity state tests](../../frontend/tests/near.test.tsx) and [panel tests](../../frontend/tests/near-panel.test.tsx) check independent scans and point selection.
- [Fill state](../../frontend/tests/hole.test.tsx), [controls](../../frontend/tests/hole-panel.test.tsx) and [browser checks](../../frontend/tests/hole-live.mjs) exercise explicit selection and comparison.
- `frontend/tests/live.mjs` exercises the [desktop workflow](../../docs/desktop.md#try-the-desktop-app) in a browser.

## Core Types

```ts
type Finding = { ids: number[], uses?: number }
type Selection = { kind: Kind | null, area: number, edge: number | null,
                   component?: number, previous?: Selection,
                   intersection?: { index: number, drawable: [number, number] },
                   near?: { index: number, ids: [number, number] },
                   shell?: { index: number, drawable: number[] },
                   guidance?: { index: number, location: RepairLocation },
                   cap?: [number] }
type ScanState = { status: 'running' | 'canceled' }
               | { status: 'failed', message: string }
               | { status: 'complete', result: ScanResult }
type Scene = { model: Model, selection: Selection, camera: Camera,
               overlay: boolean, xray: boolean }
```

`Kind` is one of the six [finding keys](../contracts/desktop-mesh.md#geometry-and-findings). `edge` is the optional index of an edge or face in a selected area. The camera carries orientation, target, zoom, pan and view scale. A model adds bounds, areas and [component face lists](shell-view.md#core-types). `selection.component` indexes `model.components` from zero. Outside scan focus, `undefined` means all shells.

The inspector stores `state.scans: Record<string, ScanState>` by `model.id`. A missing entry means unexamined. Only a complete [ScanResult](../contracts/desktop-mesh.md#intersection-scan) supplies counts, including zero.

`state.near: Record<string, NearState>` holds [nearby vertex results](../contracts/desktop-mesh.md#near-vertices) separately by the same document ID. Use the same states with `NearResult` on completion.

The inspector stores `state.refusal: Refusal | null` for the current source. `Refusal` and `RepairLocation` in `frontend/src/inspector.ts` expose the [shared wire fields](repair-guidance.md#core-types). A guidance index addresses `refusal.locations` from zero.

## Flow

1. **Start or replace.** Always launch empty. Wait for Open STL, a file drop or an explicit Load sample action. Show progress, with cancellation during analysis. Fit a successful load, reset overlays to Highlights on and X-ray off, and select the first nonempty category. Show filename, XYZ dimensions, “mm (assumed)”, record count and encoding. A failure leaves the previous view usable.
2. **Inspect.** Show a shaded two-sided model, XYZ orientation indicator, zoom and navigation hints alongside Problems. List nonzero findings first with counts and explanations. All checks includes zero counts, stored-normal mismatches, edge-connected components and the exact matching method. Show “Edge checks passed” only for the edge predicate. Keep contact warnings visible independently. Omit a grand total and a volume estimate.
3. **Locate.** For each kind separately, union findings transitively by shared point IDs. Keep every record. Sort areas by decreasing item count then decreasing bounding-box diagonal. Preserve encounter order on ties. Show a one-based position, total and XYZ box center. Selecting a row filters the overlay. Clicking a marker selects the same area in Problems. Changing area clears the individual selection. Previous and next cycle through the available areas or vertices.
4. **Examine.** Fixed-size rings and a leader identify subpixel locations. Use dashed hidden geometry in X-ray, visible selection outlines and a contrasting active element. Focus area, edge, face or vertex centers and magnifies that target with Highlights and X-ray on. Use finite fallback zoom for a single point. Step through individual edges or faces. For edges show length and incidence. Contacts navigate by vertex.
5. **Preview.** Choose preserve, ASCII or binary. When the verified result arrives, capture the latest inspection scene, including any camera, selection or overlay changes made while waiting. Present the verified result and compare counts for triangles, contacts and findings present on either side. Original and Repaired share a camera and keep separate selections. Derive increased, decreased, unchanged or absent contact messages from the counts. Show remaining contacts in amber and keep them selectable. An empty Problems list has no ordinary defect to select or focus.
6. **Finish or recover.** Save repaired copy targets only the reviewed candidate. A successful save names the path and displays any temporary file cleanup warning alongside it. A cancelled or failed save leaves comparison ready to retry. Back to inspection restores the captured scene and Preview action. A [refused repair](#repair-guidance) keeps the source available for inspection and retry.

### Repair guidance

- Prefer [`PreviewGuided`](../contracts/desktop-mesh.md#guided-preview). On refusal, announce the attempted operation, explanation and next action. Show the first validated location with its kind, zero-based record and full XYZ values. Label a parent region approximate. Arrival leaves keyboard focus, camera and ordinary selection in place.
- Tab to **Focus location** and use Enter or Space to call `ui.focusGuidance(index: number)`. Start at the first location. Set `scene.selection.kind` to `null`, keep the ordinary selection in `previous` and store `{ index, location }` in `scene.selection.guidance`. Frame the supplied points with Highlights and X-ray on. Draw the selected point, segment or triangle on the original model. Use finite zoom for a single point.
- For multiple locations, **Previous location** and **Next location** wrap in evidence order. Keep keyboard focus on the activated button. Update the location text, one-based position and total, selected state, camera and highlight together. Announce a location as selected only while it is active.
- **Dismiss guidance** calls `ui.dismiss()` to clear the refusal and restore the ordinary selection, including any component. When the dismissed button had keyboard focus, return focus to Preview. A new attempt clears old guidance. Ignore stale or cancelled results.
- With empty or invalid evidence, keep the reason, explanation of the missing location and next action. Omit focus and stepping controls. Plain errors, including filesystem failures and legacy Preview rejections, offer text recovery only. A refusal supplies neither comparison nor Save.

### Triangular fill

- In inspection, `holeVertices(model)` checks that the source has at least three drawable faces, exactly three open edges forming one cycle and five empty finding groups. This makes an opening available for review. Go still verifies the [whole surface](simple-holes.md#flow).
- While **Open boundaries** is selected or current guidance reports `open_boundary`, offer **Preview fill** once for that cycle. Warn that the opening may be intentional. Keep **Preview repair** available separately. For an eligible `open_boundary` refusal, suggest **Preview fill** only if the opening is unintended. Loading, selecting, focusing, scanning and receiving guidance leave the opening intact.
- On activation, `ui.previewHole(format)` captures the current source ID and three point IDs and calls [`PreviewHole`](../contracts/desktop-mesh.md#triangular-fill) with the chosen encoding. Default to **Same as input**. Prevent repeat activation while busy. Support Cancel or Esc and discard stale responses. On refusal show [guidance](#repair-guidance) on the source. On a missing method, invalid result or failed verification, keep inspection available without Save.
- Before entering comparison, check the returned source, candidate ID, edge verdict, component count, absence of disconnected fans, unchanged points and ordered source faces, and one extra final face on the selected points. Set `preview.hole` for this comparison. Show **1 face added** and the warning on both sides. Start on Repaired with just the last face selected via `selection.cap`. Initialize Original with the shell and finding selection at completion, including any edge chosen while the request was pending.
- On Original, **Focus opening** replaces that selection with the three open edges and frames them. **Focus added face** on Repaired frames the cap. Both call `ui.focusHole()` to enable Highlights and X-ray. Keep the shared camera and each side’s selection. Save uses the verified candidate on either side. Back restores the scene captured at completion and removes the comparison and Save action.
- Support Tab, Enter and Space with visible focus. Move keyboard focus to Repaired on entering comparison. On Back return it to **Preview fill** when available, otherwise to **Preview repair**. A new source clears the prior selection, comparison and guidance even if its point IDs repeat.

### Component selection

- A visible marker takes priority. Otherwise a primary click selects the frontmost face’s shell from either winding. A drag or a click on empty space leaves selection intact.
- `ui.selectComponent(index: number)` enables Highlights and preserves the camera and current finding. `ui.stepComponent(delta: number)` wraps. From all shells, Next starts at the first and Previous at the last.
- `ui.focusComponent()` fits member bounds with X-ray on. `ui.showAll()` clears the component and fits the whole model. Finding navigation preserves the component.
- Pair and [orientation focus](#shell-navigation) temporarily replace the ordinary selection. **Back to checks** restores `previous`, including the component. Selecting a new component exits scan focus and retains the previous finding.
- Repaired starts with all shells. Switching sides restores that side’s selection. Back restores the source selection captured when Preview completed.

### Intersection navigation

- `ui.scan()` checks intersections on the displayed model, including either side of comparison. Both scan modes share progress, Cancel or Esc, cancellation and failure messages, and retry. Completion leaves the camera and selection in place.
- Show conflicting pairs and distinct affected faces separately. Identify examples by zero-based STL record numbers. Disclose how many examples are available when capped.
- Keyboard users can navigate examples and invoke `ui.focusPair(index: number)`. Set `kind` to `null` and store the example index and its matching drawable pair. Frame both triangles and turn on Highlights and X-ray to show both outlines. `ui.clearPair()` restores ordinary defect selection.
- Keep scans with their documents across comparison switches. A new source clears both entries. A new preview or Back discards the previous candidate entry. Ignore stale completions and progress under the [job rules](../contracts/desktop-mesh.md#job-and-document-lifetime).

### Nearby vertices

- Show **Nearby vertices** after Intersections only for a displayed model with open boundaries. Before Scan explain the experimental [relative threshold](near-vertices.md#flow), the shortest positive incident edge at either endpoint and the possibility of intentional gaps. No scan runs on load.
- **Scan** calls `ui.scanNear()`. Distinguish unrequested, running, canceled, failed and complete. Block duplicate requests while busy. Allow Cancel or Esc and retry. A missing method, failed validation or incomplete search supplies no totals or examples. Preserve the separate intersection and orientation results.
- On completion show the total pair count and boundary vertex count. Disclose the first 100 limit when capped. With zero pairs omit focus and navigation. Otherwise start with the first example without moving the camera. Give both zero-based IDs and full XYZ positions, distance and scale in model units and the ratio. Show “unavailable” for each null measurement.
- **Focus nearby pair** calls `ui.focusNear(index)`. For multiple examples Previous and Next wrap in report order and focus the new pair. Announce the one-based example position and selected state. Store the index and exact IDs in `selection.near`. Frame both points with Highlights and X-ray on. Label each ring by ID and keep it at the projected point even when the gap is subpixel.
- **Back to checks** clears the highlight via `ui.clearPair()`, restores the previous ordinary selection including any component and returns keyboard focus to the focus button. Use Tab, Enter and Space throughout.
- Switching comparison sides cancels a running scan. Retain completed results with their own documents. Back drops candidate results and restores the captured source selection, falling back to the ordinary selection if its proximity result is no longer complete. A successful new load clears both sets of results. Ignore late progress and responses under the [job rules](../contracts/desktop-mesh.md#job-and-document-lifetime).

### Shell navigation

- **Treat shells as independent solids** is a checkbox, off by default for each new model. Scope the choice to the displayed model. On Scan call `ui.scan(true)` for [`ScanSolids`](../contracts/desktop-mesh.md#independent-solids) when checked and `ui.scan()` for `Scan` otherwise. Changing the checkbox alone supplies no verdict.
- Use the same `ScanState` keyed by `model.id`. Starting either scan clears that model’s previous shell verdict and focus. Ignore late results. Only a complete result with `shells` supplies orientation. An empty array means no drawable shells. Show each shell’s status and reason as text, including indeterminate cases.
- Allow keyboard focus on a result. `ui.focusShell(index: number)` frames and highlights all its faces. Set `scene.selection.kind` to `null` and `scene.selection.shell` to `{index, drawable}` using the zero-based shell index and [mapped face indices](../contracts/desktop-mesh.md#independent-solids). Pair and shell focus are mutually exclusive. `ui.clearShell()` restores ordinary check selection.
- Keep results and focus local to the displayed snapshot under the same comparison, Back and replacement rules as intersection results. The checked state and shell selection leave repair and Save unchanged.

## Invariants

- The panel and canvas describe the same document, kind and selection. Display rounding leaves grouping and counting intact.
- Active controls expose names, visible focus and toggle state. Progress, errors and selection changes are available as text. Red errors and amber contacts also differ by labels and symbols.
- Show the canvas focus ring only for keyboard focus. Begin a drag at five CSS pixels of travel. Only clicks within the same document can pick a marker or shell.
- Coalesce motion before drawing. Clip diagnostic segments before sampling their depth. Keep markers in CSS pixels and preserve the same camera and selection across renderer changes.
- Only a verified current preview offers Save. Changing the requested encoding requires a new verification.

## Configuration

| Input | Effect |
| --- | --- |
| Drag or arrows on viewer | Orbit |
| `[` and `]` in the viewer, Previous and Next component buttons in the panel | Cycle through [shells](shell-view.md#flow). Left and Right also step while either button has focus. |
| Shift-drag or Shift-arrows | Pan |
| Wheel, plus or minus, zoom buttons | Zoom. Wheel zoom follows the pointer. |
| F or Fit, X or X-ray, Highlights | Fit, toggle occlusion display, toggle finding and shell highlights without clearing selection |
| Tab, Enter and Space | Navigate and activate panel controls without a pointer |
| Theme switch | Light and dark appearance. Honor local preference when available and tolerate unavailable storage. |

Keep the model and scrollable controls reachable on resize. Run the [browser checks](../../docs/testing.md#browser-and-webview) to capture `inspection.png`, `focused.png` and `preview.png` under `build/bin/validation/`. Compare the selected edge and the before and after counts with [U1–U4](../architecture/acceptance.md#viewer-and-comparison).

## Extension Points

Check new [repair locations](repair-guidance.md#core-types) with keyboard navigation, exact source membership and text-only recovery. Preserve ordinary selection independently of the guidance highlight.

Adding a diagnostic requires a unit, explanation, severity, geometry mapping, keyboard route and zero-result behavior. A different rendering technique must preserve depth cues, alignment and selection at both model and defect scale.

## Related Specs

[Desktop contract](../contracts/desktop-mesh.md) · [Intersection checks](intersections.md#invariants) · [Shell orientation](shell-orientation.md#invariants) · [Mesh definitions](mesh.md) · [Interaction checks](../architecture/acceptance.md#viewer-and-comparison)
