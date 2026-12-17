# ADR-004 — Explicit independent-solid orientation checks

## Status

Accepted

## Context

A reversed closed shell can pass [T3](../architecture/acceptance.md#engine-and-command). Two oppositely wound parts can cancel in a whole-model volume sum. An inward surface can also enclose a [cavity](../research-mesh.md#orientation-depends-on-containment) even when [intersection checks](003-opt-in-intersections.md) find zero pairs.

## Decision

Require an explicit independent-solid interpretation through [`inspect --independent-solids`](../contracts/cli-mesh.md#independent-solids) or [the desktop checkbox](../domains/inspector.md#shell-navigation). Return the intersection scan and one explained result per edge-connected shell. Limit conclusive results to proven independent exteriors. Treat all participants in nesting or contact and any unresolved case as indeterminate. Keep the check read-only under [SO1–SO5](../domains/shell-orientation.md#invariants).

## Consequences

Existing v1, v2 and desktop `Scan` clients retain their reports. Clients requesting orientation use v3 or [`ScanSolids`](../contracts/desktop-mesh.md#independent-solids) and receive membership for every drawable record. This adds work to establish eligibility and increases result size. A likely inversion guides review. Edge status, exit codes, repair and publication remain independent.

## Alternatives Considered

- Adding orientation to every deep scan would silently impose a solid model and change the v2 contract.
- A single signed sum loses per-part information. Warning on every negative component mislabels possible cavities.
- Automatically flipping a shell changes the reviewed surface without establishing design intent.
