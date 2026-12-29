// What the page does to docling.rs's markdown, the same as server.py does on
// the server for docling-rs.convert, as far as the browser's build allows: a
// picture is a file named fig-N, a presentation goes slide by slide with its
// speaker notes, a Word document's footnotes come where it calls them, no
// heading is deeper than markdown's sixth level. No DOM here:
// convert.test.js runs it in Node.
import { bounded, leftOut } from './gaps.js'
import { placeNotes, takeNotes, unmarked } from './notes.js'

export const KINDS = new Set(['pdf', 'docx', 'xlsx', 'pptx'])

export const extension = (name) => /\.([a-z0-9]+)$/i.exec(String(name ?? ''))?.[1].toLowerCase() ?? ''

export const SLIDE_BREAK = '<!-- gosidian:slide -->'

// A page with fewer letters and digits than this has no text to speak of: a
// scan with a stamp or a page number on it.
const MIN_LETTERS = 10

// A slide's first line is its title when it has no title placeholder, unless
// it is longer than this (server.py's SLIDE_TITLE_MAX).
const SLIDE_TITLE_MAX = 150

// The pictures gosidian stores as they are; docling.rs hands an office
// document's picture as the document keeps it.
const PICTURES = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp' }

const oneLine = (s) => String(s ?? '').split(/\s+/).filter(Boolean).join(' ')

// A line of text in markdown, escaped as docling escapes its own.
const mdText = (s) =>
  oneLine(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/(?<!\\)_/g, '\\_')

