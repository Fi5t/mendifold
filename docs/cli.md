# CLI reference

```text
mendifold inspect [--deep] [--independent-solids] [--near-vertices] [--json] INPUT.stl
mendifold repair --output OUTPUT.stl [--format binary|ascii] [--guidance] [--json] INPUT.stl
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
| 4 | Diagnostic on stderr | Input, output, a requested scan, or reporting failed. Check stderr for a saved path. |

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

## Deep inspection

Run `mendifold inspect --deep part.stl` to check for intersecting triangles across the entire file, including separate shells. Touching only at a shared vertex or along a shared edge is allowed. Crossings, coplanar overlaps and other contacts beyond those shared points or edges count as conflicts. The scan skips zero-area triangles and keeps only the first copy of each unordered face. The ordinary assessment still counts every record.

The scan can take several seconds or longer on dense models. It also runs on inputs with edge failures. Text output adds the number of conflicting pairs and distinct affected faces. Add `--json` to get schema version 2, which retains the v1 fields and adds a top-level object like this one.

```json
{"intersections":{"pairs":3,"faces":4,"examples":[[2,4],[2,5],[2,7]]}}
```

Each example identifies two original STL records, numbered from zero. A face may appear in several pairs. Counts cover the complete scan, while examples include at most the first 100 conflicts in traversal order. An empty scan reports zero counts and an empty array.

If `--deep` or `--independent-solids` fails during scanning, the CLI exits 4 with a diagnostic on stderr and empty stdout.

**On completion, exit status still reflects edge checks.** To require both checks in a script, require exit 0 and `intersections.pairs == 0`. Without either scan flag, the field is absent and the scan has not run. The flag takes no value and applies only to `inspect`. To check a repaired copy, run deep inspection on the saved file.

## Shell orientation

Run `mendifold inspect --independent-solids part.stl` when each part should be a separate solid. This includes the whole-mesh intersection scan. You may also pass `--deep`. Both flags apply only to `inspect`. A reversed part can pass every edge check and still exit 0.

With `--json`, schema version 3 retains the v2 fields and adds `shells`. For example, a reversed tetrahedron produces this entry.

```json
{"shells":[{"status":"likely_inverted","reason":"The shell has negative signed volume.","records":[0,1,2,3]}]}
```

| Shell status | Meaning |
| --- | --- |
| `outward` | A closed, consistently wound, independent exterior has positive signed volume. |
| `likely_inverted` | The same checks pass, but the signed volume is negative. Review the part before changing its winding. |
| `indeterminate` | A defect, contact, nesting or uncertain geometry prevents a reliable conclusion. See `reason`. |

Each shell groups faces connected by shared edges. Its `records` list contains ascending, zero-based STL record numbers, including duplicate faces. Shells appear in order of first record. Flat triangles are omitted and an all-flat file returns `"shells":[]`. Use the status in scripts. The explanation is for people.

Orientation comes from vertex order. Stored normals and the volume of other parts cannot cancel or reverse a verdict. An inner surface may bound a cavity. It stays `indeterminate` even when several touching patches together form the enclosure. The patches keep their separate record lists. Inspection never flips faces. Large files can take longer to check and the full record lists can make reports larger.

## Nearby vertices

```sh
mendifold inspect --near-vertices --json part.stl
```

This opt-in inspection measures tiny gaps between distinct, nonadjacent vertices on open boundaries. For each pair it compares distance `d` with the shortest positive edge length `L` incident to either point, including interior edges. The experimental cutoff is `0 < d/L ≤ 2^-20`. The check uses decoded coordinates. Two positions that round to the same binary STL point have one ID and cannot form a pair.

The flag takes no value. It works alone or alongside `--deep` and `--independent-solids`. With `--json`, it selects schema 5 and adds `near_vertices` to the requested inspection fields. Omitting it preserves the existing schema. A completed scan retains the ordinary edge exit status, including exit 1 for open boundaries.

| Field in `near_vertices` | Meaning |
| --- | --- |
| `threshold` | Dimensionless ratio 2⁻²⁰ |
| `boundary_vertices` | Unique endpoints of single-use edges across the model |
| `pairs` | Total qualifying unordered pairs, including those sharing an endpoint |
| `examples` | First 100 pairs or fewer, sorted by ascending point IDs. Empty when none qualify. |

Each example has two zero-based `ids` and corresponding XYZ `points`, followed by `distance`, `scale` and `ratio`. IDs follow the first occurrence of each distinct point, including points in flat records. Only nondegenerate records contribute edges. Distance and scale use model units. A measurement outside the positive finite floating-point range is `null`. The exact inclusion decision still applies.

The text report lists the same totals and examples. If the search exceeds its work limit, the CLI exits 4 with an incomplete-scan diagnostic on stderr and no report. A completed scan never changes geometry or the repair decision. See [how to interpret a pair](desktop.md#review-nearby-vertices).

## Repair guidance

```sh
mendifold repair --guidance --json --output repaired.stl part.stl
```

**This command writes a copy on success.** Choose an unused path. The repair-only flag `--guidance` takes no value. It leaves the normal text report and exit codes unchanged. With `--json` it selects schema version 4, which retains the v1 repair fields. On exit 3 the report includes both the readable `reason` and a `refusal` object. A successful report omits `refusal`.

- Use `operation` and `cause` in scripts. For example, `orient` and `open_boundary` mean only one face remains on an edge after cleanup. Removing a duplicate can expose that edge.
- Show `explanation` and `action` to the user.
- Each entry in `locations` gives a `kind`, an original zero-based STL `record` (including flat and duplicate records in the numbering), and `points` in source XYZ coordinates. A `point` has one triple, an `edge` has two and a `face` has three. A `region` has the three vertices of a parent triangle and marks an approximate site of an attempted edit.

Read all locations together. A precision conflict can involve two source points, and a new contact can involve several parent faces. An empty array means there is no reliable site to highlight. See [recovery examples](desktop.md#when-repair-stops).

## Saving a copy

The CLI parses the source before checking the destination, then attempts repair. Choose a new path. Existing files, directories, symlinks (including dangling links), and hard-link aliases are refused. The engine writes a temporary file in the destination directory, verifies it, and creates the final name with an exclusive hard link. A concurrent writer cannot be overwritten.

If the temporary name cannot be removed after publication, the verified copy is saved. The CLI exits 0 with the usual report and writes a cleanup warning to stderr. No retry is needed.

Errors before reporting leave stdout empty. If stdout fails after publication, the report may be partial. The CLI exits 4, keeps the verified file, and identifies its path and the write error on stderr.
