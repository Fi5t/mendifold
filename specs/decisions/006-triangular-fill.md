# ADR-006 — Require a separate desktop preview for one triangular fill

## Status

Accepted

## Context

A missing facet and an intentional opening can have identical STL bytes. Even a unique triangle that closes every edge can [cut a second shell](../research-mesh.md#a-triangular-boundary-can-hide-a-collision). Ordinary repair refuses surviving openings under [R5](../architecture/acceptance.md#engine-and-command).

## Decision

Keep ordinary Preview, guided repair and the CLI unchanged. Only **Preview fill** requests [one cap](../domains/simple-holes.md) on the sole triangular opening of the loaded source. Bind the selected three point indices to its document ID. Go verifies the proposed and reparsed surfaces, preserving every source coordinate and ordered face. Show the added face in comparison and reuse [verified Save](001-verified-preview.md), [publication](002-publication-cleanup.md) and [refusal guidance](005-repair-guidance.md). Check [SH1–SH7](../architecture/acceptance.md#triangular-fill).

## Consequences

The user can inspect the opening and proposed face before deciding whether to save a separate copy. Whole-model contact checks can take quadratic time and must support cancellation. Existing defects elsewhere or even small encoding changes can prevent a fill. A successful preview establishes neither intended closure nor printability.

## Alternatives Considered

- Automatically filling a small opening would infer intent from size in a format without reliable units.
- Accepting a closed edge count alone admits the obstructed cap. Checking only the added face misses existing crossings elsewhere.
- Combining cleanup and filling can expose a different boundary and obscures which surface the user approved.
- Supporting longer loops would require choosing among triangulations and defining additional shape and preservation limits.
