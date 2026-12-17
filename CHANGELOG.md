# Changelog

Mendifold follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
See [Releasing Mendifold](docs/releasing.md) for the release process.

## [Unreleased]

## [0.2.0] - 2026-12-17

### Mesh inspection

- Scan the entire mesh for self-intersections with **Scan** in the viewer or `mendifold inspect --deep`. The viewer can focus both triangles in a conflicting pair and scan Original and Repaired separately.
- Use **Treat shells as independent solids** or `inspect --independent-solids` to check for reversed parts. This includes the intersection scan. Nested shells may bound cavities, so their orientation stays indeterminate.
- Look for tiny gaps along open boundaries with **Nearby vertices** or `inspect --near-vertices`. This experimental check measures gaps relative to local edge lengths and never joins vertices.
- Browse shells in the viewer without running a scan. Click a face or press `[` and `]` to select a shell. Each side of a repair preview remembers its selection. Saving still writes the entire model.

### Repair

- Use **Preview fill** in the desktop app when the only opening is a single triangular loop. Review the added face before saving. The fill must preserve every original vertex and pass a whole-mesh intersection check. Standard repair still stops at open boundaries.
- When repair stops, see why and what to try next. The viewer can focus the affected geometry on the original mesh. Use `repair --guidance --json` for a structured explanation and source locations when available.
- Fixed a rounding error that could let binary STL conversion exceed the 0.01% signed-volume change limit when parts were far apart. The check now uses exact arithmetic. If conversion fails, keep the original encoding.

### CLI compatibility and builds

- Completed inspections still exit based on edge checks. Even with exit 0, check `intersections.pairs` in a deep JSON report for crossings.
- Existing `--json` commands keep schema v1. The new flags select v2 for `--deep`, v3 for `--independent-solids`, v4 for `--guidance` and v5 for `--near-vertices`, including when combined with other inspection flags.
- Building the CLI or desktop app from source now requires Go 1.26 or newer. Updated the Wails development server's Echo dependency to v4.16.3.

## [0.1.0] - 2026-12-15

Mendifold’s first public release includes a desktop viewer and a standalone CLI. Both inspect and repair STL files offline using the same mesh engine.

### Mesh inspection and repair

- Detect binary and ASCII STL files by content. Count triangles, vertices and connected components.
- Find open boundaries, edges shared by more than two faces, inconsistent winding, duplicate faces and zero-area triangles. Report vertex contacts and mismatched normals separately.
- Remove duplicate and degenerate faces, correct winding and regenerate normals. Remove small, unambiguously attached patches and split four-way edges when the face pairing is clear.
- Keep the original encoding or convert between ASCII and binary. Reopen the encoded result to check geometry, precision, edge validity and normals. Check changed faces for unintended intersections.
- Save a verified copy without overwriting the original or any existing file. If temporary file cleanup fails after saving, report the saved path and a warning.

### Desktop viewer

- Open or drop an STL, or try the bundled sample. Check dimensions (assuming millimetres), triangle count and encoding. Track progress and cancel loading or repair previews.
- Explore the model with mouse and keyboard controls for orbit, pan, zoom and fit. Choose a light or dark theme. The viewer uses WebGL 2 with a software fallback.
- Browse findings by type and area, focus on individual edges or faces and use X-ray to see hidden defects.
- Compare the original and repaired meshes from the same angle. Review changes in defect counts, triangles and vertex contacts. Save the exact bytes from the verified preview, even while viewing the original.

### Command line

- Run `mendifold inspect part.stl` or `mendifold repair --output copy.stl part.stl` for a text report. Use `--format ascii` or `--format binary` to convert during repair.
- Automate checks with `--json` reports (schema v1), before and after assessments, reasons for unresolved repairs and distinct exit codes. Use `--help` for usage and `--version` to identify a build.

### Downloads and source

- Download separate desktop and CLI archives for Windows x64, Linux x64 and macOS (Intel and Apple Silicon). Each archive includes the MIT license. Verify downloads against `SHA256SUMS`.
- Build, lint, test and package with Make. GitHub Actions runs checks and builds native packages on all three platforms for release.

### Repair limits

Repair stops at open boundaries or ambiguous edits. A passing edge check does not guarantee printability.
