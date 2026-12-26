# Changelog: gosidian-storage

The changes of the `storage` plugin, newest first. A tag
`storage/vX.Y.Z` publishes `ghcr.io/daniele-chiappa/gosidian-storage:X.Y.Z`,
and its release notes are its section here.

## [0.2.12] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **`move` never replaces what is there**: over WebDAV a file moved onto a
  folder's name took the folder's place, with all it held; and a
  destination the server did not answer about was taken as free. Both are
  refused now.
- The file of an export whose ticket is past is removed when it is asked
  for.

## [0.2.11] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.2.10] — 2026-12-14

The image built again with Go 1.27.5 and x/net 0.64.0, for its security
fixes; nothing changes in the code or for gosidian. The manifest is the
same but for the version.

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
- **golang.org/x/net** 0.62.0 → 0.64.0 (GO-2026-7051, GO-2026-7052), with
  the **golang.org/x/crypto** 0.60.0 it requires.

### Changed
- **apk-tools** 3.0.11 → 3.0.12 in the image, as Alpine's repository has
  it.

## [0.2.9] — 2026-12-07

mcp-go 1.6.0 and the modules of the week; nothing changes for gosidian.
The manifest is the same but for the version.

### Security
- **mcp-go** 1.3.0 → 1.6.0 (GO-2026-6911): its default HTTP clients
  followed a cross-origin redirect with their headers and tokens. The
  plugin uses mcp-go's server alone, no client; the fix comes all the
  same.

### Changed
- **A request to `/mcp` over 4 MiB is refused 413**, mcp-go's bound since
  1.5: the plugin's tools take a source and paths; the files come by their address. It was read whole before.
- **rclone** 1.75.1 → 1.76.0, **gofakes3** 0.0.10 → 0.0.12,
  **google.golang.org/api** 0.300.0 → 0.316.0, **yaml** 3.0.5 → 3.0.6
  and **golang.org/x/crypto** 0.58.0 → 0.59.0, without the deprecated
  `openpgp` package osv-scanner reported (GO-2026-5932).

## [0.2.8] — 2026-12-03

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r2 → 3.5.10-r0 (CVE-2026-107494, CVE-2026-121482 and
  CVE-2026-84786, high) and **busybox** 1.37.0-r31 → 1.37.0-r32
  (CVE-2026-140044, high): the Dockerfile runs `apk upgrade`, since
  `alpine:3.24` lags the repository's fixes.

## [0.2.7] — 2026-12-01

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r1 → 3.5.9-r2 (CVE-2026-107493 and CVE-2026-124709,
  high) and **apk-tools** 3.0.9 → 3.0.11: the Dockerfile runs
  `apk upgrade`, since `alpine:3.24` lags the repository's fixes.

## [0.2.6] — 2026-11-30

Dependency updates for advisories, and an arm64 image that starts;
nothing changes for gosidian. The manifest is the same but for the
version.

### Fixed
- **The arm64 image held the amd64 binary**, from 0.2.0 to 0.2.5, so on
  an arm64 host the container did not start (`exec format error`): the
  Dockerfile's default for `TARGETARCH` won over the platform BuildKit
  builds for. It is declared without a value now, and the build stops if
  the binary's machine is not the image's architecture.

