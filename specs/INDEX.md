# Mendifold specifications

Start with the [software design document](architecture/sdd.md) for the offline desktop and command-line architecture. Use the [acceptance matrix](architecture/acceptance.md) to verify a build. The matrix preserves the original repair test IDs and adds desktop and interaction cases.

## Navigation by task

| Task | Read | Check |
| --- | --- | --- |
| Inspect STL or change a repair limit | [Mesh](domains/mesh.md), [CLI](contracts/cli-mesh.md) | [F1–R6](architecture/acceptance.md#engine-and-command), [B1](architecture/acceptance.md#b1-fixture-verification) |
| Change output, JSON or exit behavior | [Command contract](contracts/cli-mesh.md) | [C1–C2](architecture/acceptance.md#engine-and-command) |
| Scan for intersections or focus a pair | [Intersections](domains/intersections.md), [desktop scan](contracts/desktop-mesh.md#intersection-scan), [navigation](domains/inspector.md#intersection-navigation) | [IX1–IX9](architecture/acceptance.md#mesh-improvements) |
| Review close boundary vertices | [Proximity](domains/near-vertices.md), [CLI v5](contracts/cli-mesh.md#near-vertices), [ScanNear](contracts/desktop-mesh.md#near-vertices), [navigation](domains/inspector.md#nearby-vertices), [decision](decisions/007-near-vertices.md) | [NV1–NV5](architecture/acceptance.md#near-vertices) |
| Select or focus a shell without a scan | [Shell view](domains/shell-view.md), [membership](contracts/desktop-mesh.md#shell-membership), [controls](domains/inspector.md#component-selection) | [SV1–SV5](architecture/acceptance.md#viewer-and-comparison) |
| Explain a refused repair or locate its source | [Repair guidance](domains/repair-guidance.md), [CLI v4](contracts/cli-mesh.md#repair-guidance), [guided preview](contracts/desktop-mesh.md#guided-preview), [keyboard navigation](domains/inspector.md#repair-guidance) | [RG1–RG6](architecture/acceptance.md#repair-guidance) |
| Preview a selected triangular opening and save a copy | [Simple holes](domains/simple-holes.md), [desktop request](contracts/desktop-mesh.md#triangular-fill), [controls](domains/inspector.md#triangular-fill), [decision](decisions/006-triangular-fill.md) | [SH1–SH7](architecture/acceptance.md#triangular-fill) |
| Check or focus a likely inverted shell | [Orientation](domains/shell-orientation.md), [CLI v3](contracts/cli-mesh.md#independent-solids), [desktop scan](contracts/desktop-mesh.md#independent-solids), [focus](domains/inspector.md#shell-navigation) | [SO1–SO5](architecture/acceptance.md#mesh-improvements) |
| Open, drop, cancel, preview or save | [Desktop contract](contracts/desktop-mesh.md), [decision](decisions/001-verified-preview.md) | [D1–D5](architecture/acceptance.md#desktop-boundary) |
| Locate a finding or compare meshes | [Inspector](domains/inspector.md), [finding IDs](contracts/desktop-mesh.md#geometry-and-findings) | [U1–U5](architecture/acceptance.md#viewer-and-comparison) |
| Change this specification set | [Conventions](META.md), [workflow](WORKFLOW.md) | [Verification](architecture/acceptance.md#verification-procedure) |

## Mesh improvements

| Domain | Current scope | Acceptance |
| --- | --- | --- |
| [Whole-mesh intersections](domains/intersections.md) | Opt-in CLI and desktop scans. Focus example pairs on Original or Repaired. | IX |
| [Repair guidance](domains/repair-guidance.md) | Shared refusal text, optional structured CLI output and keyboard focus on verified source locations. | [RG1–RG6](architecture/acceptance.md#repair-guidance) |
| [Closed-shell orientation](domains/shell-orientation.md) | Opt-in per-shell verdicts and focus. Nested and ambiguous shells stay indeterminate. | SO |
| [Shell visualization](domains/shell-view.md) | Browse and focus components on Original or Repaired without a scan. | SV |
| [Simple holes](domains/simple-holes.md) | Explicit desktop preview of one triangular fill. Ordinary repair still refuses openings. | [SH1–SH7](architecture/acceptance.md#triangular-fill) |
| [Near-coincident vertices](domains/near-vertices.md) | Experimental opt-in proximity scan in CLI and desktop. Exact identity and repair stay unchanged. | [NV1–NV5](architecture/acceptance.md#near-vertices) |

See [acceptance by domain](architecture/acceptance.md#mesh-improvements) and [geometry research](research-mesh.md) for the verification cases and open questions.

## Dependency graph

```text
Inspector ---> Wails session ---+
                                +---> Go mesh engine ---> verified local copy
CLI ----------------------------+
```

## Directory listing

- Architecture · [SDD](architecture/sdd.md) · [Acceptance and traceability](architecture/acceptance.md)
- Domains · [Mesh](domains/mesh.md) · [Inspector](domains/inspector.md)
- Contracts · [CLI](contracts/cli-mesh.md) · [Desktop](contracts/desktop-mesh.md)
- Decisions · [001 Shared engine and verified preview](decisions/001-verified-preview.md) · [002 Publication and cleanup](decisions/002-publication-cleanup.md) · [003 Opt-in intersection scans](decisions/003-opt-in-intersections.md) · [004 Independent-solid orientation](decisions/004-independent-solids.md) · [005 Repair guidance](decisions/005-repair-guidance.md) · [006 Selected triangular fill](decisions/006-triangular-fill.md) · [007 Boundary proximity](decisions/007-near-vertices.md) · [Template](decisions/_template.md)
- VibeSpec · [Index](INDEX.md) · [Document rules](META.md) · [Change workflow](WORKFLOW.md)
- Platform notes · [Wails on macOS](research-wails.md) · [Testing guide](../docs/testing.md)
- User guides · [CLI](../docs/cli.md) · [Desktop](../docs/desktop.md) · [Repair](../docs/repair.md)
