# Changelog

Mendifold follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
See [Releasing Mendifold](docs/releasing.md) for the release process.

## [Unreleased]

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
