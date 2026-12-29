// node --test browser/convert.test.js (scripts/test.sh runs it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { SLIDE_BREAK, assemble, extension, takePictures } from './convert.js'

const PNG = 'iVBORw0KGgo='
const pic = (mime = 'image/png', alt = 'Image') => `![${alt}](data:${mime};base64,${PNG})`
const text = (page_no, t, more = {}) => ({ text: t, label: 'text', content_layer: 'body', prov: [{ page_no }], ...more })
const pages = (n) => Object.fromEntries(Array.from({ length: n }, (_, i) => [i + 1, {}]))

test('the kind of a file is its last extension', () => {
  assert.equal(extension('Notes on lanterns.v2.DOCX'), 'docx')
  assert.equal(extension('lanterns'), '')
  assert.equal(extension(undefined), '')
})

test('a picture becomes a file named in its place', () => {
  const r = takePictures(`A\n\n${pic()}\n\nB ${pic('image/jpeg', 'A lamp')} C`)
  assert.equal(r.md, 'A\n\n![](fig-1.png)\n\nB ![A lamp](fig-2.jpg) C')
  assert.deepEqual(r.pictures.map((p) => [p.name, p.mime, p.data.byteLength]), [['fig-1.png', 'image/png', 8], ['fig-2.jpg', 'image/jpeg', 8]])
  assert.equal(r.missing, 0)
})

test('a picture gosidian cannot store goes and is counted', () => {
  const r = takePictures(`x ${pic('image/bmp')} y <!-- image --> z ![Image](data:image/png;base64,***)`)
  assert.equal(r.md, 'x  y  z ')
  assert.equal(r.missing, 3)
  assert.equal(r.pictures.length, 0)
})

test('a data: link that is no picture stays as it is', () => {
  const md = 'see [this](data:text/plain;base64,QQ==) and\n[that](data:,x'
  assert.deepEqual(takePictures(md), { md, pictures: [], missing: 0 })
})

test('a word document: the title, the tables, no heading past the sixth level', () => {
  const r = assemble('docx', '# The *lantern* book\n\n######## Deep\n\n\n\n| a | b |\n|---|:-:|\n| 1 | 2 |\n', null)
  assert.equal(r.markdown, '# The *lantern* book\n\n###### Deep\n\n| a | b |\n|---|:-:|\n| 1 | 2 |\n')
  assert.equal(r.title, 'The lantern book')
  assert.equal(r.tables, 1)
  assert.equal(r.pages, 0)
})

test('a PDF says which of its pages have no text, one with none is refused', () => {
  const doc = { pages: pages(3), texts: [text(1, 'A page about lanterns.'), text(2, '2'), text(3, '\u{FFFD}'.repeat(30) + 'ab cd ef gh ij')] }
  const r = assemble('pdf', 'A page about lanterns.', doc)
  assert.deepEqual([r.pages, r.thin_pages], [3, [2, 3]])
  assert.equal(r.title, '')
  assert.deepEqual(assemble('pdf', '1', { pages: pages(2), texts: [text(1, '1')] }), { code: 'no_text' })
})

test('a presentation goes slide by slide, with its notes', () => {
  const doc = {
    pages: pages(4),
    texts: [
      text(1, 'Lanterns', { label: 'title' }), text(1, 'Oil'), text(1, 'Acme'),
      text(1, 'Say <hello>\nand snake_case', { content_layer: 'notes' }),
      text(2, 'No title here'), text(2, 'Acme'),
      text(4, 'Wicks', { label: 'title' }), text(4, 'Acme'),
    ],
    tables: [], pictures: [],
  }
  const md = ['# Lanterns\n\n- Oil\n\nAcme', 'No title here\n\nAcme', '# Wicks\n\nAcme'].join(`\n\n${SLIDE_BREAK}\n\n`)
  const r = assemble('pptx', md, doc)
  assert.equal(r.markdown, [
    '## Slide 1 — Lanterns', '- Oil', '> **Notes**: Say &lt;hello&gt;\n>\n> and snake\\_case',
    '## Slide 2 — No title here', '## Slide 3', '## Slide 4 — Wicks',
  ].join('\n\n') + '\n')
  assert.deepEqual([r.title, r.pages], ['Lanterns', 4])
})

test('a slide with nothing but a video keeps its place', () => {
  const doc = { pages: pages(2), texts: [text(2, 'Wicks', { label: 'title' })], tracks: [{ label: 'track', content_layer: 'body', prov: [{ page_no: 1 }], image: {} }] }
  const r = assemble('pptx', `${pic()}\n\n${SLIDE_BREAK}\n\n# Wicks`, doc)
  assert.equal(r.markdown, '## Slide 1\n\n![](fig-1.png)\n\n## Slide 2 — Wicks\n')
  // A sound without an icon shows nothing.
  delete doc.tracks[0].image
  assert.equal(assemble('pptx', '# Wicks', doc).markdown, '## Slide 1\n\n## Slide 2 — Wicks\n')
})

test('slides that do not line up with the parts stay whole', () => {
  const r = assemble('pptx', `One\n${SLIDE_BREAK}\nTwo`, { pages: pages(3), texts: [text(1, 'One')] })
  assert.equal(r.markdown, 'One\n\nTwo\n')
})

test('what else is left out comes in warnings', () => {
  const doc = { texts: [], groups: [{ label: 'comment_section', children: [{}] }] }
  assert.deepEqual(assemble('docx', 'A\n', doc, ['left out: a page']).warnings, ['left out: a page', 'left out: 1 comment'])
  assert.deepEqual(assemble('xlsx', 'A\n', null).warnings, [])
})