### Security
- **OpenTelemetry for Go** 1.45.0 → 1.47.0
  ([GHSA-q7gw-24fr-5p69](https://github.com/advisories/GHSA-q7gw-24fr-5p69),
  medium, and GO-2026-6975), which Google's API library brings to
  rclone's Google Drive backend: an attribute's length limit did not hold
  for a value made of U+FFFD runes, and parsing the W3C baggage of a
  request could allocate far more memory than the request held.
- **golang.org/x/net** 0.61.0 → 0.62.0 (GO-2026-6860 and GO-2026-6866, in
  its `html` package, which the plugin does not call).

## [0.2.5] — 2026-11-23

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `alpine:3.24` lags the repository's fixes.
- **Go** 1.27.4, past GO-2026-6859 in its standard library.

## [0.2.4] — 2026-11-05

A dependency update; nothing changes for gosidian. The manifest is the
same but for the version.

### Changed
- mcp-go 1.3.0: fixes to how tools' arguments and results are decoded
  and paged.

## [0.2.3] — 2026-10-29

Dependency updates for an advisory; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **chi** 5.3.1 → 5.4.0 ([GHSA-j6qf-3m9c-vwj3](https://github.com/advisories/GHSA-j6qf-3m9c-vwj3),
  medium), which rclone's library brings; the plugin serves with mcp-go.

### Changed
- mcp-go 1.2.1, golang.org/x/net 0.61.0 (with x/crypto 0.58.0, x/sys
  0.49.0, x/text 0.43.0).

## [0.2.2] — 2026-10-17

Dependency updates; nothing changes for gosidian. The manifest is the same
but for the version.

### Changed
- gofakes3 0.0.10, golang.org/x/net 0.59.0 and google.golang.org/api
  0.300.0. With them gRPC moves to its v1.84.0 release, in place of the
  pre-release 0.2.1 took for GHSA-2v4p-qf9q-27wj, and the Google,
  OpenTelemetry and golang.org/x modules to their current versions.

## [0.2.1] — 2026-10-12

The first public release: 0.2.0 with gRPC's fix. Needs gosidian 2.82 or
later (2.84 for the native Google documents).

### Security
- **google.golang.org/grpc** to `v1.84.0-dev.0.20260825144003-d5a41119e0e3`
  ([GHSA-2v4p-qf9q-27wj](https://github.com/advisories/GHSA-2v4p-qf9q-27wj),
  a crash of an xDS server on a request without `:authority` and `Host`).
  The plugin runs no gRPC server: the module comes with the Google
  clients.

## [0.2.0] — 2026-10-12

S3 and Google Drive besides WebDAV and local folders.

### Added
- **S3** (`kind: s3`: AWS, Cloudflare R2, Backblaze B2, Wasabi, Garage…):
  the bucket and a prefix as the source's root, the access key and secret
  in a credentials file. `open` gives a **presigned URL of S3**, so
  gosidian reads the bytes from S3 itself; the manifest names S3's host in
  `permissions.source_hosts`. With `presign: false` the bytes go through
  the plugin. A refused key waits 5 minutes, as on WebDAV.
- **Google Drive** (`kind: drive`): a service account's JSON key, a folder
  shared with it (`root_folder_id`) or a shared drive (`team_drive`).
  Native Google documents come as PDF (Docs, Slides) or XLSX (Sheets),
  exported when opened so their size is known. A refused key waits 5
  minutes after a 401 (Google's 403 is also a rate limit). **Not tried
  yet against a real Drive**: try it on a test folder first.
- On S3 and Drive a file's etag is the MD5 the store keeps, so a move
  does not make it new; Drive gives the SHA-256 too.
- The image for **amd64 and arm64**, with the licenses of Go and of every
  module in the binary under `/licenses` (THIRD_PARTY_NOTICES.md), and
  the OCI labels of its source, version and license.

### Changed
- The base image is Alpine 3.24, and nothing runs in it at build time.

## [0.1.0] — 2026-10-12

### Added
- The plugin, with no nodes: the **sources** of gosidian 2.82, read with
  rclone v1.75.1 inside the process. A WebDAV folder (Nextcloud,
  ownCloud, SharePoint, Fastmail…) or a local folder, listed in
  `storage.yaml`, with each WebDAV source's user and password in a file of
  its own that never leaves the plugin.
- The list is paged from one full walk; a file's etag is its size and
  time, which a move keeps.
- `open` gives a URL of the plugin that reads the file from its source a
  range at a time; moves of files and folders stay inside the source.
- A source that refuses its credentials is not asked again for 5
  minutes.
