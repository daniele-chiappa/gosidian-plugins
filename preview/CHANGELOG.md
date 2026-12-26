# Changelog: gosidian-preview

The changes of the `preview` plugin, newest first. A tag
`preview/vX.Y.Z` publishes `ghcr.io/daniele-chiappa/gosidian-preview:X.Y.Z`,
and its release notes are its section here.

## [0.1.10] — 2026-12-26

What a review of the code found, and hono at the version that fixes its
latest advisory. The manifest is the same but for the version.

### Security
- **hono** 4.13.18 → 4.13.26, which the MCP SDK brings in
  (GHSA-fchq-xxfc-3c5m, CVE-2026-154431, low): its AWS Lambda adapters put
  the `Host` header into the request URL without a check. The plugin does
  not use them: hono is there for the SDK's HTTP transport only.

### Fixed
- A reader who goes away before a file's end no longer leaves it open on
  the server, until it could open no more.
- A zip that cannot be written (a full disk) fails its publish, with the
  reason, and no longer stops the plugin.

## [0.1.9] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

### Changed
- **apk-tools** 3.0.11 → 3.0.12 in the image, as Alpine's repository
  has it.

## [0.1.8] — 2026-12-07

The MCP SDK's and Playwright's patch releases; nothing changes for
gosidian. The manifest is the same but for the version.

### Changed
- **@modelcontextprotocol/sdk** 1.32.1 → 1.32.2.
- **playwright-core** 1.64.0 → 1.64.1: a Playwright server of 1.64.x
  still serves it (`mcr.microsoft.com/playwright:v1.64.1-noble`, or
  `npx playwright@1.64.1 run-server`).

## [0.1.7] — 2026-12-03

The image built again from its base, with the packages of its Alpine
base upgraded, and its Node base pinned to a version over two weeks
old; nothing changes in the code or for gosidian. The manifest is the
same but for the version.

### Security
- **OpenSSL** 3.5.9-r2 → 3.5.10-r0 (CVE-2026-107494, CVE-2026-121482 and
  CVE-2026-84786, high) and **busybox** 1.37.0-r31 → 1.37.0-r32
  (CVE-2026-140044, high): the Dockerfile runs `apk upgrade`, since
  `alpine:3.24` lags the repository's fixes.

### Changed
- **Node** 24.23.0 → 24.22.3: the Dockerfile names `node:24.22.3-alpine`
  instead of `node:24-alpine`, which follows Node's latest release (24.23.0
  came out on 2026-11-30); Dependabot proposes the next one after its two
  weeks.
- `scripts/test.sh` and the separation test, and the CI, take the Node of
  the Dockerfile: the tests run on the Node the image ships.

## [0.1.6] — 2026-12-01

