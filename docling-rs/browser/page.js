// The page of the app docling-rs, which gosidian frames out of sight: it
// converts one document at a time for the window around it, through the
// bridge convert/1 (gosidian's docs/plugins.md). The window hands it the
// file, a worker converts it here, and the markdown and the pictures go back
// to the window: the document is sent nowhere. It takes a message only from
// its parent and from gosidian's origin, as ?origin= names it.
import { KINDS, extension } from './convert.js'

const BRIDGE = 'convert/1'

const origin = (() => {
  try {
    const o = new URLSearchParams(location.search).get('origin')
    return o && /^https?:$/.test(new URL(o).protocol) && new URL(o).origin === o ? o : null
  } catch {
    return null
  }
})()

const post = (msg, transfer = []) => parent.postMessage({ bridge: BRIDGE, ...msg }, origin, transfer)

const settings = fetch('config.json').then((r) => (r.ok ? r.json() : Promise.reject(new Error(`config.json: ${r.status}`))))

let running = null

function stop() {
  if (!running) return
  clearTimeout(running.timer)
  running.worker.terminate()
  running = null
}

async function convert(id, file) {
  stop()
  const fail = (code, more = {}) => post({ type: 'failed', id, code, ...more })
  const ext = file instanceof Blob ? extension(file.name) : ''
  if (!KINDS.has(ext)) return fail('unsupported')
  let set
  try {
    set = await settings
  } catch (e) {
    return fail('unreadable', { detail: String(e?.message ?? e) })
  }
  if (file.size > set.max_bytes) return fail('too_large', { limit: set.max_bytes })
  stop() // another document came while the settings did
  const worker = new Worker('worker.js', { type: 'module' })
  running = { worker, timer: 0 }
  worker.onmessage = (e) => {
    if (running?.worker !== worker) return
    const said = e.data
    if (said.type === 'progress') {
      // The time is the document's: the module may come over a slow line.
      running.timer = setTimeout(() => {
        stop()
        fail('timeout', { limit: set.timeout })
      }, set.timeout * 1000)
      return post({ ...said, id })
    }
    stop()
    if (said.type === 'converted') post({ ...said, id }, said.pictures.map((p) => p.data))
    else fail(said.code, { detail: said.detail })
  }
  // The module did not load, or the document took more memory than there is.
  worker.onerror = (e) => {
    if (running?.worker !== worker) return
    stop()
    fail('unreadable', { detail: e.message || 'the worker stopped' })
  }
  post({ type: 'progress', id, stage: 'loading' })
  worker.postMessage({ file, ext, engine: set.engine })
}

if (origin && parent !== window) {
  addEventListener('message', (e) => {
    if (e.source !== parent || e.origin !== origin || e.data?.bridge !== BRIDGE) return
    if (e.data.type === 'convert') void convert(e.data.id, e.data.file)
  })
  post({ type: 'ready' })
}
