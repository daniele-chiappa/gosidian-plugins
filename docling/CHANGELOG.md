# Changelog: gosidian-docling

The changes of the `docling` plugin, newest first. A tag
`docling/vX.Y.Z` publishes `ghcr.io/daniele-chiappa/gosidian-docling:X.Y.Z`,
and its release notes are its section here.

## [0.6.0] — 2026-12-29

The manifest changes: accept it again (`gosidian plugin show docling`, then
`gosidian plugin accept docling <sha>`).

### Added
- **`warnings` in the result: what the markdown leaves out**, in a few short
  lines: the pages of a PDF or a picture that could not be read, or gave
  nothing, the hidden sheets, slides and text, the comments, the pictures
  and drawings that could not become an image file. They were left out
  without a word. Empty, nothing was. The manifest's description of the
  output has it.
- **The footnotes and endnotes of a Word document**, as markdown's: `[^1]`
  where the text calls one, `[^e1]` for an endnote, and their text at the
  end. They were lost without a word. A doc, an odt or an rtf read native has
  them too.
- **TIFF** (`tif`, `tiff`), every page of it: a fax, a scan of many pages.
  One of 32 bits a sample, from a microscope or a photo program, is brought
  to 8 first, or docling would read it black.
- **docm and dotx**, a Word document with macros and a template: read as
  the docx they hold, and so under a docx's name, where they failed. The
  macros are neither run nor read.

### Changed
- LibreOffice 26.8.4 from trixie-backports (was 26.8.3), with the
  libexttextcat of the backports.

