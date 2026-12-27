// pack.mjs <dir>: a .br and a .gz beside each file of the page worth it, at
// their best, once at build: the module is 16 MB, 3.3 of them on the way.
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const dir = process.argv[2]
for (const name of readdirSync(dir, { recursive: true })) {
  if (!/\.(js|wasm|html|txt)$/.test(name)) continue
  const f = join(dir, name)
  const raw = readFileSync(f)
  if (raw.length < 1024) continue
  const br = brotliCompressSync(raw, { params: { [constants.BROTLI_PARAM_QUALITY]: 11, [constants.BROTLI_PARAM_LGWIN]: 24, [constants.BROTLI_PARAM_SIZE_HINT]: raw.length } })
  const gz = gzipSync(raw, { level: 9 })
  writeFileSync(f + '.br', br)
  writeFileSync(f + '.gz', gz)
  console.log(name, raw.length, 'gzip', gz.length, 'brotli', br.length)
}
