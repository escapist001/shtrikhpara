import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'

const go = process.env.REVISION_GO || 'go'
const root = execFileSync(go, ['env', 'GOROOT'], { encoding: 'utf8' }).trim()
const destination = 'web/public/engine'
mkdirSync(destination, { recursive: true })
const binary = join(destination, 'revision.wasm')
try {
  execFileSync(go, ['build', '-trimpath', '-ldflags=-s -w', '-o', binary, './cmd/revision-wasm'], {
    env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
    stdio: 'inherit',
  })
  writeFileSync(binary + '.gz', gzipSync(readFileSync(binary), { level: 9 }))
} finally {
  rmSync(binary, { force: true })
}
copyFileSync(join(root, 'lib', 'wasm', 'wasm_exec.js'), join(destination, 'wasm_exec.js'))
copyFileSync(join(root, 'LICENSE'), join(destination, 'LICENSE'))
