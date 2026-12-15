# CLI reference

```text
mendifold inspect [--json] INPUT.stl
mendifold repair --output OUTPUT.stl [--format binary|ascii] [--json] INPUT.stl
mendifold --help
mendifold --version
```

Supply one nonempty input path. Options can precede or follow it. Use `--` to end option processing for paths beginning with a dash. Options with values accept both `--format ascii` and `--format=ascii`. Repeated options, empty paths, and repair options on `inspect` are usage errors.

The engine detects the encoding from the file contents. Repair preserves it unless you request conversion. Only the destination file receives STL bytes.

## Exit codes

| Exit | Status | Meaning |
| --- | --- | --- |
| 0 | `edge_valid` or `repaired` | Inspection passed or the verified copy was saved. Help and version also exit 0. |
| 1 | `edge_invalid` | Inspection completed and found edge failures. |
| 2 | Diagnostic on stderr | Invalid arguments or malformed STL. |
| 3 | `unresolved` | Repair or conversion failed a [geometry check](repair.md). No copy was saved. |
| 4 | Diagnostic on stderr | Input, output, or reporting failed. Check stderr for a saved path. |

## JSON v1

By default stdout contains a human-readable report. With `--json`, each completed assessment produces one UTF-8 object followed by a newline, including exits 1 and 3. Zero counts and null fields are explicit.

| Field | Value |
| --- | --- |
| `schema_version` | Integer `1` |
| `status` | One of the four statuses above |
| `input_format` | `ascii` or `binary` |
| `before` | Source assessment |
| `after` | Assessment of the serialized result, last available candidate assessment on refusal, or `null` |
| `output` | Published path on success, otherwise `null` |
| `reason` | Explanation for an unresolved repair, otherwise `null` |

Each assessment contains a Boolean `edge_valid` and the following nonnegative integer counts.

| Group | Fields |
| --- | --- |
| Size | `triangles`, `vertices` |
| Edge failures | `boundary_edges`, `overincident_edges`, `inconsistent_winding_edges` |
| Face failures | `duplicate_faces`, `degenerate_faces` |
| Additional diagnostics | `disconnected_vertex_links`, `edge_connected_components`, `stored_normal_mismatches` |

## Saving a copy

The CLI parses the source before checking the destination, then attempts repair. Choose a new path. Existing files, directories, symlinks (including dangling links), and hard-link aliases are refused. The engine writes a temporary file in the destination directory, verifies it, and creates the final name with an exclusive hard link. A concurrent writer cannot be overwritten.

If the temporary name cannot be removed after publication, the verified copy is saved. The CLI exits 0 with the usual report and writes a cleanup warning to stderr. No retry is needed.

Errors before reporting leave stdout empty. If stdout fails after publication, the report may be partial. The CLI exits 4, keeps the verified file, and identifies its path and the write error on stderr.
