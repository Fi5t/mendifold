# Command line and mesh engine

## Boundary Rule

`cmd/mendifold` owns process behavior and uses the shared Go engine for all geometry and publication. The engine remains usable without a terminal or webview.

## Interfaces

```text
mendifold inspect [--deep] [--independent-solids] [--near-vertices] [--json] INPUT.stl
mendifold repair --output OUTPUT.stl [--format binary|ascii] [--guidance] [--json] INPUT.stl
mendifold --help
mendifold --version
```

Accept exactly one nonempty path, options before or after it, `--` to end option processing and separate or equals-form values. Reject an empty positional argument anywhere, including after `--` or alongside a valid path. Reject missing required values, repeated options, unknown flags, valued `--json`, extra paths and repair options on inspect. Accept `--guidance` once without a value on `repair` only, with or without `--json`. The same placement and `--` rules apply. A missing format preserves the detected encoding. Detection uses bytes regardless of extension.

## Initialization

Build the standalone entry from `./cmd/mendifold`. Parse options before reading input. On Unix, handle a closed stdout pipe through the write-error path. Help alone prints usage successfully. `--version` alone prints `mendifold <tag>` or `mendifold dev` followed by a newline.

## Data Flow Across Boundary

Inspection accepts `--deep`, `--independent-solids` and `--near-vertices` once each, without values, under the placement and terminator rules for `--json`. All three are invalid on repair. Run every requested scan on the same parsed input even when edge checks fail. A scan error exits 4 before writing stdout. On completion the ordinary edge checks determine status and exit code.

| Request | Engine work after assessment | JSON report |
| --- | --- | --- |
| Ordinary inspection or repair | Usual inspection or repair path | v1 fields below |
| `inspect --deep` | `Input.Intersections` | v2 adds `intersections` under [ADR 003](../decisions/003-opt-in-intersections.md) |
| `inspect --independent-solids` with or without `--deep` | `Input.InspectSolids` includes the full intersection scan | v3 adds `shells` to the v2 fields under [ADR 004](../decisions/004-independent-solids.md) |
| `repair --guidance` | Usual repair and verification | v4 uses the v1 fields plus `refusal` only for `unresolved` under [ADR 005](../decisions/005-repair-guidance.md) |
| `inspect --near-vertices` alone or with either or both other scans | `Input.NearVertices` in addition to the selected inspection | v5 adds `near_vertices` to the corresponding v1, v2 or v3 inspection under [ADR 007](../decisions/007-near-vertices.md) |

Set `schema_version` to the corresponding integer. Keep the ordinary fields and omit unrequested diagnostics. Whenever `--deep` or `--independent-solids` is present the required top-level `intersections` object contains `pairs` (unordered conflicts), `faces` (distinct affected representatives) and `examples` (up to 100 pairs of zero-based input record numbers in deterministic encounter order, smaller ID first). Emit both zeros and `[]` on an empty scan. Text mode includes both totals. See [eligibility and contact rules](../domains/intersections.md).

### Independent solids

