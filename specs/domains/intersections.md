# Whole-mesh intersection detection

## Purpose

The CLI and desktop offer a separate check for improper triangle contact even when [T3 edge checks pass](../architecture/acceptance.md#engine-and-command). At `df5132d` inspection omits this scan and repair checks only pairs involving changed geometry. See [ADR 003](../decisions/003-opt-in-intersections.md) for the shared decision.

## Key Files

- `internal/mesh/input.go` and `internal/mesh/contact.go` define the input boundary and geometric contact rule.
- `internal/mesh/intersections.go` owns the full scan. `internal/mesh/intersection_contact.go` implements its bounded integer arithmetic. [Engine tests](../../internal/mesh/intersections_test.go) exercise exactness, counting and cancellation.
- `cmd/mendifold/main.go` owns the [command and report](../contracts/cli-mesh.md). [Deep CLI tests](../../cmd/mendifold/deep_test.go), [process tests](../../test/deep_test.go) and [ordinary CLI tests](../../test/cli_test.go) exercise that boundary.
- `app.go` exposes the [desktop scan](../contracts/desktop-mesh.md#intersection-scan). [Integration tests](../../scan_integration_test.go) check both snapshots, mapping and cancellation.

## Core Types

`Input.Intersections(ctx context.Context) (Intersections, error)` in `internal/mesh` returns the following result for a completed scan.

```go
type Intersections struct {
    Pairs    uint64   `json:"pairs"`
    Faces    int      `json:"faces"`
    Examples [][2]int `json:"examples"`
}
```

Each ID is the zero-based position of a facet record in the scanned STL, including positions occupied by skipped records. Candidate records refer to the verified serialization.

## Flow

1. On `inspect --deep`, `inspect --independent-solids` or explicit desktop Scan, examine the requested snapshot even if edge checks failed.
2. Use [exact point identity](mesh.md#core-types). Skip repeated-vertex and exactly collinear triangles. For each unordered triple of vertex IDs keep only the first record, including across reversed copies.
3. Consider each unordered pair of distinct representatives once, within and across components. Prune disjoint bounds. Apply the `forbiddenContact` rule to the remaining pairs, including neighbors. Try a common integer lattice for all representatives. If no power of two scales their coordinates exactly to integers of magnitude below 2⁴⁰, retry per candidate pair. Use signed 128-bit orientation tests on either lattice and arbitrary precision for pairs that fit neither. Allow disjoint triangles and contact confined to a shared vertex or full shared edge. Count crossings, coplanar overlap, other touches and contact extending beyond the shared geometry.
4. Count each conflict once. Count each participating representative once across all conflicts. Keep up to the first 100 conflicts in deterministic traversal order with the smaller ID first inside each pair. Continue counting to completion.
5. Check cancellation during preparation and traversal. On error discard the partial result. On desktop success return both totals, the document ID and paired record and drawable indices. In CLI text mode append both totals. With `--json` add the top-level `intersections` object in [v2](../contracts/cli-mesh.md#data-flow-across-boundary). The [independent-solid check](shell-orientation.md) preserves this object in v3 and adds `shells`. Adding [near vertices](../contracts/cli-mesh.md#near-vertices) preserves the requested fields in v5. The two example lists have independent limits and use different IDs.

## Invariants

- The ordinary assessment determines edge status and CLI exit code on every completed inspection. Duplicate and degenerate counts retain their original definitions.
- Default inspection and repair retain JSON v1 and their existing work. Omission means unexamined. A completed empty CLI scan reports `{"pairs":0,"faces":0,"examples":[]}`.
- Optimizations preserve exact decisions on decoded coordinates. A fast path decides a pair only when it proves the result. Resolve uncertain floating-point tests, including underflow, overflow and near-coplanarity, with exact arithmetic. Preserve counts, example order, cancellation and repair guards.

| ID | Input and expected observation |
| --- | --- |
| IX1 | Take an outward tetrahedron with vertices at the origin and the three positive axis intercepts at 4. Add a copy translated by `(1,1,1)`. Only the original sloping face cuts the three axis-parallel faces of the copy. Expect 3 pairs, 4 faces, `edge_valid` and exit 0. Use `(5,5,5)` instead and expect both totals zero with the same status and exit. |
| IX2 | Two open crossing triangles yield 1 pair, 2 faces, `[[0,1]]`, `edge_invalid` and exit 1. Prefix a collinear record and insert a reversed copy of the first triangle before the second. Expect `[[1,3]]`, the same totals, one duplicate and one degenerate. |
| IX3 | Test pairs separately. A shared vertex alone or two coplanar triangles on opposite sides of their common edge give zero. Overlap on the same side, a crossing beyond a shared vertex or a vertex inside an unrelated face each give one pair. |
| IX4 | One triangle cut by 101 mutually disjoint triangles gives 101 pairs and 102 faces. Two runs return the same first 100 distinct examples, each with the lower ID first. Compare totals with exhaustive enumeration on a small input. |
| IX5 | Compare plain and deep JSON on the same bytes. Only `schema_version` (1 → 2) and the added top-level object differ. Text totals match JSON. Ordinary repair stays v1. A repeated or valued `--deep`, or its use on repair, yields exit 2 and empty stdout. |
| IX6 | Cancel before and during the engine scan. Require a context error. In [CLI tests](../../cmd/mendifold/deep_test.go), force failure after assessment for `--deep` and `--independent-solids` separately. Require exit 4, a diagnostic on stderr and empty stdout in both text and JSON modes. |
| IX7 | Scan the prefixed IX2 input. Require 1 pair, 2 faces, `examples=[[1,3]]` and `drawable=[[0,2]]`. Completion preserves the camera. Focus both triangles by keyboard, then return to ordinary checks. On IX4 distinguish 100 examples from 101 conflicts and 102 affected faces. |
| IX8 | Distinguish unexamined, running, cancelled, failed and complete. Only a completed empty scan shows zero. Cancel or replace the document mid-scan. Ignore late progress, success and failure as in [D3](../architecture/acceptance.md#desktop-boundary). Retry. Match Original and Repaired to separate CLI runs. Save publishes the verified bytes. Back retains only the source scan. |
| IX9 | Compare optimized and exact contact decisions on IX3, nearly coplanar pairs, extreme scales and [mixed inputs](../../internal/mesh/intersections_test.go) requiring both the per-pair lattice and arbitrary precision. Repeat [benchmarks](../architecture/acceptance.md#verification-procedure) before and after. Require identical full counts, first 100 examples in order and repair decisions. |

## Configuration

For intersections alone use a single valueless `--deep` on CLI inspection or the default Scan on the displayed desktop model. The 100-pair limit bounds examples alone. Dense overlap can require quadratic work.

## Extension Points

Alternative spatial indexes and contact filters must preserve IX1–IX9, including full counting after the example limit.

## Related Specs

[Mesh](mesh.md) · [CLI](../contracts/cli-mesh.md) · [Desktop lifetime](../contracts/desktop-mesh.md#job-and-document-lifetime) · [Inspector](inspector.md)
