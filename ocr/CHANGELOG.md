# Changelog: gosidian-ocr

The changes of the `ocr` plugin, newest first. A tag `ocr/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-ocr:X.Y.Z`, and its release
notes are its section here.

## [0.2.6] — 2026-12-28

The manifest is the same but for the version.

### Fixed
- **A file that does not open says why**: a PDF that asks for a password,
  one damaged or cut short and one that is not a PDF gave the same «not a
  PDF PDFium can open»; a damaged page and an image cut short gave the
  library's words without the file's name.
- **A PDF form is read with what was filled in**: its fields were drawn
  empty, and the values were lost without a word.
- **A TIFF of 32 bits a sample is read**: its page came out all black or
  all white, and back empty without a word.
- **A conversion stops when who asked for it goes away**, a run canceled
  or a node whose time is over: it went on to the last page, and the
  documents after it waited for nobody.

## [0.2.5] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **An image is read as it looks**: a photo turned by its EXIF went to the
  model on its side, black ink on a transparent ground as black on black,
  and a grey scan of 16 bits a sample as a white page, which came back
  empty without a word.

## [0.2.4] — 2026-12-18

The image built again with Debian's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **shadow** 1:4.17.4-2+deb13u1 → 1:4.17.5-0+deb13u1, in `passwd` and
  `login.defs` (CVE-2026-150246, DSA-6714-1, high): a privileged
  process passing an attacker's text to `usermod` could let a local
  user overwrite the password file; nothing in the image runs
  `usermod`.

## [0.2.3] — 2026-12-13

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

## [0.2.2] — 2026-12-07

pypdfium2 5.15.2 and pip 26.3; nothing changes for gosidian. The manifest
is the same but for the version.

### Changed
- **pypdfium2** 5.14.0 → 5.15.2, with PDFium 8149 (was 8076), which draws
  a PDF's pages for the model and reads their text layer; its updates
  include fixes for a few CVEs. 5.15 also fixes how it closes PDFium's
  objects while the garbage collector runs. On 39 PDFs, 92 pages, the
  pages are drawn the same, pixel for pixel, and the same 11 are found
  without text.
- **pip** 26.2.1 → 26.3, which the image has from Python; the plugin
  installs nothing once built.

## [0.2.1] — 2026-12-01

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **opentelemetry-api** 1.45.1 → 1.45.2
  ([GHSA-mf5v-w3w3-f6cg](https://github.com/advisories/GHSA-mf5v-w3w3-f6cg),
  medium), which mcp brings: parsing a long `traceparent` took quadratic
  time, and mcp's server reads one from the `_meta` of every request.
- **Debian's security updates**, which the image takes when it is built
  again: libzstd 1.5.7+dfsg-1+deb13u1 (CVE-2026-124851) and shadow
  1:4.17.4-2+deb13u1 (CVE-2026-135901).

## [0.2.0] — 2026-11-20

Tables with spanned cells as markdown grids on request, blank pages that
no longer fail a conversion, and a brake on a model repeating the rows of
a table or a chart. With the settings as they were, the markdown is the
same: twenty pages of reports converted again come out byte for byte
equal. The manifest changes (a setting and two outputs): accept it again.

### Added
- **`tables: markdown`**: a table whose cells span rows or columns comes
  as a markdown grid too, a spanned cell's text in every place it covers,
  instead of the HTML; a picture in a spanned cell is one file. The
  default, `html`, writes them as before. On the pages of public reports,
  a 12B model answering questions on such tables scored 5.48 out of 10
  from the grids against 3.15 from the HTML.
- **`empty_pages`** in the output: the pages read that gave nothing, blank
  or with nothing the model found on them.
- **`warnings`** in the output: what the plugin changed in the model's
  output, by page.

### Fixed
- **A blank page with a few specks failed the conversion**: a page went to
  the model when a single pixel was darker than 250 (one had 5 such pixels
  in 3.9 million); the model found nothing, and the conversion failed with
  the advice to run llama-server with `--special`. A page with at most 32
  such pixels, or one in 100,000, is blank now. And when the model finds
  no layout on any page of a document, the plugin asks it to lay out a
  page of text it draws: the error about `--special` comes only when it
  finds none there either; otherwise the pages come back empty, in
  `empty_pages`.
- **A model repeating the rows of a table or of a chart's data** (with
  `charts: table` a chart gave the same four rows 186 times, 20,102
  characters instead of about 3,000): a group of up to 50 rows coming 4
  times in a row or more stays once, the rest goes, and `warnings` says so.
  The client's own check looks for lines of 30 characters or more, and
  these were 16.