With `--independent-solids` (v3 or v5) the required top-level `shells` array contains one [orientation result](../domains/shell-orientation.md#core-types) per edge-connected component, ordered by first record. Each object has `status` (`outward`, `likely_inverted` or `indeterminate`), a nonempty human-readable `reason` and ascending zero-based `records`. Include each nondegenerate input record exactly once across shells, including duplicates. Emit `"shells":[]` for all-flat input. Return every shell regardless of example limits. Text mode also reports shell conclusions and reasons. The top-level `status` and `reason` retain their v1 meanings.

### Near vertices

Only `inspect --near-vertices --json` selects `schema_version: 5`. Preserve all other fields of the same inspection without the flag. Near vertices alone requests neither intersections nor shells. Omit `near_vertices` in v1–v4.

| [Proximity](../domains/near-vertices.md#core-types) field | Required JSON value |
| --- | --- |
| `threshold`, `boundary_vertices`, `pairs` | Ratio 2⁻²⁰, distinct boundary vertex count and complete qualifying pair count |
| `examples` | First 100 pairs or all if fewer, in lexicographic point ID order. Use `[]` for zero pairs. |
| Each example | `ids` (two ascending zero-based point IDs), `points` (two corresponding XYZ triples), and individually nullable `distance`, `scale` and `ratio` |

Text mode labels the advisory, gives both counts, threshold and example count and lists IDs, positions and measurements. Identify an unrepresentable value as outside numeric range. On incomplete search print the error on stderr and leave stdout empty even if other scans completed.

### Repair guidance

Text mode with or without `--guidance` reports the same outcome. On geometric refusal, explain the failure and suggest a safe next step. Include original zero-based records and full XYZ coordinates when available. Ordinary `repair --json` keeps v1 and carries this message in `reason`.

Only `repair --guidance --json` selects `schema_version: 4`. Keep the v1 meanings of `before`, `after`, `reason` and `output`. This repair report excludes the inspection fields `intersections` and `shells`.

| Status | Exit | v4 fields |
| --- | --- | --- |
| `unresolved` | 3 | `output: null`, actionable `reason`, required [`refusal` object](../domains/repair-guidance.md#core-types) including `locations: []` when attribution fails |
| `repaired` | 0 | Published path, verified `after`, `reason: null`, `refusal` absent |

### Ordinary fields

Read once and call `mesh.Parse`, then `Input.Format` and `Input.Assess`. On repair, `Publisher.RepairFile(input, path, format)` distinguishes the last assessment, geometric refusal, cleanup warning and I/O error. Check the destination after parsing and before attempting repair. Text mode prints the status, input encoding and counts from the latest assessment, plus reason or output path where applicable. JSON mode emits exactly one UTF-8 object and newline for a completed assessment. STL bytes belong only in the output file.

| JSON v1 field | Meaning |
| --- | --- |
| `schema_version`, `status`, `input_format` | Integer 1, status below, and `ascii` or `binary` |
| `before` | Source assessment |
| `after` | Assessment of the verified serialized result, or last completed candidate assessment on refusal if available, otherwise null |
| `output` | Published path on success, otherwise null |
| `reason` | Actionable string for unresolved repair, otherwise null |

Every assessment has Boolean `edge_valid` and nonnegative integers `triangles`, `vertices`, `boundary_edges`, `overincident_edges`, `inconsistent_winding_edges`, `duplicate_faces`, `degenerate_faces`, `disconnected_vertex_links`, `edge_connected_components` and `stored_normal_mismatches`. Preserve all fields including zeroes and nulls.

### Publication

A destination must be a new path distinct from the input. Refuse existing files, symlinks including dangling ones, hard-link aliases and directories. Write a private temporary file in the destination directory, close it and establish that its bytes match the verified candidate. Publish with an exclusive hard link. A preliminary existence check alone loses races. Attempt to remove the temporary name on every exit. Once the exclusive link succeeds, [publication is complete](../decisions/002-publication-cleanup.md). If removal fails for a reason other than an absent name, preserve the destination and assessment. Print a warning with the temporary path and cause to stderr. Keep the selected text or JSON success report on stdout. Fail closed on an unsupported filesystem.

## Error Propagation

| Exit | Status or stream | Condition |
| --- | --- | --- |
| 0 | `edge_valid`, `repaired`, usage or version text | Valid inspection, published repair (including a cleanup warning), help or version |
| 1 | `edge_invalid` | Completed inspection fails edge checks |
| 2 | stderr, empty stdout | Usage error or malformed STL |
| 3 | `unresolved` | Valid input syntax but unsupported repair, unsafe edit or failed preservation check. Destination absent. |
| 4 | stderr | Scan, I/O or publication failure. Before reporting, stdout stays empty. A failed report write can leave partial stdout. |

If reporting fails after publication, keep the verified file and name the already published destination and write error on stderr. Retrying to that path must refuse replacement.

Use `errors.As` on `RepairResult.Unresolved` to obtain `*mesh.Refusal` for [geometric refusals](../domains/repair-guidance.md#flow). Preserve the RG1 open-edge text. A usage, parse or I/O error follows its own exit and stream rules in both modes. An invalid `--guidance` invocation fails before reading input.

## Breaking Change Checklist

- Check flags, statuses, streams and JSON fields against the [CLI reference](../../docs/cli.md), [executable tests](../../test/cli_test.go) and F1–C2 in [acceptance](../architecture/acceptance.md).
- Compare all four v5 flag combinations with their earlier reports and check empty, capped and incomplete results under [NV1–NV5](../architecture/acceptance.md#near-vertices).
- Compare ordinary and guided text, v1 and v4 for successful and refused repair under [RG1–RG6](../architecture/acceptance.md#repair-guidance). Recheck destination preflight, cleanup and write errors.
- Update the [desktop assessment mapping](desktop-mesh.md) with any [mesh](../domains/mesh.md) change. Check v1, v2 and both v3 flag combinations against [IX5–IX6](../domains/intersections.md#invariants) and [SO1–SO5](../domains/shell-orientation.md#invariants).
