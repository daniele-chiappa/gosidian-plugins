// node --test browser/gaps.test.js (scripts/test.sh runs it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { deflateSync } from 'node:zlib'
import { bounded, leftOut, pdfGaps, pdfLeftOut } from './gaps.js'

const latin = (s) => Uint8Array.from(Buffer.from(s, 'latin1'))
const object = (n, body) => `${n} 0 obj\n${body}\nendobj\n`
// A PDF of objects by their numbers, without the table a reader would want;
// those of packed go in a stream of objects, as most programs do.
function pdf(objects, packed = null) {
  let out = '%PDF-1.7\n' + object(1, '<</Type /Catalog /Pages 2 0 R>>') + Object.entries(objects).map(([n, b]) => object(n, b)).join('')
  if (packed) {
    let at = 0
    const head = Object.entries(packed).map(([n, b]) => [`${n} ${at}`, (at += b.length + 1)][0]).join(' ') + ' '
    const data = deflateSync(latin(head + Object.values(packed).join(' '))).toString('latin1')
    out += object(900, `<</Type /ObjStm /First ${head.length} /Filter /FlateDecode /Length ${data.length}>>\nstream\n${data}\nendstream`)
  }
  return out + 'trailer\n<</Root 1 0 R>>\n%%EOF'
}
const PAGE = '<</Type /Page /Parent 2 0 R>>'
const found = (s) => pdfGaps(latin(s))

test('a page of a PDF that is none', async () => {
  const tree = '<</Type /Pages /Kids [3 0 R 4 0 R 5 0 R 6 0 R]>>'
  assert.deepEqual(await found(pdf({ 2: tree, 3: PAGE, 4: PAGE, 5: PAGE, 6: PAGE })), { pages: 4, lost: [], filled: [] })
  assert.deepEqual((await found(pdf({ 2: tree, 3: PAGE, 5: '<</Type /Catalog>>', 6: PAGE }))).lost, [2, 3])
  // A tree that goes round, and what is no PDF.
  assert.deepEqual(await found(pdf({ 2: '<</Type /Pages /Kids [3 0 R 2 0 R]>>', 3: PAGE })), { pages: 1, lost: [], filled: [] })
  for (const s of ['', 'not a PDF', '/Root 1 0 R 1 0 obj <</Pages 2 0 R>> 2 0 obj ((((']) assert.deepEqual(await found(s), { pages: 0, lost: [], filled: [] })
})

test('the objects packed in a stream, and one saved again', async () => {
  const s = pdf({}, { 2: '<</Type/Pages/Kids[3 0 R 6 0 R]>>', 3: '<</Type/Pages/Kids[4 0 R 5 0 R]>>', 4: PAGE, 5: 'null', 6: PAGE })
  assert.deepEqual(await found(s), { pages: 3, lost: [2], filled: [] })
  assert.deepEqual((await found(s + '\n' + object(5, PAGE))).lost, [])
})

test('the values of a form', async () => {
  const fields = ['/FT /Tx /V (Marigold \\(M\\) Qu\\351nce)', '/FT /Tx /V <FEFF0041>', '/FT /Ch /V [(red) (blue)]', '/FT /Btn /V /Yes', '/Parent 30 0 R', '/Parent 30 0 R',
    '/FT /Tx /V ( )', '/FT /Btn /V /Off', '/FT /Btn /Ff 65536 /V /Yes', '/FT /Tx /F 2 /V (hidden)', '/FT /Sig /V 2 0 R']
  const s = pdf({
    2: '<</Type /Pages /Kids [3 0 R]>>', 3: `<</Type /Page /Annots [${fields.map((_, i) => `${10 + i} 0 R`).join(' ')}]>>`,
    ...Object.fromEntries(fields.map((f, i) => [10 + i, `<</Subtype /Widget ${f}>>`])), 30: '<</FT /Tx /V (9 Larkspur Lane)>>',
  })
  assert.deepEqual((await found(s)).filled, ['Marigold (M) Qu\xe9nce', 'A', 'red blue', null, '9 Larkspur Lane'])
})

test('what is said of a PDF, whose pages have their own numbers again', () => {
  const doc = { pages: { 1: { page_no: 1 }, 2: { page_no: 2 } }, texts: [{ text: 'One', prov: [{ page_no: 1 }] }, { text: 'Marigold  Quince', prov: [{ page_no: 2 }] }] }
  assert.deepEqual(pdfLeftOut(doc, { pages: 3, lost: [2], filled: ['Marigold Quince'] }), ['left out: page 2, which could not be read'])
  assert.deepEqual([Object.keys(doc.pages), doc.texts[1].prov[0].page_no], [['1', '3'], 3])
  assert.deepEqual(pdfLeftOut(doc, { pages: 2, lost: [], filled: ['Marigold Quince', null] }), ['left out: the values of 2 form fields, which docling-rs does not read in a pdf'])
  assert.deepEqual(pdfLeftOut(doc, { pages: 2, lost: [], filled: ['Larkspur'] }), ['left out: the value of a form field, which docling-rs does not read in a pdf'])
})

