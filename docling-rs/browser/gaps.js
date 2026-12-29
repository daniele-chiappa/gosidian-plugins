// What the markdown of a document leaves out, in the short lines the server's
// warnings are made of (documents.py's left_out, gaps.py's PDF): its hidden
// sheets, slides and text and its comments, as docling's JSON says; the
// values of a PDF's form and a page the PDF names but does not hold, which
// docling.rs passes over without a word. No DOM: gaps.test.js runs it in Node.

const WARNINGS_MAX = 10
const WARNING_CHARS = 200

const oneLine = (s) => String(s ?? '').split(/\s+/).filter(Boolean).join(' ')
const count = (n, one, many) => `${n} ${n === 1 ? one : many}`

// Page numbers in few words: 2, 5-9 and 12 more.
function numbers(ns) {
  const runs = []
  for (const n of [...ns].sort((a, b) => a - b)) {
    if (runs.length && n === runs.at(-1)[1] + 1) runs.at(-1)[1] = n
    else runs.push([n, n])
  }
  const more = runs.slice(10).reduce((sum, [a, b]) => sum + b - a + 1, 0)
  return runs.slice(0, 10).map(([a, b]) => (a === b ? `${a}` : `${a}-${b}`)).join(', ') + (more ? ` and ${more} more` : '')
}

/** leftOut is what docling's JSON says the markdown does not show. */
export function leftOut(doc) {
  const said = []
  const groups = doc.groups ?? []
  const sheets = groups.filter((g) => g.label === 'sheet')
  const hidden = sheets.filter((g) => g.content_layer === 'invisible' && g.children?.length).map((g) => oneLine(String(g.name).replace(/^sheet: /, '')))
  if (hidden.length) {
    const names = hidden.slice(0, 4).map((n) => (n.length <= 30 ? n : `${n.slice(0, 29)}…`)).join(', ')
    said.push(`left out: ${count(hidden.length, 'hidden sheet', 'hidden sheets')} (${names}${hidden.length > 4 ? ` and ${hidden.length - 4} more` : ''})`)
  }
  if (!sheets.length) {
    const items = [...(doc.texts ?? []), ...(doc.tables ?? []), ...(doc.pictures ?? [])]
    const pageOf = (i) => i.prov?.[0]?.page_no
    const shown = new Set(items.filter((i) => (i.content_layer ?? 'body') === 'body').map(pageOf))
    const unseen = items.filter((i) => i.content_layer === 'invisible')
    const slides = new Set(unseen.map(pageOf).filter((n) => n && !shown.has(n)))
    if (slides.size) said.push(`left out: ${count(slides.size, 'hidden slide', 'hidden slides')} (${numbers(slides)})`)
    const texts = unseen.filter((i) => oneLine(i.text) && !slides.has(pageOf(i))).length
    if (texts) said.push(`left out: ${count(texts, 'hidden text', 'hidden texts')}`)
  }
  const comments = groups.filter((g) => g.label === 'comment_section').reduce((n, g) => n + (g.children?.length ?? 0), 0)
  if (comments) said.push(`left out: ${count(comments, 'comment', 'comments')}`)
  return said
}

/** bounded keeps the lines few and short. */
export function bounded(said) {
  const out = said.map((s) => (s.length <= WARNING_CHARS ? s : `${s.slice(0, WARNING_CHARS - 1)}…`))
  return out.length <= WARNINGS_MAX ? out : [...out.slice(0, WARNINGS_MAX - 1), `and ${out.length - WARNINGS_MAX + 1} more`]
}

// --- a PDF's objects, as gaps.py finds them ---

// How long a PDF may be looked at, and what reading its packed objects may
// come to, one stream and all of them: what is read and what it becomes, and
// as much as BROKEN for one that gives nothing.
const TIME_MS = 5000
const PACKED_MAX = 32 << 20
const PACKED_ALL = 128 << 20
const BROKEN = 64 << 10
// An object longer than this, or a string in it, is no page and no field; the
// few words before a stream of objects, and the list of numbers it starts with.
const OBJECT_MAX = 2 << 20
const ABOUT_MAX = 1024
const HEAD_MAX = 1 << 20
const OBJECTS_MAX = 1_000_000
const PAGES_MAX = 100_000
// How much of a field's text is looked for on the page.
const VALUE_CHARS = 1000

