// One conversion: the page starts a worker for each document and ends it
// with the document, or when it takes too long or is cancelled, so its memory
// goes back and nothing of a document meets the next one.
import { SLIDE_BREAK, assemble } from './convert.js'

self.onmessage = async (e) => {
  const { file, ext, engine } = e.data
  const fail = (code, detail) => self.postMessage({ type: 'failed', code, detail })
  let docling
  let bytes
  try {
    ;[docling, bytes] = await Promise.all([
      import(`./${engine}/docling_wasm.js`).then(async (m) => {
        await m.default({ module_or_path: new URL(`./${engine}/docling_wasm_bg.wasm`, import.meta.url) })
        return m
      }),
      file.arrayBuffer().then((b) => new Uint8Array(b)),
    ])
  } catch (x) {
    return fail('unreadable', String(x?.message ?? x))
  }
  self.postMessage({ type: 'progress', stage: 'converting' })
  try {
    const name = `document.${ext}`
    const slides = ext === 'pptx'
    const md = docling.convert(bytes, name, 'md', 'embedded', undefined, slides ? SLIDE_BREAK : undefined)
    // docling's own JSON says what the markdown does not: which pages of a
    // PDF hold text, a slide's speaker notes.
    const doc = slides || ext === 'pdf' ? JSON.parse(docling.convert(bytes, name, 'json')) : null
    const out = assemble(ext, md, doc)
    if (out.code) return fail(out.code)
    self.postMessage(
      { type: 'converted', ...out, engine: `docling-rs-wasm ${docling.version()}` },
      out.pictures.map((p) => p.data),
    )
  } catch (x) {
    const said = String(x?.message ?? x)
    fail(/no embedded text layer/i.test(said) ? 'no_text' : /password|encrypt/i.test(said) ? 'locked' : 'unreadable', said)
  }
}
