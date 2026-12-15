# ADR-001 — Share one engine and save the verified preview

## Status

Accepted

## Context

The desktop viewer needs the location of every defect counted by the CLI. A user who approves a preview must be able to save the exact STL they reviewed, even if the source file changes.

## Decision

Both entry points use the Go mesh engine. It returns indexed geometry, diagnostics and the CLI assessment. The frontend derives selection areas. Go retains the verified serialized candidate and supplies its decoded view under an opaque ID. Save publishes those exact bytes after rechecking the ID. See the [desktop contract](../contracts/desktop-mesh.md) and [D1–D5](../architecture/acceptance.md).

## Consequences

A single topology definition covers both clients. Saving avoids a second repair and works even after the input path changes. The source, candidate, one rollback point and view transfer cost memory. New source or candidate identities require invalidation of obsolete actions.

## Alternatives Considered

- A separate JavaScript analyzer would duplicate the STL grammar and geometry checks. Floating-point rounding could cause the two clients to disagree on nearly collinear faces.
- Running the CLI as a subprocess would require a separate preview protocol. JSON v1 reports counts without the coordinates needed for selection.
