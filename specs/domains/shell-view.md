# Viewing edge-connected shells

## Purpose

Browse [edge-connected parts](inspector.md#component-selection) on import and preview without a scan. Selection is independent of Problems and supplies no [orientation verdict](inspector.md#shell-navigation).

## Key Files

- `internal/mesh/mesh.go` and `internal/mesh/view.go` assign [membership](../contracts/desktop-mesh.md#shell-membership).
- `frontend/src/mesh.ts` groups faces. `frontend/src/inspector.ts` owns selection. `frontend/src/Panel.tsx` and `frontend/src/Viewport.tsx` provide controls.
- `frontend/src/projection.ts` resolves hits. `frontend/src/renderer.ts` coordinates WebGL and software drawing. See [verification](../architecture/acceptance.md#viewer-and-comparison).

## Core Types

A shell here means a maximal set of nondegenerate faces linked transitively by shared full undirected edges of any incidence. It may be open. A shared point alone keeps components separate. Each drawable record, including a duplicate, belongs to exactly one component.

`Model.components: number[][]` groups drawable indices by zero-based component ID. For `component_ids = [0,1,0]` the groups are `[[0,2],[1]]`. A preceding flat record shifts STL record numbers only.

## Flow

1. Start with all shells. Show `edge_connected_components` as the total. Enable stepping even for one shell. Disable Focus and Show all until selection. At zero explain that there are no drawable faces and disable all shell controls.
2. Click the frontmost surface or cycle by keyboard or panel. Show the one-based position, total and member face count. Tint the selection amber and outline it in context. Keep framing, finding markers and whole-model counts.
3. Focus fits the selected faces and enables X-ray. Show all clears the shell highlight and fits the model.
4. Keep separate selections on Original and Repaired with a [shared camera](inspector.md#flow). Back restores the captured source scene. Replacement starts with all shells.

## Invariants

- Membership follows [mesh topology](mesh.md#flow) even when faces overlap on screen. Selection and finding-area grouping remain independent.
- Switching renderer, theme or X-ray preserves the active component. Text identifies selection independently of color.
- Repair, preview and Save use the complete document and the usual verified candidate.

| ID | Input and expected observation |
| --- | --- |
| SV1 | Two disjoint tetrahedra give two four-face selections. Alternate their records to get `[0,1,0,1,0,1,0,1]`. Touch at one vertex. Both remain selectable and the contact stays visible. |
| SV2 | Share one full edge between two otherwise separate tetrahedra. Expect one eight-face selection, including all four incident faces at the overloaded edge. |
| SV3 | Add a flat record and a reversed duplicate to a tetrahedron. Expect `[0,0,0,0,0]`. All-flat input gives `[]`, an explanation and no active selection or navigation. |
| SV4 | Pick overlapping surfaces from opposite sides. Wrap both ways, focus a tiny second shell and show all. Check panel text, outline and framing in WebGL and software. Reopen to clear selection. |
| SV5 | Preview and save the disjoint pair with the first shell selected and again with Show all. Require identical bytes for the same format, with both shells in their original positions. |

## Configuration

Use the [desktop limits](../contracts/desktop-mesh.md#input-routes) and [viewer shortcuts](inspector.md#configuration).

## Extension Points

Cross-check the interleaved [SO2 records](shell-orientation.md#invariants) against SV1 using the [record mapping](../contracts/desktop-mesh.md#independent-solids).

## Related Specs

[Desktop contract](../contracts/desktop-mesh.md) · [T1–T3](../architecture/acceptance.md#engine-and-command) · [U2–U5](../architecture/acceptance.md#viewer-and-comparison)
