# Experimental boundary vertex proximity

## Purpose

**Experimental opt-in advisory.** At `df5132d` neither client reports close pairs. Locate them on one decoded snapshot by explicit request. A split seam and an intentional clearance can give the same result. [ADR 007](../decisions/007-near-vertices.md) permits a descriptive query only. It cannot establish intent, a defect or a need to weld.

## Key Files

- `internal/mesh/stl.go` and `internal/mesh/mesh.go` define decoded coordinates and incidence. `internal/mesh/view.go` supplies document-local point IDs.
- `internal/mesh/near.go` owns the search, budget and ordered examples. `internal/mesh/near_distance.go` resolves uncertain comparisons and computes measurements. [Engine tests](../../internal/mesh/near_test.go) include an independent exact reference.
- [View tests](../../internal/mesh/view_test.go) and [repair tests](../../cmd/mendifold/repair_test.go) provide identity and encoding controls. The [threshold sweep](../research-mesh.md#proximity-depends-on-feature-scale-and-encoding) records the original experiment.

## Core Types

```go
func (in Input) NearVertices(ctx context.Context) (Proximity, error)

type Proximity struct {
    Threshold        float64
    BoundaryVertices int
    Pairs            uint64
    Examples         []NearPair
}

type NearPair struct {
    IDs                    [2]int
    Points                 [2][3]float64
    Distance, Scale, Ratio *float64
}
```

Use lower snake_case on both boundaries. `distance` is Euclidean distance `d` and `scale` is local length `L`, both in model units. `ratio` is dimensionless `d/L`. Round each measurement independently for display. Use nil (JSON `null`) only when that measurement cannot be represented as a positive finite float64. Never substitute zero, NaN or infinity. A missing scale measurement can coexist with a representable ratio.

## Flow

1. Use the zero-based [exact point IDs](mesh.md#core-types) in `View.Points`. Collect the endpoints of every single-use edge across all components. Count each ID once in `boundary_vertices`. Flat facets can introduce IDs but contribute no edges. Exact matches share an ID.
2. For each boundary ID find its shortest positive incident edge length over **all** topological edges, including interior and overincident edges. For each unordered pair of distinct boundary IDs take the smaller of their two minima as `L`. Exclude pairs joined by any topological edge.
3. Include exactly `0 < d/L ≤ 2^-20`, equivalently `0 < 2^40 d² ≤ L²` on decoded coordinates. Search conservatively across components and spatial partitions. Rounded measurements never decide membership.
4. Count every qualifying pair once in `pairs`, including pairs sharing an endpoint. Within each pair order `ids` ascending and put the corresponding XYZ triples in `points` in that order. Return the lexicographically first `min(100, pairs)` in `examples` regardless of traversal, `[]` when empty.

## Invariants

- Scanning and focusing preserve exact topology, `edge_valid`, the assessment, repair and fill decisions, area grouping, selection IDs and the verified Save target.
- Check cancellation during topology, scale calculation, indexing and search and before success. Return `Proximity{}` with the context error on cancellation. On work budget exhaustion return `Proximity{}` with an incomplete-scan error suggesting a smaller mesh. Neither failure supplies a partial report.

| ID | Acceptance checks |
| --- | --- |
| NV1 | At `L = 2^-600`, `1` and `2^600`, include ratios `2^-21` and `2^-20`, exclude `2^-19` and the next float above `2^-20`. Exclude exact repeats and adjacent vertices. Check the interior-edge veto. |
| NV2 | Move a qualifying pair across a spatial partition, permute records and add a distant part. After remapping IDs the original pair set matches exhaustive enumeration in every run. |
| NV3 | Compare a seam and intentional slot with identical geometry. Require the same evidence and independent grouping. Check the [inspector](inspector.md#nearby-vertices) with zero, one and multiple examples. |
| NV4 | Encode ASCII positions `1` and `1 + 2^-25` in binary32. The decoded pair collapses to one ID. On closed shells the existing [R4](../architecture/acceptance.md#engine-and-command) conversion refusal remains mandatory. |
| NV5 | Repeat completed scans and compare counts and ordered examples across clients. Exhaust the budget and cancel separately. Require no partial evidence and allow retry. |

## Configuration

`threshold = 2^-20` is a fixed experimental ratio. STL carries no assumed physical tolerance. Request [inspect --near-vertices](../contracts/cli-mesh.md#near-vertices) or a separate [desktop scan](../contracts/desktop-mesh.md#near-vertices).

## Extension Points

Compare search changes with exhaustive exact enumeration. Continue measuring missed seams under unequal tessellation, false alarms, time and peak memory. Classification, distance-based grouping and welding remain outside this advisory.

## Related Specs

[Mesh](mesh.md) · [Inspector grouping](inspector.md#flow) · [Desktop geometry](../contracts/desktop-mesh.md#geometry-and-findings) · [NV1–NV5](../architecture/acceptance.md#near-vertices)
