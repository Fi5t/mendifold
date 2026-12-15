# Releasing Mendifold

The desktop app and CLI share one [SemVer](https://semver.org/) tag and [changelog](../CHANGELOG.md). The [JSON report](cli.md#json-v1) has its own schema version.

## Downloads

Each [GitHub release](https://github.com/Fi5t/mendifold/releases) contains separate desktop and CLI archives plus `SHA256SUMS`. Extract the archive for the program you need. Keep the two Windows executables in separate directories because their names differ only by case.

| Platform | Desktop | CLI |
| --- | --- | --- |
| Windows x64 | ZIP with `Mendifold.exe`. Requires WebView2 | ZIP with `mendifold.exe` |
| Linux x64 | tar.gz with `Mendifold`. Built on Ubuntu 24.04 with GTK 3 and WebKitGTK 4.1 | tar.gz with `mendifold`, built with CGO disabled |
| macOS 13+ | ZIP with `Mendifold.app` for Intel and Apple Silicon | Universal tar.gz with `mendifold` |

The workflow uses Wails' ad hoc macOS signature. It has no Apple notarization or Windows publisher certificate, so the OS may warn or block launch.

Compare your downloaded archive's SHA-256 digest against its line in `SHA256SUMS` before extracting it. Use `sha256sum FILE` on Linux, `shasum -a 256 FILE` on macOS or `Get-FileHash FILE -Algorithm SHA256` in PowerShell.

## Choose a version

Use `vMAJOR.MINOR.PATCH`, optionally with a prerelease suffix such as `-rc.1`. While below 1.0, increment the minor for features and breaking changes and the patch for compatible fixes. From 1.0 onward, increment the major for incompatible changes to CLI arguments, exit codes, JSON reports or documented behavior, the minor for compatible additions and the patch for fixes. Call out any breakage in the changelog.

`make version` uses an exact version tag on HEAD and otherwise prints `dev`. Override it with `VERSION` when rehearsing. The Makefile embeds this identity in the CLI and displays tagged versions in the desktop title. Windows and macOS use the numeric core from `wails.json` for native metadata. The private frontend package has no independent release.

## Prepare and publish

1. Start from a tested revision of `master`. Write user-facing changes under `## [Unreleased]` as Markdown bullets starting with `- `. Group them by headings such as `### Added` or `### Fixed`.
2. Prepare the version and review the result. Substitute the intended tag throughout.

   ```sh
   export VERSION=v0.1.1
   make prepare-release
   git diff -- CHANGELOG.md wails.json
   make release-notes
   make check race package
   ```

   Preparation moves the notes to a dated section, opens a fresh Unreleased section and sets the numeric product version. It leaves Git history and tags untouched. Check the [independent geometry and native tests](testing.md), then extract the archives under `dist/`. Verify the executable, license, and CLI version.
3. Commit the two files and land that commit on `master`. On the tested commit, create and push an annotated tag.

   ```sh
   git add CHANGELOG.md wails.json
   git commit -m "Release $VERSION"
   git tag -a "$VERSION" -m "$VERSION"
   git push origin master "$VERSION"
   unset VERSION
   ```

4. Check [GitHub Actions](https://github.com/Fi5t/mendifold/actions) and the published downloads. Never move an already published tag. Release a new patch for a correction.

Pull requests, pushes to `master` and manual runs exercise checks and native packaging without publishing. Only a pushed `v*` tag can publish. The workflow rejects invalid SemVer, missing, duplicate or empty notes and mismatched native versions. It verifies the six expected archives before publishing the changelog section, assets and checksums. Prerelease tags create GitHub prereleases. Only the publication job requests `contents: write` through the built-in GitHub token.
