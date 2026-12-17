# Global orientation of closed shells

## Purpose

[T3](../architecture/acceptance.md#engine-and-command) permits a completely reversed shell to pass edge checks. At `df5132d` neither client reports global orientation. [ADR 004](../decisions/004-independent-solids.md) adds a read-only check for likely inversion under an explicit independent-solid interpretation. Ordinary inspection and the intersections-only scan leave orientation unexamined.

## Key Files

- `internal/mesh/orientation.go` owns the diagnostic. [Engine tests](../../internal/mesh/orientation_test.go), [CLI tests](../../cmd/mendifold/orientation_test.go) and [integration tests](../../orientation_integration_test.go) exercise the contracts.
- `internal/mesh/mesh.go` and `internal/mesh/contact.go` supply topology and contact predicates.
- `internal/mesh/repair.go` owns local winding repair. [Repair tests](../../cmd/mendifold/repair_test.go) provide preservation controls.

## Core Types

The shared engine exposes the following API in `internal/mesh`.

```go
func (in Input) InspectSolids(ctx context.Context) (Intersections, []ShellOrientation, error)

type ShellOrientation struct {
    Status  string `json:"status"`
    Reason  string `json:"reason"`
    Records []int  `json:"records"`
}
```

A shell is a maximal [edge-connected component](shell-view.md#core-types), including open or defective components. Each result has a nonempty human-readable reason explaining the sign or the obstacle to a conclusion.

| Status | Evidence |
| --- | --- |
| `outward` | Eligible independent exterior with positive signed volume |
| `likely_inverted` | Eligible independent exterior with negative signed volume |
| `indeterminate` | A failed or unresolved prerequisite, identified by reason |

## Flow

1. On explicit request return the full [intersection result](intersections.md#flow) and classify shells on the same snapshot. Group nondegenerate records by full undirected edges of any incidence. Shared points alone leave shells separate. Keep duplicate records in membership even though the pair scan uses representatives.
2. Require unique faces, exactly two opposite uses per edge and a single closed link at each vertex. Distinguish a local winding error from global reversal.
3. Require freedom from self-intersection and contact with other shells, including shared-point contacts that can pass the intersection check. Establish eligibility beyond the bounded list of examples.
4. Check containment in both directions. For this check alone, group patches connected by contact, including shared points and contacts beyond the example limit. Keep the original edge-connected memberships for reporting. An inner wall can bound a cavity even when only the combined patches enclose it. Mark nested or uncertain shells `indeterminate`, including a closed shell containing a defective component. An unrelated defect leaves a proven independent exterior eligible.
5. For an eligible shell, use the sign of its oriented volume in a right-handed frame. The reference quantity is the sum of `dot(a-o, cross(b-o, c-o)) / 6` over its ordered faces with a common origin `o`. Resolve rounding uncertainty against the exact sign on decoded coordinates before giving a conclusive verdict. Zero or unresolved sign gives `indeterminate`.
6. Report all shells together with the intersection result. Check cancellation during expensive work. On cancellation or failure return an error and discard partial results. A completed indeterminate shell remains available for [focus](inspector.md#shell-navigation).

## Invariants

- Order shells by first member and each nonempty `records` list by ascending zero-based input position. Across shells each nondegenerate record occurs exactly once. Flat records retain their positions but contribute no members. The result length equals `edge_connected_components`, including zero for an all-flat input.
- The sign derives from vertex order. Stored normals and the signed sum of other components have independent meanings.
- A completed scan preserves source bytes, edge status, exit code, repair decisions and verified candidate bytes. Only `likely_inverted` carries an inversion warning.

Use independent solids for the controls unless stated otherwise. Apply the [client checks](../architecture/acceptance.md#mesh-improvements) to the same bytes.

| ID | Input and expected observation |
| --- | --- |
| SO1 | Inspect an outward tetrahedron and then reverse every face. Both pass with zero inconsistent edges and exit 0. Expect `outward` then `likely_inverted`, each with a reason and records `[0,1,2,3]`, even with zero stored normals. Repair preserves each global orientation. |
| SO2 | Start with two equal, separated tetrahedra of opposite winding. Expect `outward` and `likely_inverted` despite zero combined volume. Prefix a flat record and interleave their faces. Expect the same conclusions with records `[1,3,5,7]` then `[2,4,6,8]`. Add a duplicate at 9 to the first shell. Its membership gains 9 and its status becomes `indeterminate`. The second stays conclusive. All-flat input gives `[]`. |
| SO3 | Enclose a reversed tetrahedron strictly inside a larger outward one. Both report nesting as indeterminate even with zero pairs. Split only the outer base into four triangles at its edge midpoints. Keep three reported components (sides, base and inner shell). Both inner windings remain `indeterminate`. Move the inner shell clear and expect `outward` or `likely_inverted` according to winding. Repeat without opting in and expect orientation to be absent. |
| SO4 | Separately remove a face, reverse one face, introduce a self-crossing, cross another shell and touch another shell at one vertex. Each affected shell gives an indeterminate reason, including both at a shared point with zero pairs. An open triangle strictly inside a tetrahedron makes both indeterminate. Move it clearly outside and only the triangle remains indeterminate. |
| SO5 | Apply exactly representable translations and positive power-of-two scale factors to a reversed tetrahedron, preserving distinct decoded vertices. Expect the same negative sign. Exercise zero or unresolved sign at the classification boundary and require `indeterminate`. |

## Configuration

Use [`inspect --independent-solids`](../contracts/cli-mesh.md#independent-solids) or enable **Treat shells as independent solids** before Scan. The [mesh identity rules](mesh.md#core-types) apply. The diagnostic has no user-selected volume threshold or automatic flip. Budget for the full pair scan, contact and containment checks, and one returned ID per drawable record.

## Extension Points

The [containment experiment](../research-mesh.md#orientation-depends-on-containment) tests alternating cavity signs under a different, explicit solid model. Any change to exterior winding requires a separate repair decision.

## Related Specs

[Desktop scan](../contracts/desktop-mesh.md#independent-solids) · [Shell view](shell-view.md) · [Mesh invariants](mesh.md#invariants) · [Intersection detection](intersections.md) · [Inspector](inspector.md)
