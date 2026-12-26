# Changelog: gosidian-notify

The changes of the `notify` plugin, newest first. A tag `notify/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-notify:X.Y.Z`, and its release
notes are its section here.

## [0.4.2] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **An answer is handed to its run for as long as the question waits**: with
  gosidian away for some three hours the plugin gave up, and the run never
  had it.
- **What quiet hours held is sent when the channel is back**: with the
  channel down at the end of the quiet hours, the digest and the questions
  held were lost.
- `email` with an address as `host` works with `security` `tls` and
  `starttls`: the certificate is checked for that address, and every mail
  failed before.

## [0.4.1] — 2026-12-24

### Fixed
- The plugin's own tests, which failed now and then with `address already in
  use` when several ran at once: the reply page takes a free port itself, as
  the MCP one did, instead of one chosen before and freed. Nothing changes
  in the plugin.

## [0.4.0] — 2026-12-19

`send` may leave out the people it does not know, for the people a
gosidian discussion mentions. The manifest changes: `send` takes
`skip_unknown` and gives `skipped`, and its SHA is another, to accept.

### Added
- **`skip_unknown`** on `send`: a person or a group of `to` that the
  preset does not have is left out, and named in the output's `skipped`,
  instead of refusing the call; with all of them left out nothing goes,
  and the node does not fail. A room, a topic or an address is refused
  all the same. For a `to` the pipeline does not choose: gosidian's
  discussions (`on: discussion`, event `mention`) tell the accounts a
  message mentions, which the preset names only when they have channels.

## [0.3.2] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.3.1] — 2026-12-14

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
- **apk-tools** 3.0.11 → 3.0.12 in the image, as Alpine's repository has
  it.

## [0.3.0] — 2026-12-07

The plugin is now Go: one static binary instead of TypeScript on Node,
with the same behaviour. The manifest and the MCP tools are the same but
for the version (their schemas, descriptions and error texts byte for
byte), and so are the preset, its checks and their messages, the
environment, the channels, the questions and their state on the volume
(a 0.2.x volume is read as it is), the reply page, the ports and the
healthcheck. Nothing changes for gosidian: no new accept is needed.

### Changed
- **Go 1.27** in place of Node 24: `github.com/mark3labs/mcp-go` v1.6.0
  speaks MCP, `go.yaml.in/yaml/v3` reads the preset (a key twice in a map
  is refused, as before), `golang.org/x/text` normalizes the text; the
  JSON Schema checks are the plugin's own, with the words Ajv used.
- **Email** with Go's standard library (MIME, quoted-printable and base64,
  RFC 2047 words) and an SMTP client of the plugin's own, which keeps
  nodemailer's ways: STARTTLS required by default, TLS from the start on
  465, AUTH PLAIN, LOGIN or CRAM-MD5, the same headers and error texts.
- **The image** is `alpine:3.24` with the binary, about 40 MB instead of
  296 MB; the server is PID 1 (no tini), the user `notify` (1000, as
  `node` was), its healthcheck `gosidian-notify healthcheck`. The licenses
  of the Go modules are in `/licenses/go-modules`.
- **The tests** are Go (`go test -race`: the 43 cases of before, and one
  for a preset's duplicate keys), beside the same real ntfy and Mailpit;
  the separation test's harness is Go too, run with `go run`: no Node
  anywhere.
- A YAML preset that does not parse says so in Go's words (the line, and
  what is wrong) instead of the JavaScript package's.

## [0.2.6] — 2026-12-03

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

## [0.2.5] — 2026-12-01

cross-spawn at a version that fixes its advisory; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **cross-spawn** 7.0.6 → 7.1.2, which the MCP SDK brings
  ([GHSA-ghv9-86vm-4v8m](https://github.com/advisories/GHSA-ghv9-86vm-4v8m),
  critical): on Windows, an argument passed to a batch file through
  `cmd.exe` could break out of its quotes and run other commands. The
  plugin runs only in its Linux image, where cross-spawn hands the command
  to Node unchanged; the fix comes out at once all the same.

## [0.2.4] — 2026-11-30

hono and its Node server at versions that fix their advisories; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **@hono/node-server** 2.1.3 → 2.1.7 and **hono** 4.13.13 → 4.13.18, which the
  MCP SDK brings: two advisories of the server (GHSA-jpvv-r467-5p4w,
  GHSA-qv5m-9pm6-hqp3, moderate) and five of hono (GHSA-4m76-xfj5-7975,
  GHSA-h7mg-cq63-vhpq, GHSA-46wx-v44x-9hh2, GHSA-4h7h-rv7c-7m2v,
  moderate; GHSA-3gg2-335m-rxc6, low). The plugin reaches only the
  server's conversion of Node's requests, through the SDK's HTTP
  transport; hono's router, middleware and helpers are not used.

## [0.2.3] — 2026-11-23

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `node:24-alpine` lags the repository's fixes.

## [0.2.2] — 2026-11-05

Dependency updates for nine advisories; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **body-parser** 2.3.0 → 2.4.0 ([GHSA-27r3-jxmh-p828](https://github.com/advisories/GHSA-27r3-jxmh-p828), high) and
  **qs** 6.16.0 → 6.16.1 ([GHSA-6pq8-jhm2-2vcw](https://github.com/advisories/GHSA-6pq8-jhm2-2vcw)), which the MCP
  SDK's express brings; the plugin's server, on `node:http`, does not use
  them.
- **fast-uri** 3.1.8 → 3.1.9 ([GHSA-w74x-v6f9-j3xg](https://github.com/advisories/GHSA-w74x-v6f9-j3xg),
  [GHSA-wjr9-j795-jxcr](https://github.com/advisories/GHSA-wjr9-j795-jxcr), medium; [GHSA-xhq7-xmqj-769h](https://github.com/advisories/GHSA-xhq7-xmqj-769h),
  [GHSA-333x-w4r6-6crp](https://github.com/advisories/GHSA-333x-w4r6-6crp), low), which ajv brings with the MCP SDK.
- **nodemailer** 10.0.15 → 10.1.7 ([GHSA-8c8m-p3m8-cjg8](https://github.com/advisories/GHSA-8c8m-p3m8-cjg8),
  [GHSA-m943-m63m-w62w](https://github.com/advisories/GHSA-m943-m63m-w62w), [GHSA-85x2-q946-cp5h](https://github.com/advisories/GHSA-85x2-q946-cp5h), medium): its
  address parser could read a recipient the header does not name. The
  plugin's addresses come from the preset, never from a node. 10.1 also
  hardens the mailer's SMTP connections and message streams.

### Changed
- zod 4.6.7.

## [0.2.1] — 2026-10-29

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

## [0.2.0] — 2026-10-20

An image with a notice or a question: a preview's screenshot reaches the
phone with the question it is about.

### Added
- **`image`**, a setting of `send` and `ask`: one file of the project (a
  vault path, an attachment as `preview.check`'s screenshot comes back),
  which gosidian hands by reference (`file_refs`). The plugin fetches it
  from gosidian only: the ticket's path at `gosidian_api`, the url of
  another host or another address of gosidian's refused; at most
  `limits.image` (8 MiB by default), its size and SHA-256 checked; a PNG,
  JPEG, WebP or GIF by its first bytes. A file that is none of them, too
  big, or not what gosidian named fails the node before anything is sent.
- **Telegram**: the image as a photo, uploaded (multipart, never an address
  Telegram fetches), in the person's chat or the room's topic; the text its
  caption when it fits 1024 characters, else the title as its caption and
  the text after it. A question's buttons, and their outcome, on the
  message with the whole text. A GIF, or a photo Telegram does not take as
  one (more than 10 MB, sides too long), as a file; an image taken in no
  way, the message without it.
- **ntfy**: the image as an attachment, a `PUT` with the bytes and the
  message's fields in headers (RFC 2047). A server without attachments (no
  `attachment-cache-dir`), or one that finds it too big: the message
  without it, and not tried again for an hour on that server.
- **Email**: the image as an attachment beside the `text/plain` part; a
  server that refuses the size gets the message without it.
- **The output**: a `sent` or `held` entry of a node with an image says
  `image: sent`, `dropped` (with a `note` saying why) or `held`.
- **Quiet hours**: a question held keeps its image on the volume
  (`images/<sha256>`, mode 600), since gosidian's ticket does not last the
  night, and sends it when they end; the image goes once no held question
  needs it. The digest carries no image: a notice that had one says
  `[image]` (`strings.image`). The count of a grouped key goes as text.
- `limits.image` in the preset: a size, from 1 KiB to 50 MB.

### Changed
- The manifest asks for `permissions.files`, and `send` and `ask` declare
  `files: [image]`, by reference: a new manifest, to accept again. Its
  network is the same: the preset's hosts and `gosidian_api`.
- The ticket of a file is redacted like the resume key: in no output, error
  or log line.
- The tests run ntfy with attachments; the separation test's ntfy has none,
  and checks that path.

## [0.1.0] — 2026-10-20

The first release: notifications to the people, groups and rooms of the
preset on Telegram, ntfy and email, and the answer to a question, from a
phone, back to the run that waits for it.

### Added
- **The preset**: the people (a Telegram user id, an ntfy topic, an email
  address, quiet hours), the groups of people (`@ops`), the rooms (a
  Telegram supergroup and its topics, `auto_topics`; an ntfy topic, with a
  topic of its own for some of the room's; an email address; quiet hours);
  the channels, their credentials in files; `time_zone` (default UTC);
  `public_url` (or `NOTIFY_PUBLIC_URL`), `gosidian_url` and `gosidian_api`;
  `limits` (the lengths, the messages an hour, the grouping window, a
  question's wait, the held messages); `strings`, the texts people read
  (English by default). A node names destinations of the preset only: an
  unknown name, an address, a chat id is refused before anything goes.
- **The node `send`**: `to`, `title`, `text` (plain, cut to each channel's
  length), `link` or `note` (a link to gosidian's web UI), `priority`,
  `key`, `channels`, `require`. Output: per destination and channel,
  `sent`, `held`, `grouped` or `failed` with the error. In quiet hours (in
  the preset's time zone) `low` and `normal` are held and go as one digest
  a channel when they end, `high` and `urgent` go; the same key within
  `group_window` is counted, and the count goes at the window's end; caps
  an hour for a person, a room and a channel.
- **The node `ask`**: 2 to 4 `choices`, `resume_url`, `approvers`,
  `expires`. Telegram's inline buttons, a press counted only from the
  people allowed (by their user id; the others get "You cannot answer
  this question"), the buttons turned into the outcome; on ntfy and email,
  a link to the reply page with a token of the person's own (128 bits,
  single use, kept as a hash, dead with the wait). The first valid answer
  is POSTed to `resume_url` as `{choice, choices, by, channel, at}`, again
  while gosidian does not take it; a second answer finds it decided.
- **The node `cancel`**: withdraws an open question of the project.
- **The reply page**, on a port of its own (8080): `GET /r/<token>` shows,
  only `POST` decides; no-store, noindex, no referrer, a CSP with no
  script.
- **Telegram**: the Bot API over HTTPS with no SDK, no `parse_mode`;
  `auto_topics` (made once, a clean name, kept on the volume, made again
  when deleted, at most `max_auto_topics`); `getUpdates` long polling, its
  offset kept, the ids of who writes to the bot logged; a second consumer
  of the bot said in the log.
- **ntfy**: JSON publishing with an access token, ntfy's priorities, the
  action Answer; one post at a time (ntfy 2.28 answers some concurrent
  posts of a token 403).
- **Email**: SMTP with STARTTLS required by default, `text/plain`, with
  nodemailer 10.0.15.
- **The state** in a volume (`state.json`, mode 600): the held messages,
  the grouping windows, the counts, the open questions, the answers still
  to hand gosidian, the topics the bot made, the updates' offset.
- **The image** `ghcr.io/daniele-chiappa/gosidian-notify`, amd64, run as
  the user node (1000), nothing added to `node:24-alpine` but tini. A
  separation test of it as in production, beside a real ntfy and Mailpit:
  the destinations only the preset's, no host outside the preset called,
  no secret in an output, the log or the state.
