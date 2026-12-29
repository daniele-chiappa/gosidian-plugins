# Changelog: gosidian-docling-rs

The changes of the `docling-rs` plugin, newest first. A tag
`docling-rs/vX.Y.Z` publishes
`ghcr.io/daniele-chiappa/gosidian-docling-rs:X.Y.Z`, and its release notes
are its section here.

## [0.4.0] — 2026-12-29

The manifest changes: accept it again (`gosidian plugin show docling-rs`, then
`gosidian plugin accept docling-rs <sha>`).

### Added
- **`warnings` in the result: what the markdown leaves out**, in a few short
  lines: the pages of a PDF or a picture that could not be read, or gave
  nothing, the hidden sheets, slides and text, the comments, the pictures
  and drawings that could not become an image file. They were left out
  without a word. Empty, nothing was. The manifest's description of the
  output has it. So are three things docling-rs passes over: the values of
  a PDF's form, the speaker notes of a ppt, and a page the PDF names but
  does not hold. The pages after such a one keep their numbers, which were
  one less in `pictures`.
- **`warnings` from the page that converts in the browser**, with the same
  words, for gosidian to show before the note is made. A gosidian without a
  place for them ignores them.
- **The footnotes and endnotes of a Word document**, as markdown's: `[^1]`
  where the text calls one, `[^e1]` for an endnote, and their text at the
  end. They were lost without a word. In the browser too. A doc's
  and an odt's come at the end of the text, because docling-rs does not say
  where they are called; an rtf's it does not read, and `warnings` counts
  them.
- **TIFF** (`tif`, `tiff`), every page of it: a fax, a scan of many pages.
  docling-rs reads the first one alone, so it is given a PDF of them.
- **docm and dotx**, a Word document with macros and a template: read as
  the docx they hold. The macros are neither run nor read: docling-rs is
  given the document without them, under a docx's name too.
- **`image_as_pdf`**, a setting of `convert`, off by default: a PNG or a JPG
  goes to docling-rs as the page of a PDF. From a picture it often reads
  the first column of a scanned table alone; from the same picture in a PDF,
  all of them. On 24 invented invoices the words found go from 55% to 89%,
  in half the time.

### Changed
- **A PDF of more than `CONVERT_MAX_PAGES` pages (200) fails**, as in the
  docling plugin, and says what to do: it was cut at the limit without a
  word. `max_pages` still converts the first ones, and one above the limit
  counts as not given.
- **Tracked changes read as accepted**, as in the docling plugin: what a doc
  or an rtf had deleted was in its markdown, next to what replaced it. A
  docx no longer leaves an empty row where one was deleted, and an odt was
  read so already. An rtf called .doc is read as the rtf it is. In the
  browser too, for a docx.

## [0.3.0] — 2026-12-28

docling.rs 2.117.3 in place of 2.89.1, on the server and in the browser.
The models are the same files, the settings the same, and the manifest too
but for the versions: any gosidian that took 0.2.0 takes it.

### Changed
- **docling.rs** 2.89.1 → 2.117.3. Of the 41 pages and
  documents of our benchmark 37 come out the same to the letter, and no
  score is lower; of 380 documents of docling.rs's own tests 358 are the
  same, and of the others nearly all are better:
  - tables of figures that a PDF gave as loose text are tables, its links
    are links, and Chinese, Japanese and Korean fonts that name Adobe's
    encodings are read;
  - the hidden text of a `.doc` stays out;
  - a SmartArt without its cached drawing, and the formulas of an `.odt`,
    give their text.
  - an amount of a spreadsheet comes with its format, `1,250.50 €` where it
    was `1250.5`, with the comma for thousands and the point for decimals.

  Time and memory are the same.
- **docling.rs-wasm** 2.89.1 → 2.117.3, the same version. The module is 18
  MB, 3.7 MB on the way with brotli (16 and 3.3 before). A PDF still gives
  its text alone.

### Fixed
- **A ppt and an odp keep their text**: read slide by slide, the default,
  they came back empty without a word, because the engine gives them no
  slides to go by. Their text and notes now come one after the other,
  without a section per slide.
- **An Office document under another kind's name is read**: a workbook
  named `.docx` came back empty without a word.
- **A document whose name is as long as a file's can be is converted**: the
  engine failed on the name.
- **An error says the reason alone**: the engine's came after a temporary
  folder and its progress, and a document the system stopped for the memory
  it took said only «exit -9».
- **A conversion stops when who asked for it goes away**, a run canceled
  or a node whose time is over: it went on to the last page, and the
  documents after it waited for nobody.
- The notice of Adobe's tables for Chinese, Japanese and Korean fonts,
  which docling.rs has compiled in, is in the image
  (`/licenses/adobe-cid-resources.txt`): earlier images left it out.

### Security
- docling.rs reads spreadsheets with **calamine** 0.39 (RUSTSEC-2026-0628:
  a crafted `.xls`, `.xlsb` or `.ods`), and limits what a crafted PDF,
  Office file or EPUB can make it hold in memory.

## [0.2.0] — 2026-12-27

A document converted in the browser, for gosidian 2.199.0 or later. Without
`CONVERT_PUBLIC_URL` nothing changes: the manifest is the same but for the
version, and any gosidian that took 0.1.6 takes it.

