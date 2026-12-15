import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'

function fixture(t, changes = '### Added\n\n- New feature') {
  const cwd = mkdtempSync(join(tmpdir(), 'mendifold-release-'))
  t.after(() => rmSync(cwd, { recursive: true }))
  const file = join(cwd, 'CHANGELOG.md')
  writeFileSync(file, '# Changelog\n\n## [Unreleased]\n\n' + changes +
    '\n\n## [0.1.0] - 2026-01-01\n\n- Older change\n\n[0.1.0]: https://example.org\n')
  writeFileSync(join(cwd, 'wails.json'), '{"info":{"productVersion":"0.1.0"}}')
  return (command, tag, status = 0) => {
    const result = spawnSync(process.execPath, [join(import.meta.dirname, 'release.mjs'), command, tag],
      { cwd, encoding: 'utf8' })
    assert.equal(result.status, status, result.stderr)
    return { output: result.stdout, changelog: readFileSync(file, 'utf8') }
  }
}

test('prepare updates native metadata and extracts only the tagged changes', t => {
  const run = fixture(t)
  const tag = 'v0.2.0-rc.1+build.07'
  assert.equal(run('notes', 'v0.1.0').output, '- Older change\n')
  assert.match(run('prepare', tag).changelog, /## \[Unreleased\]\n\n## \[0\.2\.0-rc\.1\+build\.07\] - \d{4}-\d{2}-\d{2}/)
  assert.equal(run('notes', tag).output, '### Added\n\n- New feature\n')
  run('prepare', tag, 1)
  run('notes', 'v0.1.0', 1)
  run('notes', 'v0.2.0', 1)
})

test('reject malformed versions and empty changelog sections', t => {
  const run = fixture(t)
  for (const tag of ['1.2.3', 'v1', 'v1.2', 'v01.2.3', 'v1.0.0-rc.01', 'v1.2.3-', 'v1.2.3+x..y']) {
    run('prepare', tag, 1)
  }
  fixture(t, '### Fixed')('prepare', 'v1.0.0', 1)
})
