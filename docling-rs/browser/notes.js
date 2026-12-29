// The footnotes and endnotes of a Word document, as documents.py does on the
// server: docling.rs gives them after the text, without their places, so
// each gets a mark where the text calls it and in the note itself, and the
// markdown takes them back as [^1]. A docx is a zip of XML: read, changed
// and written here, without a library. No DOM: notes.test.js runs it in Node.

// A part larger than this is not read.
const XML_MAX = 64 << 20

// Letters of the private use area, which no document has, around the note's
// label: as long as the [^label] that takes its place.
const OPEN = String.fromCharCode(0xe000, 0xe001)
const CLOSE = String.fromCharCode(0xe002)
const MARK = new RegExp(OPEN + '(e?\\d+)' + CLOSE, 'g')
const markOf = (label) => OPEN + label + CLOSE

// --- the zip ---

const CRC = Uint32Array.from({ length: 256 }, (_, n) => {
  for (let i = 0; i < 8; i++) n = n & 1 ? (n >>> 1) ^ 0xedb88320 : n >>> 1
  return n >>> 0
})

function crc32(bytes) {
  let c = 0xffffffff
  for (let i = 0; i < bytes.length; i++) c = CRC[(c ^ bytes[i]) & 255] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

// The files of a zip by its directory, their bytes as they are packed.
function unzip(bytes) {
  const v = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
  let end = bytes.length - 22
  while (end >= 0 && v.getUint32(end, true) !== 0x06054b50) end--
  if (end < 0) throw new Error('not a zip')
  const files = []
  let at = v.getUint32(end + 16, true)
  for (let n = v.getUint16(end + 10, true); n > 0; n--) {
    if (v.getUint32(at, true) !== 0x02014b50) throw new Error('not a plain zip')
    const from = v.getUint32(at + 42, true)
    const [nameLen, moreLen, noteLen] = [28, 30, 32].map((o) => v.getUint16(at + o, true))
    const data = from + 30 + v.getUint16(from + 26, true) + v.getUint16(from + 28, true)
    files.push({
      name: bytes.subarray(at + 46, at + 46 + nameLen),
      flags: v.getUint16(at + 8, true) & 0x0800,
      method: v.getUint16(at + 10, true),
      crc: v.getUint32(at + 16, true),
      size: v.getUint32(at + 24, true),
      packed: bytes.subarray(data, data + v.getUint32(at + 20, true)),
    })
    at += 46 + nameLen + moreLen + noteLen
  }
  return files
}

async function textOf(f) {
  if (f.size > XML_MAX) throw new Error('a part too large')
  const plain = f.method === 0 ? f.packed : new Blob([f.packed]).stream().pipeThrough(new DecompressionStream('deflate-raw'))
  return new TextDecoder('utf-8', { fatal: true }).decode(await new Response(plain).arrayBuffer())
}

function stored(f, text) {
  const packed = new TextEncoder().encode(text)
  return { ...f, method: 0, crc: crc32(packed), size: packed.length, packed }
}

function zip(files) {
  const total = files.reduce((n, f) => n + 76 + 2 * f.name.length + f.packed.length, 22)
  const out = new Uint8Array(total)
  const v = new DataView(out.buffer)
  let at = 0
  // What a file's own header and its line in the directory share.
  const about = (f, o) => {
    v.setUint16(o, 20, true)
    v.setUint16(o + 2, f.flags, true)
    v.setUint16(o + 4, f.method, true)
    v.setUint16(o + 8, 0x21, true) // the first of January 1980
    v.setUint32(o + 10, f.crc, true)
    v.setUint32(o + 14, f.packed.length, true)
    v.setUint32(o + 18, f.size, true)
    v.setUint16(o + 22, f.name.length, true)
  }
  const starts = files.map((f) => {
    const start = at
    v.setUint32(at, 0x04034b50, true)
    about(f, at + 4)
    out.set(f.name, at + 30)
    out.set(f.packed, at + 30 + f.name.length)
    at += 30 + f.name.length + f.packed.length
    return start
  })
  const directory = at
  files.forEach((f, i) => {
    v.setUint32(at, 0x02014b50, true)
    v.setUint16(at + 4, 20, true)
    about(f, at + 6)
    v.setUint32(at + 42, starts[i], true)
    out.set(f.name, at + 46)
    at += 46 + f.name.length
  })
  v.setUint32(at, 0x06054b50, true)
  v.setUint16(at + 8, files.length, true)
  v.setUint16(at + 10, files.length, true)
  v.setUint32(at + 12, at - directory, true)
  v.setUint32(at + 16, directory, true)
  return out
}

// --- the marks ---

const attribute = (tag, name) => new RegExp('\\b' + name + '="([^"]*)"').exec(tag)?.[1]

// Where the run before a place starts, -1 when it is far.
function runBefore(xml, end) {
  const start = Math.max(0, end - 20000)
  const near = xml.slice(start, end)
  const at = Math.max(near.lastIndexOf('<w:r>'), near.lastIndexOf('<w:r '))
  return at < 0 ? -1 : start + at
}

// The text of the document with a mark for each note it calls, numbered in
// their order: the footnotes 1, 2, 3 and the endnotes e1, e2, e3.
function markCalls(xml, labels) {
  const deleted = [...xml.matchAll(/<w:(del|moveFrom)(?: [^>]*[^/>])?>[\s\S]*?<\/w:\1>/g)].map((m) => [m.index, m.index + m[0].length])
  const seen = { footnote: 0, endnote: 0 }
  const out = []
  let at = 0
  for (const m of xml.matchAll(/<w:(footnote|endnote)Reference\b([^>]*)\/>/g)) {
    if (deleted.some(([a, b]) => m.index > a && m.index < b)) continue
    const key = m[1] + attribute(m[2], 'w:id')
    if (!labels.has(key)) labels.set(key, (m[1] === 'endnote' ? 'e' : '') + ++seen[m[1]])
    let from = m.index
    let to = from + m[0].length
    if (/^(1|true|on)$/.test(attribute(m[2], 'w:customMarkFollows') ?? '')) {
      const own = /^(?:<w:t(?: [^>]*)?>[^<]*<\/w:t>|<w:sym\b[^>]*\/>)+/.exec(xml.slice(to, to + 2000))
      if (own) to += own[0].length
    }
    // Under the format of the word it follows, not its own (raised, and
    // small), which would part it from that word.
    let style = ''
    const run = runBefore(xml, from)
    const open = xml.indexOf('>', run) + 1
    const alone = xml.startsWith('</w:r>', to) && /^(?:<w:rPr>(?:(?!<\/w:rPr>)[\s\S])*<\/w:rPr>)?$/.test(xml.slice(open, from))
    if (run >= at && alone) {
      from = open
      if (xml.endsWith('</w:r>', run)) {
        const before = runBefore(xml, run)
        if (before >= 0) style = /^<w:r(?: [^>]*)?>(<w:rPr>(?:(?!<\/w:rPr>)[\s\S])*<\/w:rPr>)/.exec(xml.slice(before, run))?.[1] ?? ''
      }
    }
    out.push(xml.slice(at, from), style, '<w:t>', markOf(labels.get(key)), '</w:t>')
    at = to
  }
  return [...out, xml.slice(at)].join('')
}

// The notes, each paragraph with its note's mark; one that nothing calls,
// which Word does not show, goes.
function markBodies(xml, kind, labels) {
  const note = new RegExp('<w:' + kind + '( [^>]*[^/>])>([\\s\\S]*?)</w:' + kind + '>', 'g')
  return xml.replace(note, (whole, tag, body) => {
    if ((attribute(tag, 'w:type') ?? 'normal') !== 'normal') return whole
    const label = labels.get(kind + attribute(tag, 'w:id'))
    if (!label) return ''
    const plain = body.replace(/<w:pPrChange\b[\s\S]*?<\/w:pPrChange>/g, '')
    const marked = plain.replace(/(<w:p(?: [^>]*[^/>])?>)(<w:pPr>[\s\S]*?<\/w:pPr>|<w:pPr\/>)?/g, (p) => p + '<w:r><w:t>' + markOf(label) + '</w:t></w:r>')
    return '<w:' + kind + tag + '>' + marked + '</w:' + kind + '>'
  })
}

/**
 * markNotes gives a docx whose notes are marked, or null for one without
 * any, or one this does not read: it is converted as it is.
 */
export async function markNotes(bytes) {
  try {
    const files = unzip(bytes)
    const names = files.map((f) => new TextDecoder().decode(f.name))
    const main = names.indexOf('word/document.xml')
    const parts = ['footnote', 'endnote'].map((kind) => [kind, names.indexOf('word/' + kind + 's.xml')]).filter(([, i]) => i >= 0)
    if (main < 0 || !parts.length) return null
    const labels = new Map()
    const text = markCalls(await textOf(files[main]), labels)
    if (!labels.size) return null
    files[main] = stored(files[main], text)
    for (const [kind, i] of parts) files[i] = stored(files[i], markBodies(await textOf(files[i]), kind, labels))
    return zip(files)
  } catch {
    return null
  }
}

// --- the footnotes ---

const oneLine = (s) => s.split(/\s+/).filter(Boolean).join(' ')
const escaped = (s) => String(s ?? '').replace(/(?<!\\)_/g, '\\_').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

// A line that would read as a heading, a list item or a rule, as the text it is.
const asText = (s) =>
  s.replace(/^(\d{1,9})([.)])(?=\s|$)/, '$1\\$2').replace(/^(?=(?:#{1,6}|[-+*])(?:\s|$)|[-=_*](?: *[-=_*]){2,}$)/, '\\')

// What a line of markdown begins with before its text.
const LINE_START = /^(?:[\s>]*(?:[-*+]|\d+[.)]|#{1,6})?|.*\|)$/

// A text with call(label) in place of each mark, and of the space that parts
// it from its word.
function called(text, call) {
  const out = []
  let at = 0
  for (const m of text.matchAll(MARK)) {
    const before = text.slice(at, m.index)
    const line = text.slice(text.lastIndexOf('\n', m.index - 1) + 1, m.index).replace(/ +$/, '')
    out.push(LINE_START.test(line) ? before : before.replace(/ +$/, ''), call(m[1]))
    at = m.index + m[0].length
  }
  return [...out, text.slice(at)].join('')
}

export const unmarked = (text) => called(String(text ?? ''), () => '')

/** takeNotes reads the notes in docling's JSON: by label, their paragraphs. */
export function takeNotes(doc) {
  const inline = new Set((doc?.groups ?? []).filter((g) => g.label === 'inline').map((g) => g.self_ref))
  const whole = new Map()
  for (const t of doc?.texts ?? []) {
    if (t.label !== 'footnote' || t.content_layer !== 'furniture') continue
    const key = inline.has(t.parent?.$ref) ? t.parent.$ref : t.self_ref
    let text = escaped(t.text)
    if (t.hyperlink && unmarked(text).trim()) {
      const url = String(t.hyperlink).replace(/[\s()<>]/g, (c) => '%' + c.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0'))
      text = (text.match(MARK) ?? []).join('') + '[' + unmarked(text) + '](' + url + ')'
    }
    whole.set(key, (whole.get(key) ?? '') + text)
  }
  const notes = new Map()
  const loose = []
  for (const text of whole.values()) {
    const label = [...text.matchAll(MARK)][0]?.[1]
    const paragraphs = text.replace(MARK, '\n\n').split('\n\n').map(oneLine).filter(Boolean).map(asText)
    if (paragraphs.length && label) notes.set(label, paragraphs)
    else if (paragraphs.length) loose.push(paragraphs)
  }
  return { notes, loose }
}

/** placeNotes writes them as markdown's footnotes, where the text calls them. */
export function placeNotes(md, { notes, loose }) {
  const all = new Map(notes)
  const placed = new Set()
  const text = called(md, (label) => {
    if (!all.has(label)) return ''
    placed.add(label)
    return '[^' + label + ']'
  })
  let n = Math.max(0, ...[...all.keys()].filter((l) => !l.startsWith('e')).map(Number))
  for (const note of loose) all.set(String(++n), note)
  if (!all.size) return text
  const order = (l) => (l.startsWith('e') ? 1e9 + Number(l.slice(1)) : Number(l))
  const labels = [...all.keys()].sort((a, b) => order(a) - order(b))
  const lost = labels.filter((l) => !placed.has(l)).map((l) => '[^' + l + ']').join(' ')
  const said = labels.map((l) => '[^' + l + ']: ' + all.get(l).join('\n\n    '))
  return [text.trimEnd(), lost, ...said].filter(Boolean).join('\n\n') + '\n'
}