function bytesOf(base64) {
  const bin = atob(base64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out.buffer
}

// takePictures puts each picture the markdown holds as a data: address in a
// file of its own. One gosidian cannot store (a metafile, which docling.rs
// leaves as <!-- image -->, or a BMP) goes, and is counted. Found by hand,
// not with a regular expression: an address may be megabytes long.
export function takePictures(md) {
  const pictures = []
  let missing = 0
  const out = []
  let at = 0
  for (;;) {
    const link = md.indexOf('](data:', at)
    if (link < 0) break
    const open = md.lastIndexOf('![', link)
    const end = md.indexOf(')', link)
    if (end < 0) break
    if (open < at || md.slice(open, link).includes('\n')) {
      out.push(md.slice(at, link + 7))
      at = link + 7
      continue
    }
    const head = /^data:([a-z0-9.+/-]+);base64,/i.exec(md.slice(link + 2, link + 102))
    const mime = head?.[1].toLowerCase() ?? ''
    let data = null
    try {
      data = PICTURES[mime] ? bytesOf(md.slice(link + 2 + head[0].length, end)) : null
    } catch {
      // Not base64: no picture.
    }
    out.push(md.slice(at, open))
    if (data) {
      const name = `fig-${pictures.length + 1}.${PICTURES[mime]}`
      const alt = unmarked(md.slice(open + 2, link))
      pictures.push({ name, mime, data })
      // docling.rs calls "Image" a picture without words of its own.
      out.push(`![${alt === 'Image' ? '' : alt}](${name})`)
    } else {
      missing++
    }
    at = end + 1
  }
  out.push(md.slice(at))
  const text = out.join('').replace(/<!-- image -->/g, () => {
    missing++
    return ''
  })
  return { md: text, pictures, missing }
}

const bodyOf = (items) => (items ?? []).filter((i) => (i.content_layer ?? 'body') === 'body')
const pageOf = (item) => item.prov?.[0]?.page_no

// slidesMarkdown makes a section of each slide, as server.py's
// slides_markdown does: its title, what it holds without the lines and the
// pictures on more than half the slides (a footer, a logo), its notes.
function slidesMarkdown(md, doc) {
  const pages = Object.keys(doc.pages ?? {}).map(Number).sort((a, b) => a - b)
  // docling.rs writes no break for a slide with nothing on it: the parts are
  // the slides that hold something, in order. A track is a video or a sound,
  // shown as its poster when it has one.
  const shown = [...bodyOf(doc.tables), ...bodyOf(doc.pictures), ...bodyOf(doc.tracks).filter((t) => t.image)]
  const held = new Set([...bodyOf(doc.texts).filter((t) => oneLine(t.text)), ...shown].map(pageOf))
  const parts = md.split(SLIDE_BREAK)
  const filled = pages.filter((n) => held.has(n))
  if (parts.length !== filled.length) return { md: parts.join('\n\n'), title: '' }
  const lines = new Map(filled.map((n, i) => [n, parts[i].split('\n')]))

  const isTitle = (l) => /^# /.test(l)
  const mayRepeat = (l) => l.trim() !== '' && !isTitle(l) && !l.startsWith('|')
  const seen = new Map()
  for (const ls of lines.values()) {
    for (const l of new Set(ls.filter(mayRepeat).map((x) => x.trim()))) seen.set(l, (seen.get(l) ?? 0) + 1)
  }
  const common = (l) => pages.length >= 3 && mayRepeat(l) && seen.get(l.trim()) * 2 > pages.length

  const notes = new Map()
  for (const t of doc.texts ?? []) {
    if (t.content_layer !== 'notes') continue
    const said = String(t.text ?? '').split(/[\v\n]/).filter((x) => x.trim()).map(mdText)
    notes.set(pageOf(t), [...(notes.get(pageOf(t)) ?? []), ...said])
  }

  let first = ''
  const out = []
  for (const n of pages) {
    const ls = (lines.get(n) ?? []).filter((l) => !common(l))
    let title = ls.filter(isTitle).map((l) => l.slice(2).trim()).join(' ')
    let body = ls.filter((l) => !isTitle(l))
    if (!title) {
      const at = body.findIndex((l) => l.trim())
      const line = at < 0 ? '' : body[at].trim().replace(/^(?:[-*+]|\d+[.)]) /, '')
      if (line && line.length <= SLIDE_TITLE_MAX && !/^(?:\||!\[|<!--|```)/.test(line)) {
        title = line
        body = body.filter((_, i) => i !== at)
      }
    }
    first ||= title
    out.push(`## Slide ${n}${title ? ` — ${title}` : ''}`, body.join('\n').trim())
    const said = notes.get(n)
    if (said?.length) out.push([`**Notes**: ${said[0]}`, ...said.slice(1)].map((x) => `> ${x}`).join('\n>\n'))
  }
  return { md: out.filter(Boolean).join('\n\n'), title: first }
}

// thinPages are the pages of a PDF without text to read, a scan's: too few
// letters, or most of its characters ones the PDF does not say.
export function thinPages(doc) {
  const text = new Map(Object.keys(doc.pages ?? {}).map((n) => [Number(n), '']))
  for (const t of bodyOf(doc.texts)) text.set(pageOf(t), (text.get(pageOf(t)) ?? '') + t.text)
  const thin = []
  for (const [n, s] of text) {
    const letters = (s.match(/[\p{L}\p{N}]/gu) ?? []).length
    const unknown = (s.match(/[\u{FFFD}\p{Co}]/gu) ?? []).length
    if (letters < MIN_LETTERS || unknown > letters) thin.push(n)
  }
  return { thin: thin.sort((a, b) => a - b), pages: text.size }
}

const plain = (s) => s.replace(/\\([_*#[\]])/g, '$1').replace(/[*`]/g, '').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&').trim()

/**
 * assemble makes what the window gets of docling.rs's markdown and its JSON,
 * null for a sheet or a Word document when it is not worth its size:
 * { markdown, title, pages, tables, thin_pages, missing_pictures, warnings,
 * pictures: [{name, mime, data}] }, or { code: 'no_text' } for a PDF with
 * nothing to read. pages is 0 for a kind that has none. warnings are the
 * short lines of what else the markdown leaves out: said, and what the JSON
 * says; the thin pages and the missing pictures have fields of their own.
 */
export function assemble(ext, md, doc, said = []) {
  let title = ''
  let thin = []
  let pages = 0
  if (ext === 'pdf') {
    const found = thinPages(doc)
    if (found.thin.length === found.pages) return { code: 'no_text' }
    ;({ thin, pages } = found)
  }
  if (ext === 'pptx') {
    pages = Object.keys(doc.pages ?? {}).length
    ;({ md, title } = slidesMarkdown(md, doc))
  }
  const taken = takePictures(md)
  const text = taken.md.replace(/^#{7,} /gm, '###### ').replace(/\n{3,}/g, '\n\n').trim()
  return {
    markdown: ext === 'docx' && doc ? placeNotes(`${text}\n`, takeNotes(doc)) : `${text}\n`,
    // docling.rs finds no heading in a PDF without its models: a line with a #
    // there is a comment of some code.
    title: plain(title || (ext === 'pdf' ? '' : unmarked(/^#{1,6} (.+)$/m.exec(text)?.[1]))),
    pages,
    tables: (text.match(/^\|(?:\s*:?-+:?\s*\|)+\s*$/gm) ?? []).length,
    thin_pages: thin,
    missing_pictures: taken.missing,
    warnings: bounded([...said, ...(doc ? leftOut(doc) : [])]),
    pictures: taken.pictures,
  }
}
