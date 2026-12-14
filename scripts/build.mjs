import { spawnSync } from 'node:child_process'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const go = process.env.GO_BIN || 'go'
const version = process.env.OCBT_VERSION || '0.1.0-dev'
if (!/^[a-zA-Z0-9.+-]+$/.test(version)) throw new Error('OCBT_VERSION tidak valid')

function run(command, args, env = process.env) {
  const result = spawnSync(command, args, { cwd: root, env, stdio: 'inherit', shell: false })
  if (result.error) throw result.error
  if (result.status !== 0) process.exit(result.status || 1)
}

// npm's JavaScript entry point also works on Windows without a shell.
const npmCLI = process.env.npm_execpath
if (npmCLI) run(process.execPath, [npmCLI, '--prefix', 'web', 'run', 'build'])
else {
  const result = spawnSync(process.platform === 'win32' ? 'npm.cmd' : 'npm', ['--prefix', 'web', 'run', 'build'], { cwd: root, stdio: 'inherit', shell: process.platform === 'win32' })
  if (result.error) throw result.error
  if (result.status !== 0) process.exit(result.status || 1)
}
mkdirSync(path.join(root, 'bin'), { recursive: true })
const nativeOS = process.platform === 'win32' ? 'windows' : process.platform
const nativeArch = process.arch === 'x64' ? 'amd64' : process.arch
const targets = process.argv.includes('--all')
  ? [['windows', 'amd64'], ['linux', 'amd64'], ['linux', 'arm64'], ['darwin', 'amd64'], ['darwin', 'arm64']]
  : [[nativeOS, nativeArch]]
const sums = []
for (const [os, arch] of targets) {
  const name = process.argv.includes('--all') ? `ocbt-${os}-${arch}${os === 'windows' ? '.exe' : ''}` : `ocbt${os === 'windows' ? '.exe' : ''}`
  const output = path.join('bin', name)
  console.log(`Building ${os}/${arch} → ${output}`)
  run(go, ['build', '-trimpath', '-ldflags', `-s -w -X main.version=${version}`, '-o', output, './cmd/ocbt'], { ...process.env, CGO_ENABLED: '0', GOOS: os, GOARCH: arch })
  sums.push(`${createHash('sha256').update(readFileSync(path.join(root, output))).digest('hex')}  ${name}`)
}
writeFileSync(path.join(root, 'bin', process.argv.includes('--all') ? 'SHA256SUMS' : 'SHA256SUMS-local'), sums.join('\n') + '\n')
