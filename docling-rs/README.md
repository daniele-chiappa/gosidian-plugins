# gosidian-docling-rs

A gosidian plugin that turns documents into markdown with
[docling.rs](https://github.com/docling-project/docling.rs), the Rust port
of docling: PDF, Word, Excel, PowerPoint, the older `doc`, `xls` and `ppt`,
RTF, OpenDocument, HTML and images, with the pictures they hold as PNG
files, as `docling.convert` gives them.

It is a second converter beside [docling](../docling/), to choose in a
pipeline, not its replacement. It has the same node, the same settings but
two, and the same output: a pipeline changes converter by changing
`docling.convert` into `docling-rs.convert`. What the docling plugin adds
to docling's markdown is added here the same way: a presentation slide by
slide with its speaker notes, the text inside a picture of a page right
under it, the headings past markdown's sixth level.

Why a second one: the image is about 1.3 GB unpacked against docling's 3.5
GB (0.9 GB and 1.6 GB to download), with no torch and no LibreOffice, and
a document takes a fraction of the time. On our benchmark of 30 pages and
14 office documents (manuals and procedures: text PDFs, scans, Word, Excel
and slides) the whole run took 57 s against 325 s, at most 1.3 GB of
memory (1.9 GB with OCR), and read:

| | docling-rs (docling.rs 2.117.3) | docling 0.5.9 (docling 2.150) |
|---|---|---|
| text PDFs: text / tables | 0.96 / 0.83 | 0.97 / 0.88 |
| scans, with OCR: text | 0.94 | 0.91 |
| Word read as a file: text / headings / tables | 0.98 / 0.81 / 0.98 | 0.99 / 0.81 / 0.99 |
| old `.doc` read as a file: headings / pictures found | 0.90 / 1.00 | 0.74 / 0.83 |
| slides: speaker notes | 1.00 | 1.00 |
| Excel: cells | 0.94 | 0.94 |

1 is the reference page. The figures are means over few pages, a guide
rather than a guarantee.

## Where docling is still the one to use

- **Word figures with drawings over them** (arrows, callouts, text boxes on
  a picture). The docling plugin sends such a document through PDF, which
  keeps the figure whole (`office: auto`); this plugin has no LibreOffice,
  and reads the document as it is.
- **Metafiles** (EMF, WMF) inside an office document come out without their
  file: the document is converted, the picture is not.

docling.rs is a young project that moves fast; the plugin pins one version
of it, and each new one is measured before the plugin takes it.

## The node

**`docling-rs.convert`**: a document to markdown.

| Setting | | |
|---|---|---|
| `file` | required | the document, a vault path: an attachment or a file of the IN folder |
| `ocr` | `true` | read the text of scanned pages and pictures |
| `pictures` | `true` | give back the pictures as PNG files |
| `max_pages` | | a PDF or a TIFF: convert the first pages only; without it one past `CONVERT_MAX_PAGES` fails, it is not cut |
| `images_scale` | 2.0 | the pictures' scale, 1 = 72 dpi |
| `picture_text` | `true` | the text found inside a picture of a page (pictograms and their labels, a diagram's words) right under it |
| `image_as_pdf` | `false` | a PNG or a JPG: read as the page of a PDF, which keeps more of the columns of a scanned table |
| `slides` | `true` | presentations slide by slide: a section per slide, titled, with its speaker notes; footers and pictures on more than half the slides left out |
| `notes` | `true` | with `slides`: a slide's speaker notes under it |
| `slide_label`, `notes_label` | `Slide`, `Notes` | with `slides`: the words before a slide's number and before its notes |

The docling plugin's `pdf_backend` and `office` are not here: docling.rs
has one PDF reader, which reads a text drawn twice for its shadow once, and
there is no LibreOffice to choose a way through.

Output: `markdown` (a picture is `![caption](fig-N.png)`), `title`,
`pages`, `tables`, `pictures` (`name`, `page`, `caption`), `warnings`,
`engine` (the docling-rs that read it), and from gosidian `files` (`name`,
`path`, `mime`, `markdown`).

**Footnotes and endnotes** of a docx are markdown's: `[^1]` where the text
calls one, `[^e1]` for an endnote, and their text at the end, `[^1]: …`.
docling-rs does not say where a doc or an odt calls its own: they are
called at the end of the text, and `warnings` says so. It does not read
those of an rtf, which `warnings` counts.

**Tracked changes** of a docx, a doc, an odt or an rtf are read as accepted:
the text they add, not the text they delete. An rtf whose changes take more
than a few seconds to read is converted as it is, and `warnings` says so.

**What is left out** comes in `warnings`, a few short lines: the pages of a
PDF or a picture that could not be read, or gave nothing (a blank page does
too), the values of a PDF's form and the speaker notes of a ppt, which
docling-rs does not read, the hidden sheets, slides and text, the comments,
the pictures and drawings that could not become an image file (not a chart
whose numbers are there as a table). Empty, nothing was. What a setting leaves out
is not said (the pages past `max_pages`, the pictures with `pictures:
false`, the lines on more than half the slides), nor headers and footers.

Formats: pdf, docx, docm, dotx, doc, rtf, odt, xlsx, xls, ods, pptx, ppt,
odp, html, png, jpg, tiff. The macros of a docm are neither run nor read:
docling-rs gets a docx without them. A TIFF, a fax or a scan of many pages,
goes to docling-rs as a PDF of its pages: alone it reads the first.
`max_pages` and `CONVERT_MAX_PAGES` count them as a PDF's.

## How it works

The image holds the `docling-rs` binary and its models (layout,
TableFormer, PP-OCR), copied from docling.rs's own image at a pinned
version and digest. For each document the plugin runs one `docling-rs`
process, which writes docling's JSON, a `DoclingDocument`; the plugin loads
it with docling-core and writes the markdown from it. The process ends with
the document: its memory goes back, and a document that breaks the reader
breaks nothing else. Nothing is fetched at run time but the document, from
gosidian.

## In the browser, before the upload

The image also serves a page that converts a document inside the reader's
browser, with docling.rs compiled to WebAssembly (the npm package
`docling.rs-wasm`, at the version of the image's own engine). gosidian
frames it out of sight when somebody makes a note from a document: the file
goes from gosidian's window to the page's, a worker converts it, and the
markdown and the pictures go back to the window, which uploads them when the
reader creates the note. The document never comes to the plugin. It needs
gosidian 2.199.0 or later, whose bridge `convert/1` it speaks, and it is
off until `CONVERT_PUBLIC_URL` says where the browsers reach the plugin:

```yaml
    environment:
      CONVERT_PUBLIC_URL: https://docling-rs.example.com
      CONVERT_FRAME_ANCESTORS: https://vault.example.com
```

Turning it on, or changing its address, changes the manifest: accept it
again in gosidian. `/browser/` answers without the bearer token, as any
page a browser loads; it is made of the page's own files and nothing else.
Everything else keeps asking for the token.

It takes `docx`, `xlsx`, `pptx` and PDFs that hold text. The models stay on
the server, and what they do stays with them:

- **Office documents** come out as `docling-rs.convert` gives them, a docx's
  footnotes too, but for the charts and metafiles, which have no picture in
  the browser: the page counts what is missing.
- **A PDF** gives its text and nothing else: no heading, table or picture.
- **A scan** is refused, and a PDF with some scanned pages says which: the
  reader is sent to the server's conversion.

What else the markdown leaves out goes to the window in `warnings`, in the
words of the server's: the hidden sheets, slides and text, the comments, the
values of a PDF's form, a page the PDF names but does not hold. gosidian
shows them before the note is made; one too old for them ignores them. A
document whose text is over 1 MiB, more than a note takes, has none but for
a presentation, a PDF and a docx with footnotes.

On 67 office documents of docling.rs's own tests and of ours the words were
the server's (median F1 1.00); on 28 text PDFs too (0.99), without their
structure. The module is 18 MB, 3.7 MB on the way with brotli, loaded with
the first document and kept by the browser; most documents take less than
half a second, 1,900 pages of PDF about half a minute, and up to 700 MB of
memory for the largest we tried (a Word file of 59 MB).

## Running it

```yaml
services:
  docling-rs:
    image: ghcr.io/daniele-chiappa/gosidian-docling-rs:0.4.0
    environment:
      GOSIDIAN_PLUGIN_TOKEN: ${DOCLING_RS_TOKEN}
    read_only: true
    tmpfs: ["/tmp:size=2g"]
    mem_limit: 4g
```

and in gosidian's `config.toml`:

```toml
[[pipelines.plugins]]
name = "docling-rs"
url = "http://docling-rs:8000/mcp"
token_secret = "docling-rs-token"
timeout = "30m"
```

| Variable | Default | |
|---|---|---|
| `GOSIDIAN_PLUGIN_TOKEN` | none | the bearer token gosidian sends |
| `CONVERT_MAX_BYTES` | 20 MiB | the largest document sent in base64 |
| `CONVERT_MAX_REF_BYTES` | 512 MiB | the largest document fetched by reference |
| `CONVERT_MAX_PAGES` | 200 | the most pages of a PDF converted: a longer one fails, unless `max_pages` asks for its first ones |
| `CONVERT_WORKERS` | 1 | conversions at once |
| `CONVERT_TIMEOUT` | 900 | seconds docling-rs may take on a document |
| `CONVERT_PUBLIC_URL` | none | the address the browsers reach the plugin at: turns the page of the browser's conversion on |
| `CONVERT_ALT_URLS` | none | other addresses of it, comma-separated, at most 4: gosidian takes the one of the host it is opened on |
| `CONVERT_FRAME_ANCESTORS` | none | gosidian's origins, comma-separated, the only pages that may frame it; required with `CONVERT_PUBLIC_URL` |
| `CONVERT_BROWSER_MAX_BYTES` | 50 MiB | the largest document the browser converts |
| `CONVERT_BROWSER_TIMEOUT` | 120 | seconds the browser may take on a document |
| `PORT` | 8000 | |

docling-rs reads its own variables too (its README lists them): the image
sets the models' folder and the fonts.

## Tests

`sh scripts/test.sh` runs `test_browser.py`, the page's
`browser/*.test.js` in Node, and `test_convert.py` and `test_gaps.py` in
`python:3.12-slim` with the server's packages: a stand-in made by the tests
answers as docling-rs does, with documents built with docling-core, so they
need neither the binary nor the models.

## Licenses

The plugin is MIT. What its image holds, docling.rs and its models among
them, is in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
