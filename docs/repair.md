# Mesh inspection and repair

The [Go mesh engine](../internal/mesh) powers the desktop viewer and CLI. It works in the input coordinate frame and uses exact equality of decoded XYZ triples. Nearby points remain distinct. Binary32 coordinates promote exactly to binary64, and signed zero is normalized.

## Reading an STL

A complete binary layout takes precedence even when the header starts with `solid`. The little-endian facet count at byte 80 must give a total length of `84 + 50 × count`. Otherwise the parser expects an ASCII solid with one or more triangular facets and an `endsolid` line. Keywords are case-insensitive. A supplied footer name must match the header after whitespace normalization. Vertices must be finite.

## Interpreting an assessment

Each undirected edge contributes at most one failure. One face leaves a boundary, more than two produce an overincident edge, and two faces traversing the edge in the same direction indicate inconsistent winding.

A repeated unordered vertex triple counts as a duplicate even when reversed. Repeated vertices or exact collinearity make a face degenerate. Degenerate faces count toward the total but contribute no edges, components, or normal checks. Other duplicates still contribute edge uses.

A nonempty mesh passes when every edge has two opposite uses and there are no duplicate or degenerate faces. Three diagnostics are independent of that result.

- **Components** connect through shared edges. Separate closed shells can pass.
- **Vertex contacts** occur where the faces around a vertex form disconnected groups. Two shells touching at just one point can pass with one contact.
- **Stored normals** count as mismatches when zero, nonfinite, or not positively aligned with the face. The engine falls back to exact arithmetic when rounding makes direction or alignment uncertain.

## Repair sequence

1. Remove duplicate and degenerate records, then rebuild topology. Discard a tiny closed patch only when it has consistent winding and one unambiguous retained parent. Removal must leave two opposed uses at each attachment. Independent shells survive regardless of size.
2. Propagate winding across two-use edges. Flip the smaller set of faces in each region, keeping the starting orientation on ties. Open boundaries or contradictory constraints stop repair.
3. For each remaining four-use edge, pair the two forward uses with the two reverse uses to maximize the sum of radial direction dot products. A score gap of 10⁻¹² or less is ambiguous. Split each pair at its own displaced midpoint. If the radial sum has length below 10⁻⁹, use the edge axis crossed with the forward radial direction. Try the preferred displacement, then its opposite.
4. Encode the result, compute normals from the encoded vertices, and reparse the bytes. Verify the planned geometry, distinct vertices, winding, edge validity, and normals. Check for unintended contact or overlap in candidate pairs involving at least one changed facet, using exact predicates on decoded coordinates.

An unsafe or ambiguous edit leaves the destination untouched. Passing these checks does not certify exterior orientation, intersections between unchanged facets, or printability.

## Repair limits

All maxima are inclusive. `D` is the retained parent's bounding-box diagonal and `A` its area. The engine scales differences by powers of two before computing ratios to avoid overflow and underflow. If it cannot establish a required bound, it refuses the repair.

| Scope | Maximum |
| --- | --- |
| One discarded patch | 18 faces, diagonal / D ≤ 0.01, area / A ≤ 3 × 10⁻⁶, absolute oriented-volume sum / D³ ≤ 2 × 10⁻¹¹ |
| Total discards | 22 patches and 198 faces |
| Per retained parent | Sum of area ratios ≤ 5 × 10⁻⁵ and sum of volume ratios ≤ 3 × 10⁻¹⁰ |
| Splits | 19 edges, 71 touched source faces and at most 147 replacement faces |
| Midpoint offset | `L` is the smaller of 10% of edge length and 0.000002 model units. Encoding error ≤ L. Displacement ≤ 2L from the original midpoint and ≤ 2L from the encoded endpoints' midpoint, recomputing L for those endpoints. |
| Encoding conversion | Movement ≤ 10⁻⁶ of the planned diagonal. Area and oriented-volume changes each ≤ 0.01% of the absolute planned measure. A zero baseline permits zero drift. |

Encoded split points must also remain distinct from prior points and the encoded original midpoint. The [independent sample checks](testing.md#sample-geometry) measure the combined effect of these edits on a real model.
