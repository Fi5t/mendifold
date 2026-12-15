# ADR-002 — Report cleanup separately after publication

## Status

Accepted

## Context

The CLI and desktop publish a verified STL by linking a temporary file to a new destination. Removing the temporary name can fail after the destination exists. Reporting a failed save then invites a retry that must refuse the existing file.

## Decision

The exclusive link completes publication. Keep the verified destination and surface any subsequent cleanup failure as a warning. The [CLI](../contracts/cli-mesh.md#publication) keeps exit 0 and its normal report if reporting succeeds. The [desktop](../contracts/desktop-mesh.md#interfaces) returns the saved path and optional warning together. Check [C1 cleanup](../architecture/acceptance.md#engine-and-command) and [D4 cleanup](../architecture/acceptance.md#desktop-boundary).

## Consequences

Two names may refer to the same file. Identify the temporary name in the warning. A failure to write the CLI report still gives exit 4. Update the Go and frontend Save interfaces together.

## Alternatives Considered

Ignoring cleanup failures hides leftover files. Removing the destination to roll back could destroy a file another process has already opened or replaced.