// deadline gives what a loop calls at each turn: it throws once the time is up.
function deadline(ms) {
  const end = performance.now() + ms
  return () => {
    if (performance.now() > end) throw new TooLong('too long to read')
  }
}
class TooLong extends Error {}

const TOKEN = /[\0\t\n\f\r ]+|%[^\r\n]*|(<<|\[)|(>>|\])|(\()|<([0-9A-Fa-f\0\t\n\f\r ]*)>|\/([^\0\t\n\f\r ()<>[\]{}/%]*)|([+-]?[0-9]*\.?[0-9]+)|([A-Za-z]+)|[^]/y
const NUMBERS = /(?:^|[^0-9])([0-9]{1,10})[\0\t\n\f\r ]{1,4}[0-9]{1,5}[\0\t\n\f\r ]{1,4}$/
const ROOT = /\/Root[\0\t\n\f\r ]*([0-9]{1,10})[\0\t\n\f\r ]+[0-9]{1,5}[\0\t\n\f\r ]+R/y
const ESCAPES = { n: '\n', r: '\r', t: '\t', b: '\b', f: '\f', '\n': '', '\r': '', '\r\n': '' }

// A reference to an object, and a text: a name is a plain string.
class Ref {
  constructor(number) {
    this.number = number
  }
}
class Text {
  constructor(bytes) {
    this.bytes = bytes
  }
  toString() {
    const s = this.bytes
    const wide = s.startsWith('\xfe\xff') ? 'utf-16be' : s.startsWith('\xff\xfe') ? 'utf-16le' : s.startsWith('\xef\xbb\xbf') ? 'utf-8' : ''
    return wide ? new TextDecoder(wide).decode(Uint8Array.from(s, (c) => c.charCodeAt(0))) : s
  }
}

// The bytes of a file as a string, a character each.
function binary(bytes) {
  const out = []
  for (let i = 0; i < bytes.length; i += 32768) out.push(String.fromCharCode.apply(null, bytes.subarray(i, i + 32768)))
  return out.join('')
}

function stringAt(data, from, check) {
  const part = /[()]|\\(?:[0-7]{1,3}|\r\n|[^])/g
  part.lastIndex = from
  const out = []
  let depth = 1
  for (let m; (m = part.exec(data)); from = part.lastIndex) {
    check()
    out.push(data.slice(from, m.index))
    if (m[0] === ')' && !--depth) return [new Text(out.join('')), part.lastIndex]
    if (m[0] === '(') depth++
    const e = m[0].slice(1)
    out.push(!e ? m[0] : /^[0-7]/.test(e) ? String.fromCharCode(parseInt(e, 8) & 255) : (ESCAPES[e] ?? e))
  }
  throw new Error('a string without an end')
}

// The object at a place of the file and where it ends: at endobj, stream or
// the end; null when it is longer than it may be.
function valueAt(all, from, check, longest = OBJECT_MAX) {
  const stack = [[]]
  const data = all.slice(from, from + longest)
  let at = 0
  while (at < data.length) {
    check()
    TOKEN.lastIndex = at
    const [, opens, closes, string, hexa, name, number, word] = TOKEN.exec(data)
    at = TOKEN.lastIndex
    const top = stack.at(-1)
    if (opens) stack.push([])
    else if (closes) {
      if (stack.length === 1) break
      stack.pop()
      const dict = new Map()
      for (let i = 0; closes === '>>' && i + 1 < top.length; i += 2) if (typeof top[i] === 'string') dict.set(top[i], top[i + 1])
      stack.at(-1).push(closes === ']' ? top : dict)
    } else if (string) {
      const [text, after] = stringAt(data, at, check)
      top.push(text)
      at = after
    } else if (hexa !== undefined) {
      top.push(new Text((hexa.replace(/[^0-9A-Fa-f]/g, '').match(/..?/g) ?? []).map((h) => String.fromCharCode(parseInt(h.padEnd(2, '0'), 16))).join('')))
    } else if (name !== undefined) top.push(name.replace(/#([0-9A-Fa-f]{2})/g, (_, h) => String.fromCharCode(parseInt(h, 16))))
    else if (number) top.push(Number(number))
    else if (word === 'R' && typeof top.at(-2) === 'number') top.splice(-2, 2, new Ref(top.at(-2)))
    else if (word === 'endobj' || word === 'stream' || word === 'obj') break
    else if (word) top.push(null)
  }
  return [stack[0][0] ?? null, from + at]
}

async function inflated(bytes, check) {
  const out = []
  let size = 0
  const reader = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('deflate')).getReader()
  try {
    for (;;) {
      const { done, value } = await reader.read()
      check()
      if (done) break
      out.push(binary(value))
      if ((size += value.length) >= PACKED_MAX) {
        void reader.cancel().catch(() => {})
        break
      }
    }
  } catch (e) {
    // What follows the stream's end, or a damaged one: what came is kept.
    if (e instanceof TooLong) throw e
  }
  return out.join('')
}

class Pdf {
  // The objects by their numbers, the last of each: found by looking for
  // them, not by the file's table, which a damaged one has wrong.
  static async read(bytes, check) {
    const pdf = new Pdf()
    pdf.check = check
    pdf.packed = 0
    const data = (pdf.data = binary(bytes))
    pdf.at = new Map()
    pdf.known = new Map()
    const locked = data.includes('/Encrypt')
    let room = OBJECTS_MAX
    for (let end = data.indexOf('obj'); end >= 0 && room; end = data.indexOf('obj', end + 1)) {
      check()
      const m = NUMBERS.exec(data.slice(Math.max(0, end - 24), end))
      if (!m) continue
      room--
      pdf.at.set(Number(m[1]), [data, end + 3])
      if (!locked && pdf.packed < PACKED_ALL && data.slice(end + 3, end + 500).includes('/ObjStm') && !(await pdf.unpack(bytes, end + 3))) pdf.packed += BROKEN
    }
    return pdf
  }

  async unpack(bytes, at) {
    let about, end
    try {
      ;[about, end] = valueAt(this.data, at, this.check, ABOUT_MAX)
    } catch (e) {
      if (e instanceof TooLong) throw e
      return false
    }
    const filter = about instanceof Map ? about.get('Filter') : null
    if (![filter].flat().every((f) => f === 'FlateDecode') || about.get('Type') !== 'ObjStm' || about.get('DecodeParms')) return false
    const first = about.get('First')
    if (!(first > 0 && first <= HEAD_MAX)) return false
    const start = end + (this.data.startsWith('\r\n', end) ? 2 : 1)
    const stop = this.data.indexOf('endstream', start)
    const given = bytes.subarray(start, Math.min(stop < 0 ? Infinity : stop, start + PACKED_MAX))
    const text = await inflated(given, this.check)
    this.packed += given.length + text.length
    const head = text.slice(0, first).trim().split(/\s+/).map(Number)
    for (let i = 0; i + 1 < head.length; i += 2) this.at.set(head[i], [text, first + head[i + 1]])
    return head.length > 1
  }

  get(v) {
    for (let i = 0; i < 10 && v instanceof Ref; i++) {
      if (!this.known.has(v.number)) {
        const place = this.at.get(v.number)
        let is = null
        try {
          if (place) is = valueAt(...place, this.check)[0]
        } catch (e) {
          if (e instanceof TooLong) throw e
        }
        this.known.set(v.number, is)
      }
      v = this.known.get(v.number)
    }
    return v instanceof Ref ? null : v
  }

  dict(v) {
    v = this.get(v)
    return v instanceof Map ? v : new Map()
  }

  // The pages the tree names, in order: null for one that is not in the
  // file, or is something else.
  pages() {
    let root = null
    for (let end = this.data.lastIndexOf('/Root'); !root && end >= 0; end = end ? this.data.lastIndexOf('/Root', end - 1) : -1) {
      this.check()
      ROOT.lastIndex = 0
      root = ROOT.exec(this.data.slice(end, end + 200))
    }
    const top = root && this.dict(new Ref(Number(root[1]))).get('Pages')
    if (!(this.get(top) instanceof Map)) return []
    const out = []
    const seen = new Set()
    for (const todo = [top]; todo.length; ) {
      this.check()
      // Too many, or a tree that goes round.
      if (out.length + todo.length > PAGES_MAX) return []
      const at = todo.pop()
      if (at instanceof Ref) {
        if (seen.has(at.number)) continue
        seen.add(at.number)
      }
      const node = this.dict(at)
      const kids = this.get(node.get('Kids'))
      if (node.get('Type') !== 'Page' && Array.isArray(kids)) for (const k of kids.toReversed()) todo.push(k)
      else out.push(node.get('Type') === 'Page' ? node : null)
    }
    return out
  }

  // The fields of the form on a page with a value, by who holds it: its
  // text, or null for a box or a button that is ticked.
  filled(page) {
    const out = new Map()
    const annots = this.get(page.get('Annots'))
    for (const ref of Array.isArray(annots) ? annots : []) {
      this.check()
      const widget = this.dict(ref)
      // Hidden, or not shown on a screen.
      if (widget.get('Subtype') !== 'Widget' || this.get(widget.get('F')) & 34) continue
      let [kind, flags, value, holder] = [null, null, null, widget]
      let [node, at] = [widget, ref]
      for (let i = 0; i < 30 && node.size; i++) {
        kind ??= this.get(node.get('FT') ?? null)
        flags ??= this.get(node.get('Ff') ?? null)
        if (value === null && node.get('V') != null) [value, holder] = [this.get(node.get('V')), at instanceof Ref ? at.number : node]
        at = node.get('Parent')
        node = this.dict(at)
      }
      if (kind === 'Btn') {
        const state = value ?? widget.get('AS')
        if (!(flags & 0x10000) && typeof state === 'string' && state !== '' && state !== 'Off') out.set(holder, null)
      } else if (kind === 'Tx' || kind === 'Ch') {
        const texts = (Array.isArray(value) ? value.slice(0, VALUE_CHARS) : [value]).filter((v) => v instanceof Text)
        const said = texts.map((v) => String(new Text(v.bytes.slice(0, 4 * VALUE_CHARS)))).join(' ').trim()
        if (said) out.set(holder, said.slice(0, VALUE_CHARS))
      }
    }
    return out
  }
}

/**
 * pdfGaps is what a PDF has that docling.rs does not give: { pages: how many
 * it names, lost: the numbers of those it does not hold, filled: the text of
 * each field with a value, null for a ticked box, no more than its first
 * VALUE_CHARS }. A help: nothing of a PDF it cannot read, or not in ms.
 */
export async function pdfGaps(bytes, ms = TIME_MS) {
  try {
    const pdf = await Pdf.read(bytes, deadline(ms))
    const pages = pdf.pages()
    const filled = new Map()
    for (const page of pages) if (page?.has('Annots')) for (const [k, v] of pdf.filled(page)) filled.set(k, v)
    return { pages: pages.length, lost: pages.flatMap((p, i) => (p ? [] : [i + 1])), filled: [...filled.values()] }
  } catch {
    return { pages: 0, lost: [], filled: [] }
  }
}

const bare = (s) => s.replace(/\s+/g, '').toLowerCase()

/**
 * pdfLeftOut gives the pages of a PDF's JSON back the numbers they have in
 * the file, which docling.rs counts without the ones it does not find, and
 * says those and the values of the form that are not in its text.
 */
export function pdfLeftOut(doc, { pages, lost, filled }) {
  const said = []
  if (lost.length && Object.keys(doc.pages ?? {}).length === pages - lost.length) {
    const gone = new Set(lost)
    const there = Array.from({ length: pages }, (_, i) => i + 1).filter((n) => !gone.has(n))
    const its = (n) => there[n - 1] ?? n
    doc.pages = Object.fromEntries(Object.entries(doc.pages).map(([n, p]) => [its(Number(n)), { ...p, page_no: its(Number(n)) }]))
    for (const item of [...(doc.texts ?? []), ...(doc.tables ?? []), ...(doc.pictures ?? [])]) for (const p of item.prov ?? []) p.page_no = its(p.page_no)
    said.push(`left out: ${lost.length === 1 ? 'page' : 'pages'} ${numbers(lost)}, which could not be read`)
  }
  const text = bare((doc.texts ?? []).map((t) => t.text).join(' '))
  const check = deadline(TIME_MS)
  let unread = false
  try {
    unread = [...new Set(filled)].some((v) => (check(), v === null || !text.includes(bare(v))))
  } catch {
    // Too many to look for.
  }
  if (unread) {
    said.push(`left out: the ${filled.length === 1 ? 'value of a form field' : `values of ${filled.length} form fields`}, which docling-rs does not read in a pdf`)
  }
  return said
}
