<h1 align="center">
  <img src="frontend/public/facet.png" width="64" height="64" alt=""><br>
  Mendifold<br>
  <img src="docs/images/name.svg" width="286" height="24" align="top" alt="(Mendifold combines “mend” and “manifold”)">
</h1>

<p align="center">
  <strong>Inspect and repair STL meshes offline.</strong>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/inspection-dark.png">
  <img src="docs/images/inspection.png" alt="Mendifold highlights 49 non-manifold edges in five areas on a spur gear. The Problems panel also lists 22 duplicate faces.">
</picture>

Mendifold pinpoints defects in binary and ASCII STL files. Open a model or choose **Load sample** to try the desktop viewer.

- Find non-manifold edges, open boundaries, inconsistent winding, duplicate faces and zero-area triangles.
- Jump from a problem area to an individual edge or face. Use **X-ray** to see hidden defects.
- Remove duplicate and zero-area faces, correct winding and split four-way edges when the triangle pairing is unambiguous.
- Compare the original and repaired meshes from the same angle, then save a verified copy.

Mendifold preserves the original file. It cannot fill arbitrary holes or guarantee printability. See the [desktop walkthrough](docs/desktop.md#try-the-desktop-app) and [repair limits](docs/repair.md#repair-limits).

[Download for macOS, Windows or Linux](https://github.com/Fi5t/mendifold/releases) · [System requirements and checksums](docs/releasing.md#downloads)

## First launch on macOS

Mendifold releases aren't notarized by Apple, so Gatekeeper may block the first launch. If you trust the download, open Terminal in the folder where you extracted it. Run the matching command to clear quarantine.

- **Desktop** — `xattr -cr Mendifold.app`
- **CLI** — `xattr -cr mendifold`

For the desktop app, you can also try opening it once, then choose [**System Settings → Privacy & Security → Open Anyway**](https://support.apple.com/en-us/102445#openanyway).

## CLI

The standalone CLI uses the same repair engine as the desktop app. Download it or use Go 1.26+ and run `make cli` to build it in `build/bin/cli/`. The examples assume `mendifold` is on your `PATH`.

```sh
mendifold inspect part.stl
mendifold repair --output repaired.stl part.stl
mendifold inspect --json repaired.stl
```

Choose an unused output path. Repair preserves the input encoding unless you pass `--format ascii` or `--format binary`. Both commands support `--json`.

`inspect` exits with `0` when edge checks pass and `1` when they fail. See [JSON fields and exit codes](docs/cli.md) for scripting.

## Contributing

For suspected security issues, follow the [private reporting instructions](SECURITY.md#reporting-a-vulnerability). Keep security reports and attachments private.

For other bug reports, include the smallest shareable STL that reproduces the issue, your platform, the Mendifold version and what you expected to happen.

### Build from source

Desktop development requires Go 1.26+, Node.js 22.14+, npm, GNU Make, Bash and the [Wails prerequisites](https://wails.io/docs/gettingstarted/installation/). Run these commands from the repository root.

```sh
make tools
export PATH="$(go env GOPATH)/bin:$PATH"
make dev
```

Use `make build` for production binaries and `make help` for all targets. Run `make check` and summarize your [verification steps](docs/testing.md) in the pull request.

[Changelog](CHANGELOG.md) · [Release guide](docs/releasing.md) · [MIT license](LICENSE)
