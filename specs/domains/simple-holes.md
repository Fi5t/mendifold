# Previewing one triangular fill

## Purpose

Let the desktop user review one new face over a selected opening and decide whether to save a copy. Identical STL bytes can represent a missing facet or an intentional opening. [ADR 006](../decisions/006-triangular-fill.md) permits this explicit preview while preserving [R5](../architecture/acceptance.md#engine-and-command) for ordinary desktop and CLI repair.

## Key Files

- `internal/mesh/hole.go` verifies the selection, planned surface and decoded candidate. `internal/mesh/contact.go` defines allowed contact. `internal/mesh/publish.go` handles publication.
- `app.go` binds the [desktop request](../contracts/desktop-mesh.md#triangular-fill) to the loaded source. `frontend/src/mesh.ts`, `frontend/src/inspector.ts` and `frontend/src/Panel.tsx` identify the opening and present the comparison.
- [Engine cases](../../internal/mesh/hole_test.go), [desktop integration](../../hole_integration_test.go) and [interaction checks](../architecture/acceptance.md#triangular-fill) cover the new path. [Guard tests](../../internal/mesh/guards_test.go) and [repair tests](../../cmd/mendifold/repair_test.go) retain ordinary refusals.

## Core Types

A selection pairs the current source ID with an unordered set of three distinct zero-based `View.Points` indices. A boundary use is the traversal of a single-use edge in its incident face. The cap is the one oriented triangle opposing all three boundary uses. Selection order conveys no winding information.

## Flow

1. On **Preview fill**, parse the retained source and resolve the supplied indices using [exact point identity](mesh.md#core-types). Require exactly three boundary edges in the entire input. They form one cycle on the selected noncollinear points, with one incoming and one outgoing use per point.
2. Require two opposed uses on every other edge, a connected incident fan at every vertex and positive-area, unique faces. Reject an existing copy of the cap in either winding. Keep every source record in order with its vertices in order. Append the cap without moving or adding points. Recompute normals.
3. Verify the complete plan. Require closed vertex links, two opposed uses per edge, unchanged component count and reliable nonzero signed volume for **each edge-connected shell**, including untouched shells. Either sign qualifies. Opposite signs on separate shells can cancel in a global sum.
4. Check [contact](intersections.md#flow) across the entire plan, including neighbors of the cap and pairs of unchanged faces. Allow disjoint faces or contact confined to a shared vertex or a full shared edge. Reject crossings, other touches, coplanar overlap and any inconclusive result. Run these checks independently of any earlier scan.
5. Encode and reparse. Check format, count, exact ordered coordinates and winding against the plan. Require zero stored-normal mismatches. Repeat topology, volume and whole-model contact checks on those bytes. Return the bytes and their decoded view only after every check succeeds.
6. On a geometric failure return a [typed refusal](repair-guidance.md#core-types) for `fill` with the reason and a safe action. Use only verifiable source locations. When the failing check cannot identify a source site, give the reason in text and supply an empty array. Cancellation, invalid STL and unsupported formats use the [error channel](../contracts/desktop-mesh.md#error-propagation). All failures discard partial results.

## Invariants

- The source stays intact. The only permitted surface change is one appended triangle. Regenerated normals describe the serialized geometry.
- Ordinary repair refuses surviving openings. Saving a cap requires a verified candidate from an explicit [fill preview](inspector.md#triangular-fill).

| ID | Required behavior |
| --- | --- |
| SH1 | Select the opening left by one missing tetrahedron face. Recover the oriented face, four vertices, six opposed edges and closed links. Ordinary repair still refuses. |
| SH2 | Treat the same bytes as an intentional opening. Require identical diagnostics and zero automatic fills in both cases. |
| SH3 | Refuse the [obstructed cap](../research-mesh.md#a-triangular-boundary-can-hide-a-collision) even with zero remaining boundary edges. Repeat after scaling and check a clear control at each scale. |
| SH4 | Refuse a lone triangle, a pinched fan, four boundary edges, two openings, coplanar overlap or a cap collapsing on conversion. Reject even a non-collapsing coordinate change. Preserve the source and explain the failure. |
| SH5 | Accept any permutation of the selected triple for the current source. Reject missing, malformed, mismatched or expired selections. |
| SH6 | Require explicit opt-in, show one added face, focus either side and let the user save the verified copy or return to inspection. |
| SH7 | Cancel or replace a pending fill. Ignore obsolete results and restore the previous snapshots once if cancellation crosses a commit. |

## Configuration

Preserve input encoding by default. A requested conversion must meet the [conversion limits](mesh.md#configuration) and keep **every** decoded coordinate equal, including on unrelated shells. The three-edge limit applies regardless of physical size. The CLI has no fill option.

## Extension Points

Multiple openings, polygon triangulation, new vertices and combined cleanup need separate selection, preservation and verification rules. The [research counterexample](../research-mesh.md#a-triangular-boundary-can-hide-a-collision) remains a regression case for any extension.

## Related Specs

[Desktop guide](../../docs/desktop.md#fill-a-triangular-opening) · [Desktop contract](../contracts/desktop-mesh.md#triangular-fill) · [Verified preview](../decisions/001-verified-preview.md) · [Repair guidance](repair-guidance.md) · [Acceptance](../architecture/acceptance.md#triangular-fill)
