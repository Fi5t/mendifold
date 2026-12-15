# Mesh inspection and bounded repair

## Purpose

Inspect the exact coordinates of an ASCII or binary STL, explain each failing element and produce a verified local repair when the edits are unambiguous and bounded.

## Key Files

- `internal/mesh/input.go`, `internal/mesh/stl.go` and `internal/mesh/mesh.go` implement the shared input API, STL grammar, point identity and diagnostics.
- `internal/mesh/repair.go`, `internal/mesh/contact.go` and `internal/mesh/publish.go` implement edit guards, contact checks and verification of serialized geometry.
- `internal/mesh/guards_test.go` and `internal/mesh/fixture_test.go` exercise the engine against synthetic cases and the fixture.

## Core Types

```go
type point = [3]float64
type triangle = [3]point
type indexedFace [3]int
type edge [2]int
```

A facet carries three ordered vertices and an advisory stored normal. A vertex ID names a finite decoded triple in first encounter order. Promote binary32 exactly, normalize signed zero and compare coordinates exactly. An edge key orders its endpoints by ID. Each use stores the face and traversal direction. A vertex link joins the two incident edges at that vertex for each nondegenerate incident face.

## Flow

1. Prefer a complete binary layout, even with a `solid` header. Read the little-endian unsigned count at byte 80 and check `84 + 50 × count` against byte length in wide arithmetic before allocating. Otherwise require an ASCII `solid` line, one or more `facet normal` records, each with `outer loop`, three `vertex` triples, `endloop` and `endfacet`, then `endsolid`. Match grammar keywords case-insensitively in both clients. Keep names case-sensitive. Allow whitespace, CRLF, signed decimals and exponents. An optional footer name matches the header after whitespace normalization. Reject empty inputs, NUL in ASCII, extra content, incomplete records and nonfinite vertices. Stored normals can be unusable.
2. Count all records and unique points. Count each repeated unordered triple after its first occurrence, including reversed copies. Count repeated-vertex or exactly collinear triangles separately. Exclude degenerates from drawable faces, incidence, components and normal checks. Duplicate nondegenerate faces still contribute uses.
3. Count each affected undirected edge once. One use means open, more than two means overincident, exactly two in the same direction means inconsistent winding. Face components connect through full edges of any incidence. Count a vertex contact once per disconnected vertex link. Flag zero, nonfinite or nonpositively aligned stored normals on nondegenerate faces.
   Bound rounding error across all three cross-product components before normalizing. If any error could materially affect the direction, compute the cross product exactly from the decoded vertices. Resolve uncertain alignment signs with an exact dot product. Apply these checks to the saved geometry as well as the input.
4. Repair removes redundant and degenerate records, rebuilds topology and considers only small attached closed sheets. Partition faces across two-use edges. A removable patch must be internally closed and consistently wound, have a unique retained parent and leave exactly two opposed parent uses at each attachment. Reject ambiguous or nested ownership and exhausted limits. Preserve independent shells of every size.
5. Propagate local winding across two-use edges, choosing the smaller flip set per region and keeping the starting orientation on ties. Refuse surviving boundaries and contradictory constraints. Freeze the remaining overloaded edges and their incident retained faces before splitting.
6. For each residual four-use edge, pair its two forward and two reverse uses to maximize the sum of paired radial unit-vector dot products perpendicular to the edge. Reject a score gap ≤ 1e-12. Split each pair at its own displaced midpoint. Use the radial sum, or the axis crossed with the forward radial when the sum length is below 1e-9. Try that direction then its opposite. Split the unique descendant carrying the edge and preserve winding.
7. Serialize in the requested format with normals recomputed from encoded vertices. Reparse and check format, planned coordinates, count, distinctness, orientation, edge validity, zero normal mismatches and the conversion bounds. Test all overlapping bounding-box pairs involving at least one replacement or rounded facet with exact predicates on decoded points. Allow only intended shared vertices or edges. Refuse crossings, coplanar overlap and uncertain results.
8. Preserve an edit ledger for verification, including removed records, patch attachments and measures, source faces, paired uses, proposed and encoded points, replacement ancestry, contact pairs and disconnected-link locations. Return a verified candidate or an actionable refusal. Publication is separate.

## Invariants

- `edge_valid` requires a nonempty mesh with zero duplicate and degenerate records and exactly two opposite uses per edge.
- Contacts, component count and stored-normal mismatches are independent diagnostics. A wholly reversed shell may pass.
- The original coordinate frame, axes, scale, protected shells and geometry outside permitted edits survive. Re-repair preserves the canonical oriented surface.
- The same build, input bytes and options produce deterministic STL bytes and diagnostics modulo paths.

## Configuration

All maxima are inclusive. D is the retained parent's bounding-box diagonal and A its area. Compute dimensionless ratios from power-of-two scaled differences before quadratic and cubic operations. Refuse if a needed comparison cannot be established.

| Scope | Maximum |
| --- | --- |
| One discarded patch | 18 faces, diagonal / D ≤ 0.01, area / A ≤ 3e-6, absolute oriented-volume sum / D³ ≤ 2e-11 |
| All discards | 22 patches, 198 faces, and per parent summed area ratios ≤ 5e-5 and summed volume ratios ≤ 3e-10 |
| Residual footprint | 19 edges, 71 retained source faces, 147 replacement facets |
| Split | Offset limit L = min(10% of edge length, 0.000002 model units). Encoding error ≤ L. Distance from original midpoint ≤ 2L and from encoded endpoints' midpoint ≤ twice L recomputed on those endpoints. Encoded split points remain distinct from prior points and the encoded original midpoint. |
| Conversion | Motion ≤ 1e-6 of the planned candidate diagonal. Absolute area and oriented-volume changes each ≤ 1e-4 times the absolute corresponding planned measure. A zero baseline permits zero drift. |

## Extension Points

A broader repair needs synthetic refusals, independent measurements on emitted bytes and an explicit update to the affected guards. Fixture shape budgets apply separately from conversion limits.

## Related Specs

[CLI and JSON](../contracts/cli-mesh.md) · [Desktop geometry](../contracts/desktop-mesh.md) · [Acceptance](../architecture/acceptance.md) · [Repair limits](../../docs/repair.md#repair-limits)
