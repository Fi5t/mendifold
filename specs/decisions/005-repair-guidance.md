# ADR-005 — Share source evidence for refused repairs

## Status

Accepted

## Context

A surviving boundary may have no matching finding in the original assessment. Removing a duplicate can expose the edge. A binary conversion can also merge two distinct points on an otherwise valid source. The current selection therefore cannot identify the failed operation. Repaired face numbers can refer to entirely different triangles in the original STL.

## Decision

The engine returns a [typed geometric refusal](../domains/repair-guidance.md#core-types) through the existing error channels. Identify locations by original record and exact source coordinates. Label replacement ancestry as approximate. Explain missing evidence and keep a useful next step even when no location can be established.

Keep the ordinary text and v1 reports and the existing Preview method. Expose the same data through [opt-in repair JSON v4](../contracts/cli-mesh.md#repair-guidance) and a [source-bound guided preview](../contracts/desktop-mesh.md#guided-preview). Focus only on explicit user action. Retain [verified publication](001-verified-preview.md) and check [RG1–RG6](../architecture/acceptance.md#repair-guidance).

## Consequences

Both clients explain the same refusal without changing a guard. The engine must retain provenance through edits and the inspector must check it against the loaded document. Reporting flat record numbers adds data to views containing degenerate facets. A parent region helps locate the source edit without claiming an exact contact point.

## Alternatives Considered

- Parsing the human message or focusing the selected issue can misidentify a face and makes wording part of the navigation protocol.
- Returning candidate indices would require the viewer to load unverified geometry to interpret them.
- Extending every v1 report or changing Preview to return a different success type breaks existing consumers.
