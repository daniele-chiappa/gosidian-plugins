// node --test browser/notes.test.js (scripts/test.sh runs it).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { deflateRawSync, crc32 } from 'node:zlib'
import { assemble } from './convert.js'
import { markNotes, placeNotes, takeNotes, unmarked } from './notes.js'

const m = (label) => String.fromCharCode(0xe000, 0xe001) + label + String.fromCharCode(0xe002)

// A zip as Word writes it: packed, its sizes after the data.
function pack(parts) {
  const out = []
  const directory = []
  let at = 0
  for (const [name, text] of Object.entries(parts)) {
    const plain = Buffer.from(text)
    const data = deflateRawSync(plain)
    const head = Buffer.alloc(30)
    head.writeUInt32LE(0x04034b50, 0)
    head.writeUInt16LE(8, 6)
    head.writeUInt16LE(8, 8)
    head.writeUInt16LE(name.length, 26)
    const tail = Buffer.alloc(16)
    tail.writeUInt32LE(0x08074b50, 0)
    const line = Buffer.alloc(46)
    line.writeUInt32LE(0x02014b50, 0)
    line.writeUInt16LE(8, 8)
    line.writeUInt16LE(8, 10)
    line.writeUInt16LE(name.length, 28)
    line.writeUInt32LE(at, 42)
    for (const [b, o] of [[tail, 4], [line, 16]]) {
      b.writeUInt32LE(crc32(plain), o)
      b.writeUInt32LE(data.length, o + 4)
      b.writeUInt32LE(plain.length, o + 8)
    }
    out.push(head, Buffer.from(name), data, tail)
    at += 46 + name.length + data.length
    directory.push(line, Buffer.from(name))
  }
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(Object.keys(parts).length, 10)
  end.writeUInt32LE(at, 16)
  return new Uint8Array(Buffer.concat([...out, ...directory, end]))
}

// The parts of a zip written with nothing packed, by Node's own reading of
// each header.
function parts(bytes) {
  const b = Buffer.from(bytes)
  const out = {}
  for (let at = 0; b.readUInt32LE(at) === 0x04034b50; ) {
    const [size, name] = [b.readUInt32LE(at + 18), b.readUInt16LE(at + 26)]
    const data = b.subarray(at + 30 + name, at + 30 + name + size)
    if (b.readUInt16LE(at + 8) === 0) assert.equal(crc32(data), b.readUInt32LE(at + 14))
    out[b.toString('utf8', at + 30, at + 30 + name)] = data
    at += 30 + name + size
  }
  return out
}

const run = (t, style = '') => `<w:r>${style && `<w:rPr>${style}</w:rPr>`}<w:t>${t}</w:t></w:r>`
const call = (id, kind = 'footnote', more = '', after = '') =>
  `<w:r w:rsidR="1"><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:${kind}Reference${more} w:id="${id}"/>${after}</w:r>`
const note = (id, ps, kind = 'footnote') => `<w:${kind} w:id="${id}">${ps.map((p) => `<w:p><w:pPr><w:pStyle w:val="N"/></w:pPr>${run(p)}</w:p>`).join('')}</w:${kind}>`
const LINE = '<w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote>'

const HEDGE = {
  'word/document.xml':
    '<w:p>' + run('Hedge', '<w:b/>') + call(3) + run(' is cut.') + call(2) + '<w:del w:id="9">' + call(4) + '</w:del></w:p><w:p>' + run('Feed it.') +
    call(2, 'endnote', ' w:customMarkFollows="1"', '<w:t>*</w:t>') + '</w:p>',
  'word/footnotes.xml': '<w:footnotes>' + LINE + note(2, ['Not in a frost.']) + note(3, ['Any hedge.', 'Of 2 years.']) + note(4, ['Deleted.']) + '</w:footnotes>',
  'word/endnotes.xml': '<w:endnotes>' + note(2, ['With compost.'], 'endnote') + '</w:endnotes>',
  'word/styles.xml': '<w:styles/>',
}

test('the notes of a docx are marked where the text calls them', async () => {
  const got = parts(await markNotes(pack(HEDGE)))
  const text = (name) => got[name].toString().replace(/<[^>]+>/g, '')
  assert.equal(text('word/document.xml'), `Hedge${m('1')} is cut.${m('2')}Feed it.${m('e1')}`)
  assert.ok(got['word/document.xml'].toString().includes(`<w:r w:rsidR="1"><w:rPr><w:b/></w:rPr><w:t>${m('1')}</w:t></w:r>`))
  assert.equal(text('word/footnotes.xml'), `${m('2')}Not in a frost.${m('1')}Any hedge.${m('1')}Of 2 years.`)
  assert.equal(text('word/endnotes.xml'), `${m('e1')}With compost.`)
  assert.deepEqual(got['word/styles.xml'], deflateRawSync('<w:styles/>'))
})

test('any other document is converted as it is', async () => {
  assert.equal(await markNotes(pack({ 'word/document.xml': '<w:p/>', 'word/styles.xml': '' })), null)
  assert.equal(await markNotes(pack({ ...HEDGE, 'word/document.xml': '<w:p/>' })), null)
  assert.equal(await markNotes(new Uint8Array(10)), null)
  assert.equal(await markNotes(pack(HEDGE).subarray(0, 300)), null)
})

const far = (text, more = {}) => ({ self_ref: `#/texts/${text}`, label: 'footnote', content_layer: 'furniture', text, ...more })

test('the notes go back to their marks as footnotes', () => {
  const link = { parent: { $ref: '#/groups/0' } }
  const doc = {
    groups: [{ self_ref: '#/groups/0', label: 'inline' }],
    texts: [
      far(`${m('1')}1. A_b <c> ${m('1')}# And more`),
      far(`${m('2')}See `, link), far('the guide', { ...link, hyperlink: 'https://example.com/a(b)' }), far(' too.', link),
      { ...far('of a page'), content_layer: 'body' }, far('No mark'),
    ],
  }
  const md = `# Hedge ${m('1')}\n\nCut ${m('2')} it.${m('3')}\n\n| a${m('1')} | ${m('1')} |\n`
  assert.equal(
    placeNotes(md, takeNotes(doc)),
    '# Hedge[^1]\n\nCut[^2] it.\n\n| a[^1] | [^1] |\n\n[^3]\n\n[^1]: 1\\. A\\_b &lt;c&gt;\n\n    \\# And more\n\n' +
      '[^2]: See [the guide](https://example.com/a%28b%29) too.\n\n[^3]: No mark\n',
  )
  const r = assemble('docx', md, doc)
  assert.equal(r.title, 'Hedge')
  assert.match(r.markdown, /^# Hedge\[\^1\]\n/)
  assert.equal(placeNotes('Cut it.\n', takeNotes({})), 'Cut it.\n')
  assert.equal(unmarked(undefined), '')
})