### Added
- **A page that converts a document in the browser, before the upload**
  ([README](README.md#in-the-browser-before-the-upload)): docling.rs-wasm
  2.89.1, the version of the image's engine, checked against its hash, in a
  worker with a limit on size and time. PDFs with text (their text only),
  docx, xlsx and pptx; a scan is sent to the server's conversion. Off until
  `CONVERT_PUBLIC_URL` and `CONVERT_FRAME_ANCESTORS` are set, and then the
  manifest has an app of the bridge `convert/1`, which a gosidian before
  2.199.0 refuses: update gosidian first. The image grows by about 14 MB to
  download.

## [0.1.6] — 2026-12-18

The image built again with Debian's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **shadow** 1:4.17.4-2+deb13u1 → 1:4.17.5-0+deb13u1, in `passwd` and
  `login.defs` (CVE-2026-150246, DSA-6714-1, high): a privileged
  process passing an attacker's text to `usermod` could let a local
  user overwrite the password file; nothing in the image runs
  `usermod`.

## [0.1.5] — 2026-12-13

The image built again from its base, with Debian's security fixes;
nothing changes in the code or for gosidian. The manifest is the same
but for the version.

### Security
- **glibc** 2.41-12+deb13u5 → 2.41-12+deb13u6 (CVE-2026-100290, high):
  the Dockerfile runs `apt-get upgrade`, since `python:3.12-slim` lags
  Debian's security updates.
- Debian has no fix yet for its **sqlite3** (CVE-2026-119373,
  CVE-2026-119374 and CVE-2026-119379): a release will take it when it
  comes.

## [0.1.4] — 2026-12-07

docling-core 2.107.1 and pip 26.3; the markdown changes only in a few
spaces. The manifest is the same but for the version.

### Changed
- **docling-core** 2.104.0 → 2.107.1, with doclang 0.9.0, the same as in
  the docling plugin: the plugin reads the JSON of docling.rs with it and
  writes the markdown from it. It joins the runs of a paragraph as the
  document has them: a punctuation mark with the bold word before it
  (`**word** ,` → `**word**,`), a superscript with its word (`m/s2`), and,
  where the document has no space, a bold letter with the word before it;
  a bold text or a link no longer ends with a space inside its markers.
  On our benchmark 2 documents of 41 change, two docx, in these spaces
  alone; the pages and all the pictures come out the same, byte for byte.
- **pip** 26.2.1 → 26.3, which the image has from Python; the plugin
  installs nothing once built.

## [0.1.3] — 2026-12-01

### Changed
- **docling.rs 2.89.1** (from 2.82.1). An old `.doc` keeps the pictures
  anchored in its table cells, such as an icon beside its label: on our
  benchmark the pictures found on `.doc` pages go from 0.40 to 1.00 (the
  docling plugin, through LibreOffice: 0.83), and the whole benchmark gives
  908 pictures instead of 338. The engine also reads more of some PDFs
  (fonts without widths, overprinted text, a hyphen that ends a line), of
  docx (rows inside content controls, nested tables, equations) and of
  xlsx (pictures of `IMAGE()`). On the benchmark 10 documents of 44
  change, one table more is found in a docx, and every other score stays
  where it was. The manifest is the same but for the version.
- **Adobe's notices**: docling.rs now compiles in the Adobe Glyph List and
  tables derived from Adobe's font files, with which it reads the glyph
  names of PDF fonts. Their notice is in the image, in
  `/licenses/adobe-glyph-list.txt`, and named in `THIRD_PARTY_NOTICES.md`.

### Known limits
- The limit of 0.1.0 on old `.doc` files (fewer pictures than through
  LibreOffice) is gone. A metafile (EMF, WMF) still comes out without its
  file, and a Word figure with drawings over it is still not sent through
  PDF: the docling plugin is the one for those.

## [0.1.2] — 2026-11-30

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **Debian's security updates**, which the image takes when it is built
  again: glibc 2.41-12+deb13u5 (CVE-2026-19499 and CVE-2026-5435, high,
  and twelve more), and the updates of libzstd and shadow.
- **opentelemetry-api** 1.45.1 → 1.45.2
  ([GHSA-mf5v-w3w3-f6cg](https://github.com/advisories/GHSA-mf5v-w3w3-f6cg),
  medium), which mcp brings: parsing a long `traceparent` took quadratic
  time, and mcp's server reads one from the `_meta` of every request.

## [0.1.1] — 2026-11-16

### Changed
- **docling.rs 2.82.1** (from 2.80.1). A figure drawn in pieces at the top
  of a PDF page keeps its place in the reading order, and the bullets and
  marks of the Symbol and ZapfDingbats fonts come out as their characters
  (`·`, `→`, `✓`) instead of being dropped or read as private-use codes or
  digits. On our benchmark two documents of 44 change and no figure of the
  table in the README moves.

## [0.1.0] — 2026-11-16

The first version: [docling.rs](https://github.com/docling-project/docling.rs)
2.80.1, the Rust port of docling, as a second converter beside the docling
plugin.

### Added
- **`docling-rs.convert`**: a document (pdf, docx, doc, rtf, odt, xlsx,
  xls, ods, pptx, ppt, odp, html, png, jpg) to markdown, its pictures as
  PNG files. The settings and the output are those of `docling.convert`,
  without `pdf_backend` and `office`, with `engine` in the output: a
  pipeline changes converter by changing the plugin's name.
- What the docling plugin adds to docling's markdown, added the same way
  on docling.rs's document: a presentation slide by slide with its speaker
  notes, the text inside a picture of a page under it (`picture_text`),
  the headings past the sixth level.
- The image: the `docling-rs` binary and its layout, table and OCR models
  from docling.rs's image, by version and digest; Python with docling-core
  for the markdown. About 1.2 GB, no torch, no LibreOffice.

### Known limits
- An old `.doc` gives fewer of its pictures than through LibreOffice, a
  Word figure with drawings over it is not sent through PDF, and a
  metafile (EMF, WMF) comes out without its file: the docling plugin is
  the one for those.
