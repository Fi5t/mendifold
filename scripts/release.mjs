import { readFileSync, writeFileSync } from 'node:fs'

const [command, tag] = process.argv.slice(2)

function fail(message) {
  console.error(message)
  process.exit(1)
}

// Numeric prerelease identifiers have the same leading-zero rule as the core.
const match = /^v((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*))(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/.exec(tag)
if (!match || match[2]?.split('.').some(id => /^0\d+$/.test(id))) {
  fail('Expected a SemVer tag such as v0.1.0 or v0.1.0-rc.1')
}
const core = match[1]
const config = JSON.parse(readFileSync('wails.json', 'utf8'))
const changelog = readFileSync('CHANGELOG.md', 'utf8').replaceAll('\r\n', '\n')
const sections = changelog.split(/(?=^## )/m)
const unreleased = '## [Unreleased]'
const heading = '## [' + tag.slice(1) + ']'
const releases = sections.filter(section => section.startsWith(heading))

function notes(section) {
  const body = section.slice(section.indexOf('\n') + 1).split(/^\[.*\]: /m)[0].trim()
  if (!/^- \S/m.test(body)) fail('Expected at least one changelog bullet')
  return body
}

if (command === 'prepare') {
  if (releases.length) fail('Changelog already contains ' + tag)
  if (!sections[1]?.startsWith(unreleased + '\n')) fail('Expected ' + unreleased + ' first')
  notes(sections[1])
  const date = new Date().toISOString().slice(0, 10)
  sections[1] = unreleased + '\n\n' + heading + ' - ' + date + sections[1].slice(unreleased.length)
  config.info.productVersion = core
  writeFileSync('wails.json', JSON.stringify(config, null, 2) + '\n')
  writeFileSync('CHANGELOG.md', sections.join(''))
} else if (command === 'notes') {
  if (config.info.productVersion !== core) fail('wails.json productVersion must be ' + core)
  if (releases.length !== 1 || !/^ - \d{4}-\d{2}-\d{2}\n/.test(releases[0].slice(heading.length))) {
    fail('Expected one dated changelog section for ' + tag)
  }
  console.log(notes(releases[0]))
} else {
  fail('Usage: node scripts/release.mjs prepare|notes vX.Y.Z')
}
