# ADR-007 — Offer an experimental boundary proximity scan

## Status

Accepted

## Context

A split seam and an intentional clearance can have identical coordinates. The [threshold sweep](../research-mesh.md#proximity-depends-on-feature-scale-and-encoding) also shows how units, encoding and floating-point range can change a naive proximity test. Users need to locate pairs while preserving exact point identity.

## Decision

On explicit request, report [nonadjacent boundary pairs](../domains/near-vertices.md#flow) with separation at most 2⁻²⁰ times the shorter local scale. Decide inclusion exactly on decoded coordinates. Share the complete count and up to 100 ordered examples between [CLI v5](../contracts/cli-mesh.md#near-vertices) and [ScanNear](../contracts/desktop-mesh.md#near-vertices). Keep this experimental advisory independent of edge checks, intersections, orientation and edits. Verify [NV1–NV5](../architecture/acceptance.md#near-vertices).

## Consequences

A reviewer can locate a gap across components. Unequal tessellation can hide a seam. The threshold carries no claim about intent, defect or need to weld. Dense searches can require quadratic work. Bound search effort and discard incomplete results. Existing clients keep their reports and costs unless they opt in.

## Alternatives Considered

- A fixed radius depends on unspecified units. A model diagonal changes when a distant part is added.
- Using only open edges to set the scale overlooks short interior edges incident on the rim.
- An automatic warning or weld treats deliberate clearance as damage. Welding also changes connectivity, grouping and selection IDs.
- Returning the first hits encountered makes navigation depend on traversal. Stopping at 100 understates the total.