## [0.1.2] — 2026-11-09

Fixes for the advisories of what the image holds; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **certifi** 2026.7.22 → 2026.10.23, without the `emSign ECC Root CA - G3`
  of eight intermediate CAs whose keys were compromised
  ([GHSA-6q48-6c7w-9gw2](https://github.com/advisories/GHSA-6q48-6c7w-9gw2)):
  the plugin trusts this bundle when it downloads a document, or talks to
  the model's server, over HTTPS.
- **pip** 25.0.1 → 26.2.1, which the image had from Python: its advisory
  is about installing packages, which the plugin does not do once built.
  Python's own copy of pip 25.0.1 for new virtual environments
  (`ensurepip`) is gone: the plugin makes none.
- Debian's security fixes the base image did not have yet (zlib), with an
  `apt-get upgrade` in the build.

## [0.1.1] — 2026-10-26

Pillow 13, for the advisories of its 12.3.0 that reach a plugin opening
the files it is handed; nothing else changes for gosidian. The manifest
is the same but for the version.

### Security
- **Pillow** 12.3.0 → 13.0.0: the fixes of its advisories of 2026-10-20
  to 23 (five critical), in the decoding of the images and of the pages
  pypdfium2 draws, which the plugin does for every file a pipeline gives
  it. 13.0.0 is a major release; the plugin's calls (`Image.open`, its
  `DecompressionBombError`, `convert`, the crops of the pictures) are the
  same. Converted again with it, two PDFs and the pictures cut from one
  come out the same, byte for byte; of two images, one has a dot more in the
  leader of a table of contents: the picture the model reads differs by a
  few pixels.

### Changed
- pypdfium2 5.14.0 and mineru-vl-utils 2.0.7. The packages resolve as
  PyPI stood on 2026-10-12 at 07:00 UTC (`PYPI_BEFORE`), and Pillow as it
  stood after 13.0.0 (`PYPI_NEWER`), out ten days before its release for
  the critical advisories.

## [0.1.0] — 2026-10-18

The first version: scans and hard PDFs to markdown with an OCR vision
model, MinerU2.5, served apart, beside docling.

### Added
- **`ocr.convert`**: a PDF or an image (png, jpg, tiff, webp) to markdown,
  page by page, with the model's two steps (the page's layout, then each
  block's content) through its client, mineru-vl-utils 2.0.5 (Apache-2.0);
  the MinerU program is not used. Headings, text, lists, tables (markdown,
  or HTML when a cell spans), formulas, code, captions with their picture
  or table; a paragraph cut by a column's or a page's end joined; the
  pictures and charts cut out as PNG files; page headers, footers and
  numbers left out (`paratext` keeps them); blank pages not sent. `pages`,
  `max_pages`, `dpi`, `pictures`, `charts` (`table`: a chart's data too).
- **`ocr.inspect`**: a PDF's pages without text and their share, read from
  its text layer, and whether the model's server answers: for a pipeline
  to choose between ocr and docling, or to wait for the server.
- The model's server is any OpenAI-compatible one that serves MinerU2.5
  (`OCR_SERVER_URL`, `OCR_API_KEY`, `OCR_MODEL`); its host is in the
  manifest's `network`. A server that drops the layout's tokens
  (llama-server without `--special`) is told apart from a page without
  text.
- On the 30 pages of a benchmark of manuals and procedures, the same
  fidelity as the MinerU program on the same model (text 0.90, table cells
  0.91 against 0.94 and 0.92), at 4.4 s a page on a 16 GB GPU.
- The client's logs at debug hold the model's answers, the documents'
  text: only its warnings come through, a line each.