cross-spawn at a version that fixes its advisory; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **cross-spawn** 7.0.6 → 7.1.2, which the MCP SDK brings
  ([GHSA-ghv9-86vm-4v8m](https://github.com/advisories/GHSA-ghv9-86vm-4v8m),
  critical): on Windows, an argument passed to a batch file through
  `cmd.exe` could break out of its quotes and run other commands. The
  plugin runs only in its Linux image, where cross-spawn hands the command
  to Node unchanged; the fix comes out at once all the same.

## [0.1.5] — 2026-11-30

hono and its Node server at versions that fix their advisories; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **@hono/node-server** 2.1.3 → 2.1.7 and **hono** 4.13.12 → 4.13.18, which the
  MCP SDK brings: two advisories of the server (GHSA-jpvv-r467-5p4w,
  GHSA-qv5m-9pm6-hqp3, moderate) and five of hono (GHSA-4m76-xfj5-7975,
  GHSA-h7mg-cq63-vhpq, GHSA-46wx-v44x-9hh2, GHSA-4h7h-rv7c-7m2v,
  moderate; GHSA-3gg2-335m-rxc6, low). The plugin reaches only the
  server's conversion of Node's requests, through the SDK's HTTP
  transport; hono's router, middleware and helpers are not used.

## [0.1.4] — 2026-11-23

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `node:24-alpine` lags the repository's fixes.

## [0.1.3] — 2026-11-05

Dependency updates for six advisories; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **body-parser** 2.3.0 → 2.4.0 ([GHSA-27r3-jxmh-p828](https://github.com/advisories/GHSA-27r3-jxmh-p828), high) and
  **qs** 6.16.0 → 6.16.1 ([GHSA-6pq8-jhm2-2vcw](https://github.com/advisories/GHSA-6pq8-jhm2-2vcw)), which the MCP
  SDK's express brings; the plugin's server, on `node:http`, does not use
  them.
- **fast-uri** 3.1.8 → 3.1.9 ([GHSA-w74x-v6f9-j3xg](https://github.com/advisories/GHSA-w74x-v6f9-j3xg),
  [GHSA-wjr9-j795-jxcr](https://github.com/advisories/GHSA-wjr9-j795-jxcr), medium; [GHSA-xhq7-xmqj-769h](https://github.com/advisories/GHSA-xhq7-xmqj-769h),
  [GHSA-333x-w4r6-6crp](https://github.com/advisories/GHSA-333x-w4r6-6crp), low), which ajv brings with the MCP SDK.

### Changed
- zod 4.6.7.

## [0.1.2] — 2026-10-29

Dependency updates for two advisories; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **zod** 4.6.5 → 4.6.6 ([GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5),
  high), through which the MCP SDK checks the tools' arguments.
- **ip-address** 10.7.3 → 10.7.4 ([GHSA-rxp7-6hxx-x8q5](https://github.com/advisories/GHSA-rxp7-6hxx-x8q5)),
  which the MCP SDK's express brings; the plugin's server, on `node:http`,
  does not use it.

### Changed
- @modelcontextprotocol/sdk 1.32.1, @types/node 24.19.2.

## [0.1.1] — 2026-10-25

### Changed
- **Playwright 1.64**: `playwright-core` 1.64.0 (was 1.61.0). A Playwright
  server refuses a client of another minor version: the server must be
  1.64.x (`npx playwright@1.64.0 run-server`, or the image
  `mcr.microsoft.com/playwright:v1.64.0-noble`); one of 1.61 refuses this
  plugin (`428 Precondition Required`), and 0.1.0 is refused by one of
  1.64.

## [0.1.0] — 2026-10-20

The first release: the static build of a branch, as exec zips
it, served at an address that expires, each page in an opaque origin of
its own, and tried with a Playwright server.

### Added
- **The node `publish`**: `site`, a zip by reference (its size and
  SHA-256 checked); `ttl` (default 7d, at most the preset's `max_ttl`);
  `index`; `spa`, the index for the paths of a client-side router;
  `title`. The zip is checked before a byte is written: no absolute path,
  `..`, backslash or control character; no link, device or encrypted
  entry; at most `max_files` files, `max_depth` folders deep, `max_bytes`
  unpacked, `max_ratio` of compression; only the preset's types, and the
  index at its root. The bytes are counted again while inflating. Output:
  `id` (130 random bits), `url`, `expires_at`, `files`, `bytes`.
- **The node `check`**: a preview of the project (`id`, or a `url` under
  it, never another address) in a new context of a Playwright server's
  Chromium, with a `viewport` and `steps`: `goto`, `click`, `fill`,
  `select`, `press`, `wait_for`, `expect_text`, `expect_count`,
  `screenshot`. A failing step stops the others and takes a screenshot.
  Output: `ok`, each step's result, the console's errors and warnings and
  the uncaught exceptions, the failed requests, the screenshots as files.
  Without steps: the page loads with no error and no failed request.
- **The nodes `unpublish` and `list`**, of the call's project only.
- **The previews' server**, on a port of its own (8080): `GET` and `HEAD`
  of `/p/<id>/<path>`; every answer with `Content-Security-Policy:
  sandbox …` (no `allow-same-origin`), `nosniff`, `no-referrer`,
  `no-store`, CORS `*` without credentials; the same 404 for an id that is
  not live and a path that is not a file; no listing; no way out of a
  preview's folder.
- **The preset**: `public_url` (or `PREVIEW_PUBLIC_URL`), `store_dir`,
  `limits`, `types` (safe defaults, added to or removed), `connect` (`open`,
  or `self`: the pages reach only their own files, named by their address,
  since WebKit's `'self'` matches nothing in an opaque origin), and
  `playwright` (`ws_endpoint` or `PREVIEW_PLAYWRIGHT_WS`, `timeout`,
  `max_steps`). The expired previews are removed at start and every hour.
- **The image** `ghcr.io/daniele-chiappa/gosidian-preview`, amd64, with no
  browser, run as the user node (1000); playwright-core 1.61.0, so a
  Playwright server 1.61.x. A separation test of it as in production, in
  Chromium, Firefox and WebKit: no storage, no cookies, no DOM of another
  preview, no credentials of the host in a page's reach; the bad zips
  refused; nothing of a zip run.