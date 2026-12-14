#!/usr/bin/env node
// Packages the binaries produced by `node scripts/build.mjs --all` into release
// archives plus one SHA256SUMS file, in bin/release.
//
//   OCBT_VERSION=0.1.0 node scripts/build.mjs --all && node scripts/package.mjs
//
// Archive names: ocbt_<version>_<os>_<arch>.tar.gz (linux, darwin) and .zip (windows).
// Each archive is flat: the executable, README.md and, on Linux, the systemd example.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { chmodSync, copyFileSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const version = process.env.OCBT_VERSION
if (!version || !/^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$/.test(version)) {
  throw new Error('Set OCBT_VERSION to a semantic version such as 0.1.0 (without the leading v)')
}
const out = path.join(root, 'bin', 'release')
rmSync(out, { recursive: true, force: true })
mkdirSync(out, { recursive: true })

const targets = [
  ['linux', 'amd64'],
  ['linux', 'arm64'],
  ['darwin', 'amd64'],
  ['darwin', 'arm64'],
  ['windows', 'amd64'],
]

function run(command, args, cwd) {
  const result = spawnSync(command, args, { cwd, stdio: 'inherit' })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(`${command} ${args.join(' ')} failed`)
}

const sums = []
for (const [os, arch] of targets) {
  const exe = os === 'windows' ? 'ocbt.exe' : 'ocbt'
  const built = path.join(root, 'bin', `ocbt-${os}-${arch}${os === 'windows' ? '.exe' : ''}`)
  if (!existsSync(built)) throw new Error(`${built} is missing; run node scripts/build.mjs --all first`)
  const base = `ocbt_${version}_${os}_${arch}`
  const stage = path.join(out, `.stage-${base}`)
  mkdirSync(stage, { recursive: true })
  copyFileSync(built, path.join(stage, exe))
  if (os !== 'windows') chmodSync(path.join(stage, exe), 0o755)
  copyFileSync(path.join(root, 'README.md'), path.join(stage, 'README.md'))
  if (os === 'linux') copyFileSync(path.join(root, 'deploy', 'ocbt.service.example'), path.join(stage, 'ocbt.service.example'))
  const files = readdirSync(stage).sort()
  const archive = os === 'windows' ? `${base}.zip` : `${base}.tar.gz`
  if (os === 'windows') run('zip', ['-q', '-X', path.join(out, archive), ...files], stage)
  else run('tar', ['-czf', path.join(out, archive), ...files], stage)
  rmSync(stage, { recursive: true, force: true })
  sums.push(`${createHash('sha256').update(readFileSync(path.join(out, archive))).digest('hex')}  ${archive}`)
  console.log(`Packed ${archive}`)
}
writeFileSync(path.join(out, 'SHA256SUMS'), sums.join('\n') + '\n')
copyFileSync(path.join(root, 'scripts', 'install.sh'), path.join(out, 'install.sh'))
copyFileSync(path.join(root, 'scripts', 'install.ps1'), path.join(out, 'install.ps1'))
console.log(`Release files are in ${path.relative(root, out)}`)
