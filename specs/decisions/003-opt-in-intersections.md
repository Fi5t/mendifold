# ADR-003 — Opt-in whole-mesh intersection diagnostics

## Status

Accepted for the engine, CLI and [desktop scan](../contracts/desktop-mesh.md#intersection-scan).

## Context

[T3](../architecture/acceptance.md#engine-and-command) allows crossing closed shells to pass edge checks. Repair verifies only pairs involving replacements or rounded coordinates. A complete search can require quadratic work even with spatial pruning.

## Decision

Offer [whole-mesh inspection](../domains/intersections.md) through `inspect --deep` and desktop **Scan**. On Original or Repaired, support [pair focus](../domains/inspector.md#intersection-navigation), cancellation and retry under [IX7–IX8](../domains/intersections.md#invariants). Reuse the exact contact rule and spatial index in the engine, with exhaustive counting and bounded examples. Preserve the fast path, edge verdict and repair guards. Report a completed scan in [JSON v2](../contracts/cli-mesh.md#data-flow-across-boundary) only when requested. Omission in v1 means unexamined. A failed scan produces an error before any report.

The shared-edge and shared-vertex exceptions agree with [CGAL’s definition of face intersections](https://doc.cgal.org/latest/Polygon_mesh_processing/group__PMP__intersection__grp.html). Mendifold retains separate counts for degenerate and duplicate records, so the scan excludes them before pairing. This comparison introduces no runtime dependency.

## Consequences

Scripts that require both checks must inspect the pair count alongside the edge verdict. Users may inspect an input or a saved copy independently. The scanner may take longer on densely overlapping geometry. A zero count applies only to the eligible triangle pairs. Orientation, enclosed cavities, vertex links and printability remain separate concerns.

## Alternatives Considered

- Scanning during every import and save would change interactive latency and repair behavior.
- Overloading `edge_invalid` would misdescribe closed crossing shells and break the existing exit contract.
- Reusing the repair guard as-is would stop at the first conflict. Its counter measures candidates, so it cannot supply a total of conflicts.