test('the hidden sheets, and the comments', () => {
  const sheet = (name, content_layer = 'invisible', children = [{}]) => ({ label: 'sheet', name: `sheet: ${name}`, content_layer, children })
  const groups = [sheet('Prices', 'body'), sheet('Costs'), sheet('A'.repeat(40)), sheet('Empty', 'invisible', []), { label: 'comment_section', children: [{}, {}] }]
  assert.deepEqual(leftOut({ groups }), [`left out: 2 hidden sheets (Costs, ${'A'.repeat(29)}…)`, 'left out: 2 comments'])
  assert.deepEqual(leftOut({ groups: ['a', 'b', 'c', 'd', 'e'].map((n) => sheet(n)) }), ['left out: 5 hidden sheets (a, b, c, d and 1 more)'])
})

test('the hidden slides and text', () => {
  const on = (page_no, content_layer, text = 'x') => ({ text, content_layer, prov: [{ page_no }] })
  assert.deepEqual(leftOut({ texts: [on(1, 'body'), on(1, 'invisible'), on(2, 'invisible'), on(3, 'invisible'), on(5, 'invisible')] }),
    ['left out: 3 hidden slides (2-3, 5)', 'left out: 1 hidden text'])
  assert.deepEqual(leftOut({ texts: [{ text: 'x', content_layer: 'invisible' }, { text: ' ', content_layer: 'invisible' }] }), ['left out: 1 hidden text'])
  assert.deepEqual(leftOut({ texts: [on(1, 'body')] }), [])
})

test('few lines, and short', () => {
  assert.equal(bounded(['x'.repeat(300)])[0].length, 200)
  const many = bounded(Array(12).fill('a'))
  assert.deepEqual([many.length, many.at(-1)], [10, 'and 3 more'])
})

test('small files made to keep the reader busy', async () => {
  const none = { pages: 0, lost: [], filled: [] }
  const tree = (kids, more) => pdf({ 2: `<</Type /Pages /Kids ${kids}>>`, ...more })
  const many = Array.from({ length: 3000 }, (_, i) => 10 + i)
  for (const s of [
    ...['1 0 obj (/ObjStm \\a\n', '1 0 obj [ /ObjStm ', '1 0 obj%/ObjStm ', '/Root 1 0 R ', '/Root 1 0 X '].map((each) => each.repeat(50_000)),
    '1 0 obj <</Type /ObjStm /First 4 /Filter /FlateDecode>>stream\n'.repeat(2000) + '\x78\x01' + '\0\0\0\xff\xff'.repeat(400_000),
    tree(`[${many.map((n) => `${n} 0 R`).join(' ')}]`) + many.map((n) => `${n} 0 obj%`).join('') + '\n' + '1 '.repeat(500_000),
    tree('3 0 R', { 3: `[<</Kids 3 0 R>> ${'1 '.repeat(50_000)}]` }),
    tree('3 0 R', { 3: '[<</Kids 3 0 R>>]' }),
    tree(`[${'<</Type /Page /Annots 4 0 R>> '.repeat(5000)}]`, { 4: `[${'<</Subtype /Widget /FT /Tx /V 6 0 R>> '.repeat(5000)}]`, 6: `(${'x'.repeat(1_000_000)})` }),
  ]) {
    const before = performance.now()
    assert.deepEqual(await pdfGaps(latin(s), 500), none, s.slice(0, 40))
    assert.ok(performance.now() - before < 5000, s.slice(0, 40))
  }
})

test('a string longer than an object is no page, and a long value is cut', async () => {
  const kids = { 2: '<</Type /Pages /Kids [3 0 R 4 0 R]>>', 3: PAGE, 4: `<</Type /Page /X (${'x'.repeat(2 << 20)})>>` }
  assert.deepEqual(await found(pdf(kids)), { pages: 2, lost: [2], filled: [] })
  const form = { 2: '<</Type /Pages /Kids [3 0 R]>>', 3: '<</Type /Page /Annots [4 0 R]>>', 4: `<</Subtype /Widget /FT /Tx /V (${'rose '.repeat(9000)})>>` }
  assert.deepEqual((await found(pdf(form))).filled, ['rose '.repeat(200)])
})
