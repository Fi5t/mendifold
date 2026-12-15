# Mendifold specifications

Start with the [software design document](architecture/sdd.md) for the offline desktop and command-line architecture. Use the [acceptance matrix](architecture/acceptance.md) to verify a build. The matrix preserves the original repair test IDs and adds desktop and interaction cases.

## Navigation by task

| Task | Read | Check |
| --- | --- | --- |
| Inspect STL or change a repair limit | [Mesh](domains/mesh.md), [CLI](contracts/cli-mesh.md) | [F1–R6](architecture/acceptance.md#engine-and-command), [B1](architecture/acceptance.md#b1-fixture-verification) |
| Change output, JSON or exit behavior | [Command contract](contracts/cli-mesh.md) | [C1–C2](architecture/acceptance.md#engine-and-command) |
| Open, drop, cancel, preview or save | [Desktop contract](contracts/desktop-mesh.md), [decision](decisions/001-verified-preview.md) | [D1–D5](architecture/acceptance.md#desktop-boundary) |
| Locate a finding or compare meshes | [Inspector](domains/inspector.md), [finding IDs](contracts/desktop-mesh.md#geometry-and-findings) | [U1–U5](architecture/acceptance.md#viewer-and-comparison) |
| Change this specification set | [Conventions](META.md), [workflow](WORKFLOW.md) | [Verification](architecture/acceptance.md#verification-procedure) |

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
- Decisions · [001 Shared engine and verified preview](decisions/001-verified-preview.md) · [002 Publication and cleanup](decisions/002-publication-cleanup.md) · [Template](decisions/_template.md)
- VibeSpec · [Index](INDEX.md) · [Document rules](META.md) · [Change workflow](WORKFLOW.md)
- Platform notes · [Wails on macOS](research-wails.md) · [Testing guide](../docs/testing.md)
- User guides · [CLI](../docs/cli.md) · [Desktop](../docs/desktop.md) · [Repair](../docs/repair.md)