### Security
- **filelock** 4.2.4 → 4.3.3, which torch and huggingface-hub bring: thirty
  advisories, medium and low
  ([GHSA-c7vg-7rqj-fjhq](https://github.com/advisories/GHSA-c7vg-7rqj-fjhq)
  among them), on locks in a folder another local user can write. The image
  has one user and its models inside.

## [0.5.14] — 2026-12-28

The manifest is the same but for the version.

### Fixed
- **A document that does not open says why**: one that asks for a password,
  one damaged or cut short and one that is not what its name says gave
  docling's «could not load document with hash …», or the LibreOffice
  command it had run.
- **`max_pages` converts the first pages**, sheets or slides: a document
  with more failed. Without it, one past `DOCLING_MAX_PAGES` still fails,
  and says what to do.
- **A PDF form comes with what was filled in**: docling reads the pages
  without their fields, and the values were lost without a word. They come
  where the page shows them; a PDF without values goes to docling as it is.
- **A PDF page too large to be drawn fails alone**, with its size and what
  to do: one of 5 x 5 m took the memory of the container, and every
  document in flight with it. The limit is docling's own on a photo, 89
  million pixels: at `images_scale` 2 a square of 1.7 m.
- **A Word document with tracked changes is read as if they were
  accepted**: a text moved to another place was lost without a word, a
  deleted row or paragraph mark stayed, and through PDF what was deleted
  came back beside what took its place. Only `office: pdf` on a doc, an
  odt or an rtf still prints them. A document without changes is not
  touched.
- **A damaged doc, xls or ppt fails**: LibreOffice read one cut short, or
  one that was no document at all, as plain text, and pages of its bytes
  came back as the markdown.
- **A web page saved as a doc is read**, as many programs export to Word:
  plain HTML failed, and the «single file web page» (MHTML, a doc's or an
  xls's) came back as the raw text of a mail.
- **A document LibreOffice reads may have a name as long as a file's can
  be**: its copy's was one byte too long, and it failed.
- **A conversion stops when who asked for it goes away**, a run canceled
  or a node whose time is over: a long PDF went on to its last page,
  minutes later, and the documents after it waited for nobody. With
  `DOCLING_WORKERS` over 1 the document at work still ends by itself; one
  that waits, and LibreOffice, stop.
- **A workbook whose formulas have no values is counted first**, by
  LibreOffice: one a program wrote and no spreadsheet opened since came
  with its totals empty, without a word. Any other goes to docling as it
  is.

## [0.5.13] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **LibreOffice past `DOCLING_OFFICE_TIMEOUT` is stopped whole**: its
  `soffice.bin` went on with the document, with its memory, after the call
  had failed.
- **At most four converters stay in memory**: each value of `images_scale`
  ever asked kept docling's models loaded once more, 460 MiB each.

## [0.5.12] — 2026-12-22

transformers past its advisory; nothing changes for gosidian. The manifest
is the same but for the version.

### Security
- **transformers** 5.23.0 → 5.25.0
  ([GHSA-p9cj-vqc4-6qf6](https://github.com/advisories/GHSA-p9cj-vqc4-6qf6),
  high): its `transformers serve` command let any client load a model of
  its choice. The plugin never runs that command.

### Changed
- What transformers 5.25.0 asks for: **huggingface-hub** 1.33.0 → 2.4.0,
  **docling-ibm-models** 4.0.4 → 4.0.5, the first that takes it, and two
  new packages, **kernels** 0.19.1 and tomlkit 0.15.2. docling stays
  2.150.1, and the models are the same files.
- On gosidian's conversion bench (30 pages and 11 whole documents) the
  markdown and the pictures are 0.5.11's, byte for byte.

## [0.5.11] — 2026-12-18

The image built again with Debian's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **shadow** 1:4.17.4-2+deb13u1 → 1:4.17.5-0+deb13u1, in `passwd` and
  `login.defs` (CVE-2026-150246, DSA-6714-1, high): a privileged
  process passing an attacker's text to `usermod` could let a local
  user overwrite the password file; nothing in the image runs
  `usermod`.

### Changed
- The Dockerfile names **numpy** 2.5.4 and **filelock** 4.2.4 beside
  torch: its index has no date to stop at, and a build without the
  cache took newer ones. The image has 0.5.10's Python packages.

## [0.5.10] — 2026-12-13

The image built again from its base, with Debian's security fixes;
nothing changes in the code or for gosidian. The manifest is the same
but for the version.

### Security
- **libdbus** 1.16.2-2 → 1.16.6-0+deb13u1 (CVE-2026-120749, high) and
  **glibc** 2.41-12+deb13u5 → 2.41-12+deb13u6 (CVE-2026-100290, high):
  the Dockerfile runs `apt-get upgrade`, since `python:3.12-slim` lags
  Debian's security updates.
- Debian has no fix yet for its **sqlite3** (CVE-2026-119373,
  CVE-2026-119374 and CVE-2026-119379): a release will take it when it
  comes.

## [0.5.9] — 2026-12-07

docling 2.150.1: text read from a PDF comes out cleaner, the pages of
manuals in Arabic, Chinese, Korean and Greek closer to their reference,
and Word lists, cross-references and superscripts closer to the document.
The manifest is the same but for the version.

### Changed
- **docling** 2.138.0 → 2.150.1, with docling-core 2.107.1, docling-parse
  7.26.0, pypdfium2 5.15.2 and doclang 0.9.0; the models are the same.
  PyPI is read as it stood on 2026-11-14 at 08:00 UTC, after docling
  2.150.1, and docling-core as it stood on 2026-11-16, for 2.107.1, the
  docling-core of the docling-rs plugin. On gosidian's conversion bench (30
  pages against their reference transcriptions, and the 11 whole documents
  they come from):
  - 9 pages come out the same, byte for byte, 3 change only in spaces or
    quotes, 17 come closer to their reference and one goes further: on
    average text 0.668 → 0.686, words 0.734 → 0.745, tables 0.554 →
    0.574; headings, reading order and the pictures found stay where they
    were;
  - text read from a PDF: a punctuation mark is joined to the word before
    it (`word .` → `word.`), a code with hyphens is one word again
    (`AB - 01` → `AB-01`), typographic quotes and apostrophes come out
    straight (`’` → `'`), and a footnote at the foot of a page is kept
    (text 0.96 → 1.00 on that page);
  - the two pages of an Arabic manual read from its PDF lose most of the
    stray letters between their words: text 0.53 → 0.59 and 0.67 → 0.78,
    tables 0.08 → 0.38 on the first; on the second one picture of ten is
    no longer in its place;
  - a table of contents read from a PDF keeps each entry, its dot leader
    and its page in one cell, where they were split over two columns: on
    the pages of a Chinese and a Greek manual text 0.83 → 1.00 and 0.84 →
    0.87. The one page that does worse is another table of contents,
    whose entries lose the space before their dot leaders: text 0.97 →
    0.94;
  - the words a line of a Korean manual repeated at its end are gone
    (text 0.86 → 0.93); a list bulleted with a Symbol or Wingdings
    character no longer shows its bullet twice (`- - item`); a slide read
    from its PDF loses a repeated run of its text (text 0.36 → 0.42);
  - Word documents read natively: a list the document bullets through an
    override of its numbering is a bulleted list (it was numbered 1, 2,
    3), a cross-reference keeps its text, and runs are joined as the
    document has them: a superscript or a subscript with its word (`m3/s`,
    not `m 3 /s`), a punctuation mark with the bold word before it, and,
    where the document has no space, a bold letter with the word before
    it. The title in a page header no longer ends the markdown. On the
    whole documents text and words stay where they were; on the two docx
    measured whole, one table more is found in one;
  - a presentation's slides and speaker notes and a spreadsheet's cells
    are the same, and so is every picture, pixel for pixel;
  - the bench takes 325 s instead of 335 s: the pages 78 s instead of 88
    s, the whole documents 248 s, as before.
- **setuptools** 84.1.0 → 84.2.1, **pip** 26.2.1 → 26.3, which the image
  has from Python; the plugin installs nothing once built.

### Removed
- `overrides.txt`, and the plugin's own conversion of a picture of 32-bit
  integers to 16 bits before it becomes a PNG: docling allows Pillow 13
  since 2.142 and converts such a picture itself in every reader that
  decodes a document's pictures. The test of a slide with such a picture
  passes as before.

### Known limits
- The check marks a Wingdings font draws in a table's cells, lost before,
  now come out as the font's code: `ü` in a `.doc`, the private-use
  character U+F0FC in a `.docx`, not `✓`.

## [0.5.8] — 2026-11-30

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **Debian's security updates**, which the image takes when it is built
  again: gpgme 1.24.2-3+deb13u1 (CVE-2026-129975, high), krb5
  1.21.3-5+deb13u2 (CVE-2026-107364, high, and seventeen more), glibc
  2.41-12+deb13u5 (CVE-2026-19499 and CVE-2026-5435, high, and twelve
  more), and the updates of nghttp2, freetype, libvisio, libzstd, libeot
  and shadow.
- **opentelemetry-api** 1.45.1 → 1.45.2
  ([GHSA-mf5v-w3w3-f6cg](https://github.com/advisories/GHSA-mf5v-w3w3-f6cg),
  medium), which mcp brings: parsing a long `traceparent` took quadratic
  time, and mcp's server reads one from the `_meta` of every request.

### Changed
- LibreOffice 26.8.3 from trixie-backports (was 26.8.2), and OpenSSL
  3.5.9 from trixie.

### Known limits
- libxml2 keeps its advisories until Debian fixes them in trixie.

## [0.5.7] — 2026-11-16

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **soupsieve** 3.0.2 → 4.0.1
  ([GHSA-mmhr-3c5m-f64f](https://github.com/advisories/GHSA-mmhr-3c5m-f64f),
  high), which beautifulsoup4 brings: a selector with descendant
  combinators took time polynomial in the nesting of the document, and
  docling's HTML backend selects `p:has(...)` on the HTML it converts, so
  a small, deeply nested page kept the plugin's CPU busy. 4.0.1 also
  stops `:has()` from taking quadratic time. In 4.0 the contents of a
  `template` are no longer part of the document for a selector, as in a
  browser.
- **setuptools** 84.0.0 → 84.1.0
  ([GHSA-xmj3-9gf7-h52w](https://github.com/advisories/GHSA-xmj3-9gf7-h52w),
  low), a path escape on Windows while installing a legacy wheel, which
  the plugin does not do once built.

## [0.5.6] — 2026-11-09

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **certifi** 2026.7.22 → 2026.10.23, without the `emSign ECC Root CA - G3`
  of eight intermediate CAs whose keys were compromised
  ([GHSA-6q48-6c7w-9gw2](https://github.com/advisories/GHSA-6q48-6c7w-9gw2)):
  the plugin trusts this bundle when it downloads a document over HTTPS.
- **pip** 25.0.1 → 26.2.1, **setuptools** 78.1.0 → 84.0.0, with the
  `jaraco.context` it carries, and **wheel** 0.45.1 → 0.48.0, which the
  image had from Python and torch. Their advisories are about installing
  packages, which the plugin does not do once built. Python's own copy of
  pip 25.0.1 for new virtual environments (`ensurepip`) is gone: the
  plugin makes none.
- Debian's security fixes the base image did not have yet (zlib), with an
  `apt-get upgrade` in the build.

### Changed
- torch's dependencies as PyTorch's index has them now: filelock 4.2.4,
  which also fixes
  [GHSA-v4x8-3wr5-3wq8](https://github.com/advisories/GHSA-v4x8-3wr5-3wq8),
  fsspec 2026.9.0, networkx 3.7 and numpy 2.5.4.

## [0.5.5] — 2026-10-26

Pillow 13 for its advisories, and docling 2.138.0: Arabic read from a PDF
comes out much better, and the labels of a Word document's text boxes are
kept. The manifest is the same but for the version.

### Security
- **Pillow** 12.3.0 → 13.0.0, for twelve advisories fixed only there: one
  critical ([GHSA-5x8w-8jj5-q52h](https://github.com/advisories/GHSA-5x8w-8jj5-q52h),
  a heap overflow in FlashPix decoding, which the image can read since it
  holds `olefile`), six high (among them
  [GHSA-78g4-xqwv-q3g8](https://github.com/advisories/GHSA-78g4-xqwv-q3g8),
  the bundled OpenJPEG, and decoders that expand a small file into
  unbounded memory) and five medium. The pictures of a document go through
  these decoders. Pillow is not in `requirements.txt` before this release,
  so Dependabot did not report it.
- With it docling-core 2.104.0, docling-parse 7.22.4 and docling-ibm-models
  4.0.4, the first to allow Pillow 13. docling-core also caps the cells of
  a document's tables and escapes the values of HTML attributes; docling-parse
  no longer hangs on some curves and reads images under a JBIG2 mask.
- docling 2.138 itself still declares `pillow<13`: `overrides.txt` lifts
  that bound, and the plugin converts a picture of 32-bit integers to 16
  bits before it becomes a PNG, which Pillow 13 requires and docling 2.142
  does itself. Both go when the plugin takes docling 2.142.

### Changed
- **docling** 2.133.0 → 2.138.0, with docling-core 2.101.1, docling-parse
  7.22.2, pypdfium2 5.14.0 and rapidocr 3.10.0. On gosidian's conversion
  bench (30 pages against their reference transcriptions, and the whole
  documents they come from):
  - 28 pages come out the same, byte for byte;
  - the two pages of an Arabic manual read from its PDF are much closer
    to the reference: text 0.30 → 0.53 and 0.32 → 0.67, headings 0.33 →
    0.67 and 0 → 0.67;
  - a Word document read natively keeps the letters and marks of the text
    boxes over its pictures (`A`, `B`, `N`, `*`), and a lettered list
    inside a numbered one is nested; on the one docx measured whole, text
    0.994 → 0.988, words the same;
  - in a presentation, some lines of a slide are no longer written as a
    list item; the text and the speaker notes are the same;
  - a spreadsheet's cells are the same;
  - with docling-core 2.104.0 a picture inside a table's cell of a Word
    document read natively stays in its cell (tables 0.75 → 0.77 on the
    `.doc` pages); Pillow 13 changes nothing else: the 30 pages and all
    their pictures come out the same, byte for byte.

## [0.5.4] — 2026-10-26

Headings deeper than markdown's six levels; nothing else changes for
gosidian. The manifest is the same but for the version.

### Fixed
- **A Word heading of level 7 to 9** (an introduction or a table of
  contents some manuals style so) came out as a line of eight to ten `#`,
  which markdown does not read as a heading, nor gosidian's cut of the
  notes into sections. It is now a heading of level 6 (`######`), in its
  place among the others.

## [0.5.3] — 2026-10-17

docling 2.133.0; nothing changes for gosidian. The manifest is the same
but for the version.

### Changed
- **docling 2.133.0**, from 2.132.0: among its fixes, list numbering read
  from a Word paragraph's own properties, and a path with an upper-case
  extension recognized. On the test documents (Word old and new,
  presentations, spreadsheets, scans and PDF pages) the markdown is the
  same as with 0.5.2.
- The packages resolve as PyPI stood on 3 October at 12:00 (docling
  2.133.0 came out at 11:30); only docling and docling-slim change in the
  image, and the models are the same.

## [0.5.2] — 2026-10-17

The MCP SDK for Python 2; nothing changes for gosidian: the same tools,
the same answers, the same conversions. The manifest is the same but for
the version.

### Changed
- **mcp 2.3.0**, from 1.30.0. The server hands its handlers to the
  constructor, as the 2.x low-level server wants, and does itself what
  1.x did for it: a tool's arguments checked against its schema, a failure
  given back as a tool error with its message, the manifest as JSON text
  and structured content.
- httpx and jsonschema are in `requirements.txt`: the server uses them,
  and mcp 2 no longer brings httpx.
- The packages resolve as PyPI stood on 3 October (mcp 2.3.0 came out on
  the 2nd): mail-parser goes from 4.7.0 to 4.8.0 with it. 118 packages in
  the image; the new ones are under BSD-3-Clause, MIT and Apache-2.0.

## [0.5.1] — 2026-10-17

LibreOffice 26.8, and a limit on its memory: a Word document LibreOffice
cannot open no longer takes docling down with every conversion in
flight. The manifest is the same but for the version.

### Fixed
- **LibreOffice without end on some .doc files**: the 25.2 of Debian 13
  grew in memory on a few old Word documents (two of a set of about a
  hundred manuals) until the container's limit, past 12 GB when it had
  them, in any format it was asked for; the container restarted, and the
  conversions in flight failed with it. LibreOffice now comes from
  trixie-backports, 26.8, which converts the same files in a second or
  two; the build fails on one older than 26.
- The tests import `unittest.mock` one way only (CodeQL).

### Added
- **`DOCLING_OFFICE_MEMORY_MB`**, default 3072: LibreOffice runs under
  `prlimit` with at most that much data, so a document past it fails
  alone, with the limit in the error, and docling stays up. 0 turns it
  off; without `prlimit` (the image has it) the plugin says so at start.

## [0.5.0] — 2026-10-17

Word documents read as docx by default, unless drawings sit over their
figures, and the text inside a picture of a page under it. The default
of `office` changes from `pdf` to `auto`; the manifest changes (a setting,
a value of `office`, two fields of the output), and the owner accepts it
again.

### Added
- **`office: auto`**, the new default: a document (doc, docx, odt, rtf) is
  read by docling's Word reader, as docx (LibreOffice turns the older
  formats into docx), unless drawings sit over a third or more of its
  figures; then it goes through LibreOffice to PDF, as `office: pdf`
  sent every document until now. The plugin looks for them in the
  document's XML: shapes, lines and arrows, text boxes, grouped with a
  picture or on a drawing canvas with one (`wpg`, `wpc`, VML groups), or
  floating over the text, unwrapped, in the paragraph of a picture or the
  one before or after it (`wps`, VML shapes and lines); a figure is a
  picture of 2.5 cm or more, a frame's among them. On a benchmark of
  manuals the Word reader gave the text 0.82 against 0.72 through PDF,
  the pictures in place 0.97-1.00 against 0.15, and Arabic whole where
  the PDF reversed its words; but it takes apart a figure drawn over a
  picture, which the PDF keeps whole. The manuals, with numbered callouts
  on a fifth of their figures at most, now stay native. `office: pdf`
  and `office: native` force one way, as before.
- **`office_used`** and **`office_reason`** in the result, for a document
  `office` concerns (and a presentation with `slides: false`): `native`
  or `pdf`, and why (`drawings over 4 of its 5 figures`, `no figures`,
  `office: pdf`).
- **`picture_text`** (on by default): the text docling finds inside a
  picture of a page, which its markdown left out, right under the
  picture, a line for each block, in reading order. docling's layout model
  sometimes takes a whole region for one picture, a table of pictograms
  with their labels, a diagram, a column of the page: on one page of the
  benchmark the text came out at 0.06, only the picture, and at 0.79 now.
  A block without letters is left out; a picture with fewer than four
  words (a photo, a logo), or made mostly of numbers (a chart), gets none.
  PDFs, images, and the documents and presentations that go through PDF.
- The tests of the Word documents and of the text inside pictures
  (`test_office.py`, in `scripts/test.sh`): docx made with python-docx and
  the XML of their drawings, read with docling-slim's Word reader.

### Changed
- **The default of `office`** is `auto`, no longer `pdf`: a pipeline that
  wants every document through PDF, as before, says `office: pdf`. A
  presentation with `slides: false` still goes through PDF with `auto`,
  and as pptx with `native`.
- `scripts/test.sh` installs docling-slim's Word reader too, and runs
  both test files; the image's smoke test converts a plain docx with
  `office: auto` and checks that it was read natively.

## [0.4.1] — 2026-10-17

The fonts for Chinese, Japanese and Korean: an office document in these
languages that goes through PDF now shows its characters on the page. The
manifest is the same but for the version.

### Fixed
- **Chinese, Japanese and Korean drawn as empty boxes**: the image had no
  font for them, so LibreOffice drew every character of a doc, docx or
  pptx going to PDF as a box. The text docling read from the PDF was
  right, but the OCR and the pictures saw boxes, and the pages broke
  elsewhere (one manual took 30 pages instead of 35). The image now holds
  the Noto CJK fonts (OFL-1.1, about 170 MB); the build fails if Chinese,
  Japanese, Korean, Arabic, Greek, Cyrillic or Hebrew has no font. Thai
  and the Indic scripts still have none.

## [0.4.0] — 2026-10-17

Presentations slide by slide, with their titles and speaker notes, which
the way through PDF lost. The other formats come out as with 0.3.1, byte
for byte. The manifest changes (four settings), and the owner accepts it
again.

### Added
- **`slides`** (on by default): a presentation (pptx, and ppt and odp,
  which LibreOffice turns into pptx) is read by docling's pptx reader and
  written a section per slide, `## Slide N — title`. The title is the
  slide's title placeholder or, without one, its first line, top to bottom
  and left to right; a first line longer than 150 characters stays in the
  slide. `slides: false` sends a presentation the way `office` says, as
  before.
- **`notes`** (on by default): a slide's speaker notes under it, a quote
  that starts with `**Notes**:`. Through PDF they were lost.
- **`slide_label`** and **`notes_label`**: the words of the heading and of
  the notes, `Slide` and `Notes` by default (`Diapositiva` and `Note del
  relatore` for a deck in Italian).
- A line or a picture on more than half of the slides (a footer drawn as
  a text box, a logo pasted on each) is left out, and so are the footer,
  date and slide number placeholders. docling reads neither the layouts nor
  the masters, so their pictures do not come out either.
- The tests of the slides (`scripts/test.sh`, in the check of every PR):
  decks made with python-pptx, read with docling-slim's pptx reader.

### Changed
- A presentation no longer goes through LibreOffice to PDF by default:
  `office` concerns it only with `slides: false`. Its `title` is its first
  slide's.

## [0.3.1] — 2026-10-15

docling 2.132.0, for its security fixes; nothing else changes, and the
manifest is the same but for the version.

### Security
- docling 2.130.0 → 2.132.0, which fixes, among others: an SSRF guard
  that DNS rebinding could get around when it fetches a document's remote
  resources, and the HTTP headers it sent to every remote image host; a
  TikZ rendering that could read and write files; a document's JSON that
  could embed local image files; plugin entry points imported before the
  check that allows them; table spans and archive members that could
  exhaust the CPU or the memory.
- The packages resolve as PyPI stood on 2026-10-01 (they were on
  2026-09-26), still none younger than two weeks at release.

## [0.3.0] — 2026-10-12

The first public release. Needs gosidian 2.81 or later for files by
reference (2.83 for the pictures linked in the note); the manifest
changes, and the owner accepts it again.

### Added
- **The older office formats** (doc, xls, ppt, rtf, odt, ods, odp) go
  through LibreOffice, headless, with a profile of its own per document.
- **`office`**: documents and presentations (doc, docx, odt, rtf, ppt,
  pptx, odp) go through LibreOffice to PDF by default (`pdf`), which keeps
  a figure made of a picture, arrows and labelled boxes whole; docling's
  Word reader took it apart. Spreadsheets go to xlsx, read as tables.
  `office: native` brings back the docx and pptx readers.
- **`pdf_backend`**: a PDF's text is read with pypdfium2 by default.
  docling-parse read every letter twice in a PDF that draws its bold as
  two strokes; `pdf_backend: docling` brings it back.
- The licenses of the models and of the rest of the image under
  `/licenses` (THIRD_PARTY_NOTICES.md), each model's beside it, and the
  OCI labels of its source, version and license.

### Fixed
- A picture in a table's cell stays on its line: the markdown table no
  longer breaks.

### Notes
- The image is about 600 MB larger, for LibreOffice.

## [0.2.0] — 2026-10-11

### Added
- **The file by reference** (`file_refs`, gosidian 2.81): gosidian hands
  `{name, mime, size, sha256, url}`, and the plugin fetches the file into
  a temporary file while the step runs, up to `DOCLING_MAX_REF_BYTES`
  (512 MiB), checking its size and SHA-256. A file sent in base64, by a
  gosidian before 2.81, works as before up to `DOCLING_MAX_BYTES`.
- The manifest says `file_refs`, and `network: gosidian`, the only address
  the plugin calls.

## [0.1.0] — 2026-10-10

### Added
- The plugin and its node `docling.convert`: PDF, DOCX, XLSX, PPTX, HTML
  and images to markdown with docling on the CPU, the pictures given back
  as PNG files, which gosidian stores as attachments. OCR of scanned pages
  and pictures, a page limit, the pictures' scale.
- The models in the image: no network at run time.
