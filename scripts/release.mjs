#!/usr/bin/env node
// Creates the release tag after checking that everything is ready.
//
//   node scripts/release.mjs 0.1.0          create the annotated tag v0.1.0 locally
//   node scripts/release.mjs 0.1.0 --push   also push the tag, which starts the Release workflow
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const version = (process.argv[2] || '').replace(/^v/, '')
const push = process.argv.includes('--push')
if (!/^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$/.test(version)) {
  console.error('Usage: node scripts/release.mjs <version> [--push]   (for example 0.1.0)')
  process.exit(2)
}
const tag = `v${version}`

function git(...args) {
  const result = spawnSync('git', args, { cwd: root, encoding: 'utf8' })
  if (result.status !== 0) throw new Error(`git ${args.join(' ')}: ${(result.stderr || result.stdout).trim()}`)
  return result.stdout.trim()
}
/**
 * True when CHANGELOG has a heading for exactly this version, written either as
 * "## [1.2.3]" or "## 1.2.3", optionally followed by " - date". Mismatched
 * brackets and longer versions such as 1.2.3-rc.1 do not count.
 */
function hasChangelogEntry(text, version) {
  const headings = [`## [${version}]`, `## ${version}`]
  return text.split(/\r?\n/).some((line) => headings.some((h) => line === h || line.startsWith(`${h} `)))
}
function check(ok, message) {
  if (!ok) {
    console.error(`Belum siap dirilis: ${message}`)
    process.exit(1)
  }
}

check(git('status', '--porcelain') === '', 'ada perubahan yang belum di-commit (git status)')
check(git('rev-parse', '--abbrev-ref', 'HEAD') === 'main', 'rilis dibuat dari branch main')
check(JSON.parse(readFileSync(path.join(root, 'package.json'), 'utf8')).version === version, `versi di package.json harus ${version}`)
check(hasChangelogEntry(readFileSync(path.join(root, 'CHANGELOG.md'), 'utf8'), version), `CHANGELOG.md harus memiliki judul "## [${version}]" atau "## ${version}"`)
check(git('tag', '--list', tag) === '', `tag ${tag} sudah ada`)

git('tag', '-a', tag, '-m', `OCBT Community ${version}`)
console.log(`Tag ${tag} dibuat pada ${git('rev-parse', '--short', 'HEAD')}.`)
if (push) {
  // One atomic push: either the commit and its tag both arrive, or neither does.
  git('push', '--atomic', 'origin', 'main', `refs/tags/${tag}`)
  check(git('ls-remote', '--tags', 'origin', `refs/tags/${tag}`) !== '', `tag ${tag} tidak ditemukan di remote setelah push`)
  console.log(`Tag dikirim. Pantau proses di https://github.com/onyet/ocbt-community/actions`)
} else {
  console.log(`Kirim dengan: git push --atomic origin main refs/tags/${tag}`)
}
