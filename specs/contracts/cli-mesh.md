# Command line and mesh engine

## Boundary Rule

`cmd/mendifold` owns process behavior and uses the shared Go engine for all geometry and publication. The engine remains usable without a terminal or webview.

## Interfaces

```text
mendifold inspect [--json] INPUT.stl
mendifold repair --output OUTPUT.stl [--format binary|ascii] [--json] INPUT.stl
mendifold --help
mendifold --version
```

Accept exactly one nonempty path, options before or after it, `--` to end option processing and separate or equals-form values. Reject an empty positional argument anywhere, including after `--` or alongside a valid path. Reject missing required values, repeated options, unknown flags, valued `--json`, extra paths and repair options on inspect. A missing format preserves the detected encoding. Detection uses bytes regardless of extension.

## Initialization

Build the standalone entry from `./cmd/mendifold`. Parse options before reading input. On Unix, handle a closed stdout pipe through the write-error path. Help alone prints usage successfully. `--version` alone prints `mendifold <tag>` or `mendifold dev` followed by a newline.

## Data Flow Across Boundary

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

A destination must be a new path distinct from the input. Refuse existing files, symlinks including dangling ones, hard-link aliases and directories. Write a private temporary file in the destination directory, close it and establish that its bytes match the verified candidate. Publish with an exclusive hard link. A preliminary existence check alone loses races. Attempt to remove the temporary name on every exit. Once the exclusive link succeeds, [publication is complete](../decisions/002-publication-cleanup.md). If removal fails for a reason other than an absent name, preserve the destination and assessment. Print a warning with the temporary path and cause to stderr. Keep the usual text or JSON v1 success report on stdout. Fail closed on an unsupported filesystem.

## Error Propagation

| Exit | Status or stream | Condition |
| --- | --- | --- |
| 0 | `edge_valid`, `repaired`, usage or version text | Valid inspection, published repair (including a cleanup warning), help or version |
| 1 | `edge_invalid` | Completed inspection fails edge checks |
| 2 | stderr, empty stdout | Usage error or malformed STL |
| 3 | `unresolved` | Valid input syntax but unsupported repair, unsafe edit or failed preservation check. Destination absent. |
| 4 | stderr | I/O or publication failure. Before reporting, stdout stays empty. A failed report write can leave partial stdout. |

If reporting fails after publication, keep the verified file and name the already published destination and write error on stderr. Retrying to that path must refuse replacement.

## Breaking Change Checklist

- Check flags, statuses, streams and JSON fields against the [CLI reference](../../docs/cli.md), [executable tests](../../test/cli_test.go) and F1–C2 in [acceptance](../architecture/acceptance.md).
- Update the [desktop assessment mapping](desktop-mesh.md) with any [mesh](../domains/mesh.md) change. Keep JSON v1 compatible.
