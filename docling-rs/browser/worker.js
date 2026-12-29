// One conversion: the page starts a worker for each document and ends it
// with the document, or when it takes too long or is cancelled, so its memory
// goes back and nothing of a document meets the next one.
import { SLIDE_BREAK, assemble, takePictures } from './convert.js'
import { pdfGaps, pdfLeftOut } from './gaps.js'
import { markNotes } from './notes.js'

// The longest text whose JSON is made for its warnings alone: past it
// gosidian takes no note, and a large sheet's is a hundred times its text.
const JSON_FOR = 1 << 20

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
    const marked = ext === 'docx' ? await markNotes(bytes) : null
    bytes = marked ?? bytes
    // Tracked changes as accepted, the deleted rows of a table gone too.
    const more = { ...(slides && { page_break_placeholder: SLIDE_BREAK }), ...(ext === 'docx' && { track_changes: 'accept' }) }
    const md = docling.convert_with_options(bytes, name, JSON.stringify({ to: 'md', images: 'embedded', ...more }))
    // docling's own JSON says what the markdown does not: which pages of a
    // PDF hold text, a slide's speaker notes, a Word document's footnotes,
    // and what is hidden.
    const json = () => JSON.parse(docling.convert_with_options(bytes, name, JSON.stringify({ to: 'json', ...more })))
    let doc = null
    if (slides || marked || ext === 'pdf') doc = json()
    else if (takePictures(md).md.length <= JSON_FOR) {
      try {
        doc = json()
      } catch {
        // The text is there: only its warnings are not.
      }
    }
    const out = assemble(ext, md, doc, ext === 'pdf' ? pdfLeftOut(doc, await pdfGaps(bytes)) : [])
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
