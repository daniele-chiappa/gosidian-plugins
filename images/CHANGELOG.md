# Changelog: gosidian-images

The changes of the `images` plugin, newest first. A tag
`images/vX.Y.Z` publishes `ghcr.io/daniele-chiappa/gosidian-images:X.Y.Z`,
and its release notes are its section here.

## [0.2.12] — 2026-12-28

The manifest is the same but for the version.

### Fixed
- **An image cut short fails** (half a JPEG, PNG or GIF: a copy or a
  download interrupted): it came back converted, grey where its pixels were
  missing, in place of the original. The error of a program is now one
  short line.
- **An animated PNG keeps its frames**: with `format: webp` or
  `max_side` only the first came back, without a word. It is kept as it is,
  as an animated GIF or WebP; optimized as a PNG it had them all, and has.
- **A JPEG in CMYK**, as print shops make them, becomes a WebP too: it
  failed with `format: webp`.

## [0.2.11] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **A WebP keeps its colour profile** with `strip_metadata` (the default),
  as a PNG did: an image in Display P3 or Adobe RGB showed other colours. A
  WebP of an image with a profile weighs that much more.
- `IMAGES_WORKERS` counts the images of every call together, as the memory
  the README gives for them: each call had its own. A canceled call no
  longer waits for its turn.

## [0.2.10] — 2026-12-22

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **GLib** 2.88.4-r0 → 2.88.4-r1 (CVE-2026-58016, critical for Alpine):
  a crafted D-Bus introspection XML could make it read out of bounds.
  libvips brings GLib; the plugin reads no such XML, and its container
  has no D-Bus.

### Changed
- **apk-tools** 3.0.12 → 3.0.14 in the image, as Alpine's repository has
  it.

## [0.2.9] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.2.8] — 2026-12-14

The image built again with Go 1.27.5, for its security fixes; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **Go** 1.27.4 → 1.27.5, which compiles the server: GO-2026-7037 and
  GO-2026-7039 (allocations and memory in the parsing of media types and
  of `mime/multipart`'s headers), GO-2026-7038 (`encoding/json`'s memory
  on errors), GO-2026-7049 (an HTTPS proxy's HTTP/2 connection pooled
  under the target's authority), GO-2026-7051 (CPU in IDNA) and
  GO-2026-7052 (CPU in `httputil.ReverseProxy` with many trailers). The
  Dockerfile names `golang:1.27.5-alpine3.24`, on the Alpine of the final
  stage, instead of `golang:1.27-alpine`, which moved to 1.27.5 on
  2026-12-08 and to Alpine 3.25 with it; Dependabot moves it after its two
  weeks.

### Changed
- **apk-tools** 3.0.11 → 3.0.12 and **libffi** 3.8.2 → 3.8.3 in the image,
  as Alpine's repository has them.

## [0.2.7] — 2026-12-07

mcp-go 1.6.0 and the modules of the week; nothing changes for gosidian.
The manifest is the same but for the version.

### Security
- **mcp-go** 1.3.0 → 1.6.0 (GO-2026-6911): its default HTTP clients
  followed a cross-origin redirect with their headers and tokens. The
  plugin uses mcp-go's server alone, no client; the fix comes all the
  same.

### Changed
- **A request to `/mcp` over 4 MiB is refused 413**, mcp-go's bound since
  1.5: the images come by their address, not in the request. It was read whole before.
- **golang.org/x/image** 0.47.0 → 0.48.0 and **x/text** 0.43.0 → 0.44.0.

## [0.2.6] — 2026-12-03

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r2 → 3.5.10-r0 (CVE-2026-107494, CVE-2026-121482 and
  CVE-2026-84786, high) and **busybox** 1.37.0-r31 → 1.37.0-r32
  (CVE-2026-140044, high): the Dockerfile runs `apk upgrade`, since
  `alpine:3.24` lags the repository's fixes.

## [0.2.5] — 2026-12-01

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r1 → 3.5.9-r2 (CVE-2026-107493 and CVE-2026-124709,
  high) and **apk-tools** 3.0.9 → 3.0.11: the Dockerfile runs
  `apk upgrade`, since `alpine:3.24` lags the repository's fixes.

## [0.2.4] — 2026-11-30

The image built again from its bases; nothing changes in the code or for
gosidian. The manifest is the same but for the version.

### Security
- **libxml2** 2.13.9-r3 → 2.13.9-r5 (CVE-2026-11979, CVE-2026-86138,
  CVE-2026-86139, CVE-2026-86140, CVE-2026-86142 and CVE-2026-86143,
  high, and six more) and **expat** 2.10.0-r0 → 2.11.0-r0 (three
  advisories), from Alpine's repository.

### Changed
- The Dockerfile declares `TARGETOS` and `TARGETARCH` without a value, so
  a build for another platform compiles the binary for it; a default won
  over the platform. The published image is for amd64, as before.

## [0.2.3] — 2026-11-23

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `alpine:3.24` lags the repository's fixes.
- **Go** 1.27.4, past GO-2026-6859 in its standard library.

## [0.2.2] — 2026-11-05

A dependency update; nothing changes for gosidian. The manifest is the
same but for the version.

### Changed
- mcp-go 1.3.0: fixes to how tools' arguments and results are decoded
  and paged.

## [0.2.1] — 2026-10-29

Dependency updates; nothing changes for gosidian. The manifest is the
same but for the version.

### Changed
- mcp-go 1.2.1, golang.org/x/image 0.47.0.

## [0.2.0] — 2026-10-15

### Added
- `IMAGES_MAX_FILES` (100): the files one call names, which was a
  constant. gosidian hands at most its `[pipelines] max_plugin_files`:
  raise the two together.

## [0.1.0] — 2026-10-15

The first release. Needs gosidian 2.89 or later: its tool takes files of
the vault, which gosidian hands to a plugin's tools from 2.89 on.

### Added
- **`images.convert`**, a node of the pipelines, and the same conversion
  as the tool **`images_convert`** for the agents: one image or a list of
  up to 100, by reference, converted without loss to a **PNG optimized**
  with oxipng (`format: png`, the default) or to **WebP** with cwebp
  (`format: webp`), or optimized in their own format (`keep`). TIFF, which
  gosidian keeps not as an attachment, always becomes a PNG.
  `max_side` scales the longer side down, with libvips. An image that
  would not get lighter, a JPEG for one, is kept (`only_if_smaller`), and
  so are an SVG and an animated GIF; the result says which and why.
  Metadata are left out by default (`strip_metadata`).
- The converted images come back as files, which gosidian stores as
  attachments; `results` gives each input's output, size before and
  after, and width and height.
- **Nothing lost**: an image of 16 bits a sample comes back a PNG also
  when WebP is asked (cwebp would cut it to 8), and `reason` says so; a
  photo turned by its EXIF orientation comes back turned for good, with no
  orientation left, so it looks as it did with its metadata stripped or
  not. A TIFF of several pages (a PNG would keep the first), samples of
  more than 16 bits, and HEIF, HEIC and AVIF fail with the reason, and
  the original stays as it is.
- **Limits**, settings of the installer: `IMAGES_MAX_PIXELS` (100
  megapixels) refuses an image larger than it from its header, before any
  program decodes it, so a PNG of a few kilobytes that says 30000×30000
  cannot take gigabytes; `IMAGES_MAX_CALL_MIB` (64) caps the files one
  call gives back, and those past it fail, to be converted in another
  call; `IMAGES_MAX_MIB` (64) the file it reads. The README's compose has
  a `mem_limit`, and the image sets `VIPS_BLOCK_UNTRUSTED=1`, so libvips
  refuses the loaders it has not fuzzed.
