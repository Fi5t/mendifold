# Mesh diagnostics and repair feasibility

Research for the improvements worktree, starting at `df5132d`. These are prototype decisions and counterexamples. The [mesh rules](domains/mesh.md), [CLI](contracts/cli-mesh.md), [desktop](contracts/desktop-mesh.md) and [acceptance matrix](architecture/acceptance.md#engine-and-command) remain the behavior references. The measurements below used small synthetic inputs in JavaScript (V8, binary64), outside Mendifold. The [triangular fill decision](decisions/006-triangular-fill.md) and [acceptance cases](architecture/acceptance.md#triangular-fill) define the desktop scope and the checks required on Mendifold itself.

| Question | Original recommendation | Evidence required to proceed |
| --- | --- | --- |
| Is a shell inverted? | Defer automatic warnings and flips. Prototype a read-only check under an explicit solid model. | Correct containment depth, reliable signs and abstention on ambiguous inputs (T2, T3, R3). |
| Can a small opening be filled? | Preserve refusal. Explore a user-selected triangular cap in preview only. | Independent intersection and topology checks on encoded geometry, plus an explicit choice to close the opening (T1, R4–R6). |
| Are two vertices suspiciously close? | Preserve exact identity and avoid automatic welding. | Check [NV1–NV5](architecture/acceptance.md#near-vertices) against exhaustive comparisons. Distinguishing cracks from intentional gaps remains unresolved. |

## Orientation depends on containment

[CGAL 6.2.1 on orientation](https://doc.cgal.org/6.2.1/PMP_Mesh_repair/index.html) distinguishes orienting each surface outward from orienting surfaces together to bound a volume. Its [point classification](https://doc.cgal.org/6.2.1/Polygon_mesh_processing/classCGAL_1_1Side__of__triangle__mesh.html) uses crossing parity and documents the effect of nested surfaces. For a finite solid with alternating material and void, normals point from material into air. A cavity wall therefore points inward relative to the region it encloses. An assembly of independent nested parts can imply a different interpretation.

**Measured counterexample.** Take the origin and the three positive axis intercepts at 8 as vertices 0–3. Use outward faces `123, 032, 013, 021`. Make two copies scaled about (2,2,2) by 1/2 and 1/4 and reverse the middle shell. Summing `det(a,b,c)` over oriented triangles gave six times signed volume of +512, −64 and +8. A negative-sign warning falsely marks the cavity. Reversing the island changes the total from +456 to +440. A positive-total check misses that error.

**Prototype test.** First require closed, consistently wound components with manifold vertex links, no duplicate or degenerate facets and complete checks for self-intersections and inter-shell contact. A check limited to edited faces cannot establish this. For each connected shell, classify one of its vertices against each other shell separately. Once surfaces are proven disjoint, the whole connected shell lies on the same side. A shell centroid can lie inside its own child. Use boxes only to exclude candidates. Count strict containers and expect positive sign at even depth, negative at odd depth. Compute signs in a local frame with a certified error bound and exact fallback on decoded coordinates.

Require zero warnings on the three shells above and two disjoint outward shells. Reverse each in turn and identify only that shell under the stated model. Repeat after face reordering and an exactly representable translation. Require an indeterminate result for touch, crossing, open input, zero volume, unresolved boundary hits or exhausted work budget. Without a solid interpretation, expose measurements only.

## A triangular boundary can hide a collision

[VTK 9.7 nightly, 2026-12-16](https://vtk.org/doc/nightly/html/classvtkFillHolesFilter.html) warns that even the outside of a flat sheet forms a loop whose fill overlaps the sheet. [CGAL 6.2.1 on hole filling](https://doc.cgal.org/6.2.1/PMP_Mesh_repair/index.html) describes a patch quality objective and possible self-intersections for complex loops. Even a single triangle can intersect unrelated faces.

**Measured counterexample.** Remove face `021` from the first tetrahedron. Add a closed tetrahedron on (1,1,−1), (1,1,1), (2,1,1), (1,2,1) in the same face order. Restoring `021` reduced the count of edges lacking two opposed uses from 3 to 0. Midpoints of the three edges crossing z = 0 gave (1,1,0), (1.5,1,0) and (1,1.5,0), all strictly inside the cap. The new face cuts the second shell. Scaling both tetrahedra down preserves the crossing.

**Prototype test.** Use the first tetrahedron alone as the positive control. Restrict a trial to one simple three-edge boundary with three distinct noncollinear vertices, one incoming and one outgoing boundary use each, manifold incident fans and otherwise clean geometry. Add one face opposing all three uses with no new vertices. Reparse the encoded candidate and independently check the exact face delta, unchanged original coordinates and winding, closed links, opposed edges and nonzero volume. Test the cap against every potentially overlapping face, including neighbors. Allow only the intended common simplex. Reject the obstructed case above, a lone triangle, coplanar overlap, a pinched loop, a four-edge opening, rounding collapse or inconclusive checks. A successful control still cannot distinguish a missing face from an intentional opening with the same bytes. Keep automatic filling deferred.

**Desktop application.** The [selected triangular fill](domains/simple-holes.md) uses this clear and obstructed pair as SH1 and SH3. The numbers in `021` name the geometric vertices defined above. Resolve their [source point indices](contracts/desktop-mesh.md#triangular-fill) from the loaded view before requesting a preview. Only a verified candidate is eligible for a separate Save. Ordinary repair keeps its refusal.

## Proximity depends on feature scale and encoding

[Fusion mesh export](https://help.autodesk.com/cloudhelp/ENU/Fusion-Mesh/files/MESH-SAVE-AS-MESH.htm) offers multiple export units. The [Library of Congress binary STL layout](https://www.loc.gov/preservation/digital/formats/fdd/fdd000505.shtml) records coordinates in 32-bit floats. A fixed model-space radius has no universal physical meaning. A whole-scene diagonal also grows when a distant part is added.

**Measured threshold sweep.** For two distinct nonadjacent vertices let L be the smaller of their shortest positive incident edge lengths. The experiment used `0 < distance / L ≤ 2^-20`. For each L below, test axis-aligned distances L times `2^-21, 2^-20, 2^-19` in order. Each cell lists the three inclusion decisions.

| L | Fixed radius 2^-20 | Direct binary64 squares of distance and relative radius | `Math.hypot(dx,dy,dz) / L` |
| --- | --- | --- | --- |
| 2^-600 | yes yes yes | yes yes yes | yes yes no |
| 1 | yes yes no | yes yes no | yes yes no |
| 2^600 | no no no | yes yes yes | yes yes no |

Both squares underflowed to zero or overflowed to infinity at the extremes. Separately, `Math.fround(1 + 2^-25)` returned 1 while `Math.fround(2^-25)` preserved the gap from zero. Translation before binary32 encoding can erase a pair entirely. Compare decoded inputs and keep the existing loss-of-distinctness refusal.

**Application.** [ADR 007](decisions/007-near-vertices.md) adopts the ratio for an experimental opt-in [boundary scan](domains/near-vertices.md#flow). Count each nonadjacent pair once across components. Include interior edges in the local scale. Decide membership by exact squared comparisons on decoded coordinates. The rounded distance, scale and ratio are display values. [SciPy 1.18.0 radius pairs](https://docs.scipy.org/doc/scipy-1.18.0/reference/generated/scipy.spatial.KDTree.query_pairs.html) illustrates inclusive pair semantics.

**Search checks.** Use conservative pruning. Compare the full pair set with exhaustive exact enumeration on small inputs. Check spatial partitions, permutations with IDs remapped, exact power-of-two rescaling and addition of a remote disconnected part. A dense cluster can yield quadratic output. Bound work, discard incomplete results and limit examples independently of the total.

**Implementation note.** `internal/mesh/near.go` currently budgets 2,000,000 search units. Each visit to a pair of tree nodes and each individual point pair tested in a leaf comparison costs one unit. Use the [sparse, dense and limit benchmarks](../internal/mesh/near_bench_test.go) when tuning these details. The [contract](domains/near-vertices.md#invariants) requires a complete report or an explicit failure.

**Measured limits of interpretation.** The [CLI and desktop controls](../near_integration_test.go) found all three labeled sites on a split seam and the same three on an intentional slot with identical coordinates. Treating every pair as a defect would give 50% precision on these two equally weighted controls. Moving the opposite midpoint into the interior of an edge reduced seam recall to 2/3. In a [separate two-site control](../internal/mesh/near_test.go), subdividing one side halved the local scale at both ends. Recall fell from 2/2 to 0/2 even though both gaps stayed the same. These synthetic examples illustrate failure modes. They cannot predict accuracy on user models or justify changing `edge_valid`, joining IDs or grouping findings by distance.

**Measured search cost.** Three iterations per case on an Apple M1 Pro with Go 1.27.3, darwin/arm64. Each triangle contributes three distinct boundary vertices. Time includes topology and excludes decoding. Peak resident memory includes the test process and fixture setup, measured separately per case.

| Triangles | Spacing | Result | Time per scan | Peak resident memory |
| ---: | ---: | --- | ---: | ---: |
| 20,000 | 4 | 0 pairs | 62.9 ms | 52.7 MiB |
| 800 | 2⁻³¹ | 958,800 pairs | 44.8 ms | 12.8 MiB |
| 1,600 | 2⁻³¹ | Work limit exceeded, no count | 84.7 ms | 11.5 MiB |

Reproduce the timing and allocation measurements with `go test ./internal/mesh -run '^$' -bench '^BenchmarkNearVertices$' -benchmem -benchtime=3x`.
