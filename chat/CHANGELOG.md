# Changelog: gosidian-chat

The changes of the `chat` plugin, newest first. A tag `chat/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-chat:X.Y.Z`, and its release
notes are its section here.

## [0.6.0] — 2026-12-26

The manifest changes: accept it again (`gosidian plugin show chat`, then
`gosidian plugin accept chat <sha>`). Until then gosidian does not call the
plugin.

### Security
- **`chat_configure`, `chat_remove` and `chat_bots` are gosidian's alone**
  (`internal` in the manifest, gosidian 2.148 or later): with the plugin
  exposed in a project, an agent that could write there could replace or
  remove the bot of another project, or list them all. gosidian calls them
  as before. An older gosidian ignores `internal`: do not expose the plugin
  there, no agent needs it.
- **The limit per address holds behind a proxy**: with `CHAT_TRUST_PROXY`
  the plugin took the first address of `X-Forwarded-For`, which the client
  writes, so a client could pass for another address at each message. Now
  it counts the proxies from the right.

### Changed
- **`CHAT_TRUST_PROXY` is the number of proxies** the plugin is behind:
  `0`, the default, reads no header. The old values hold: `true`, `yes`
  and `1` are one proxy, `false` and `no` none. **Behind two or more
  (a CDN and a reverse proxy) write their number**: with `true` the
  clients would share the limit of the outer proxy's address.
- An address of `X-Forwarded-For` with a port or in brackets is read
  (`[2001:db8::7]:5123`), and headers sent more than once are one list.

## [0.5.9] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.5.8] — 2026-12-14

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

## [0.5.7] — 2026-12-07

mcp-go 1.6.0 and the modules of the week; nothing changes for gosidian.
The manifest is the same but for the version.

### Security
- **mcp-go** 1.3.0 → 1.6.0 (GO-2026-6911): its default HTTP clients
  followed a cross-origin redirect with their headers and tokens. The
  plugin uses mcp-go's server alone, no client; the fix comes all the
  same.

### Changed
- **A request to `/mcp` over 4 MiB is refused 413**, mcp-go's bound since
  1.5: the plugin's tools take a bot's settings and names. It was read whole before.

## [0.5.6] — 2026-12-03

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r2 → 3.5.10-r0 (CVE-2026-107494, CVE-2026-121482 and
  CVE-2026-84786, high) and **busybox** 1.37.0-r31 → 1.37.0-r32
  (CVE-2026-140044, high): the Dockerfile runs `apk upgrade`, since
  `alpine:3.24` lags the repository's fixes.

### Changed
- The stage that builds the widget names `node:24.22.3-alpine` instead of
  `node:24-alpine`, a Node over two weeks old, and `scripts/test.sh` takes
  the same; the widget is the same.

## [0.5.5] — 2026-12-01

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r1 → 3.5.9-r2 (CVE-2026-107493 and CVE-2026-124709,
  high) and **apk-tools** 3.0.9 → 3.0.11: the Dockerfile runs
  `apk upgrade`, since `alpine:3.24` lags the repository's fixes.

## [0.5.4] — 2026-11-23

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `alpine:3.24` lags the repository's fixes.
- **Go** 1.27.4, past GO-2026-6859 in its standard library.

## [0.5.3] — 2026-11-09

A dependency update for two advisories; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **golang.org/x/text** 0.14.0 → 0.43.0: an invalid input could make its
  normalization loop forever
  ([GO-2026-5970](https://pkg.go.dev/vuln/GO-2026-5970)), and a crafted one
  make `secure/precis` panic
  ([GO-2026-6629](https://pkg.go.dev/vuln/GO-2026-6629)).

## [0.5.2] — 2026-11-05

A dependency update; nothing changes for gosidian. The manifest is the
same but for the version.

### Changed
- mcp-go 1.3.0: fixes to how tools' arguments and results are decoded
  and paged.

## [0.5.1] — 2026-10-29

A dependency update; nothing changes for gosidian. The manifest is the
same but for the version.

### Changed
- mcp-go 1.2.1.

## [0.5.0] — 2026-10-24

The answer as it comes: with gosidian 2.111, the text of the bot's
pipeline shows while the model writes it. With an older gosidian, or a
pipeline without a streaming node, the answer comes whole as before. The
manifest is the same but for the version.

### Added
- **Streaming**: `POST /api/bots/<bot>/messages` with `Accept:
  text/event-stream` starts the pipeline asking gosidian for its events
  and passes on `delta` and `reset` (only the text: no node nor run of the
  pipeline), then `answer`, the JSON answer, or `error`, with the status
  the JSON answer would have had. A new node writing starts the text over.
  Without that `Accept` the answer is JSON, as before.
- **The widget** asks for the stream and draws the text as it comes, once
  a frame at most, without the lines that are only a mark in brackets
  (`[img:3]`) nor a mark still open; the answer takes its place. An answer
  cut short keeps what arrived, grey, with the reason and «Riprova».

## [0.4.1] — 2026-10-17

The widget built with TypeScript 7; nothing changes for gosidian nor for a
page that holds the widget: `chat.js` is the same, byte for byte. The
manifest is the same but for the version.

### Changed
- TypeScript 7.0.2 builds the widget. TypeScript 7 has no module `none`
  and wants `rootDir` along with `outDir`: the widget, a script with no
  imports, is built with module `preserve` and `rootDir` `src`.

## [0.4.0] — 2026-10-17

Images in place in an answer, and the bots back at once after a restart.
A bot's pipeline marks where an image goes with a line `[img:n]`
(gosidian 2.94 numbers the images of a section, `note.sections` with
`media_numbers`); gosidian 2.94 asks `chat_bots`, and with 2.93 the bots
come back within five minutes as before. The manifest changes (the tool
`chat_bots`), and the owner accepts it again.

### Added
- **Images in place**: a line `[img:n]` of an
  answer shows the image of `images` with that `n` there, as wide as the
  answer; `more_images` fold under «Altre immagini»; a source with its
  `text` opens with a click, its `images` in place. Any image opens large
  with a click, and closes with a click or Esc. Headings show bold, and a
  numbered list an image broke goes on with its numbers.
- `chat_bots` (read): the bots the plugin has, and when it started.
  gosidian 2.94 asks it every 30 seconds, and hands the bots again at once
  after a restart instead of up to five minutes later.
- `CHAT_IMAGES_PER_CALL` (40): the images one call of the node `images`
  hands; it was a constant of 20.

### Changed
- The same image handed again keeps its address and one copy in memory,
  kept for another `CHAT_IMAGES_TTL`: the screenshots of a section come
  back with each answer that cites it.

## [0.3.0] — 2026-10-16

Images in an answer, a person and a day. The button for a person and the
day follow the bot's note in gosidian 2.93 (`handoff`, `dates`); with
gosidian 2.92 the chat works as before, without them.

### Added
- **Images in an answer**: the node `images` (tool `chat_images`) takes
  images by reference from a bot's pipeline, checks them (size, SHA-256,
  png, jpeg, gif or webp by their bytes) and serves them at
  `/api/bots/<bot>/images/<id>`, a random address, for as long as
  `CHAT_IMAGES_TTL`; `CHAT_IMAGE_MAX_BYTES` and `CHAT_IMAGES_MAX_BYTES`
  cap them. The widget shows them under the answer.
- **A person** (gosidian 2.93, the note's `handoff`): a button in the
  widget, also after an answer that found nothing, and
  `POST /api/bots/<bot>/handoff` (`message`, `contact`), which starts the
  bot's pipeline with `kind: handoff` and the conversation.
- **A day** (the note's `dates`): a field in the widget, `as_of` in a
  message, passed to the pipeline.

### Changed
- Scopes nest up to six levels (they did three), as gosidian's
  `folders.levels`.
- The widget folds the scopes and the day under a line that says what is
  chosen, and takes the plugin's images from where its script came from
  (a tunnel, a LAN address), not from `CHAT_PUBLIC_URL`.

### Fixed
- The widget sends a message without a `<form>`, on a click or Enter: in
  a frame sandboxed without `allow-forms`, as gosidian's note of a bot
  frames it, the browser dropped the submit and nothing was sent.

## [0.2.0] — 2026-10-16

The scopes of a bot may nest: gosidian 2.92 makes them of a folder's tree
(a note's `folders`). A bot with a flat list of scopes works as before,
with gosidian 2.91 too.

### Added
- **Nested scopes** (gosidian's scopes from folders): a scope may have
  `children`, at most three levels deep, and `chat_configure` takes
  `scope_labels`, what the chat calls each level. The API gives the tree
  (without the filters) and `scope_labels`; a message names a scope at any
  depth. The widget shows nested scopes as a select per level, a flat
  list as boxes as before.

## [0.1.0] — 2026-10-16

The first version: the bots of gosidian's notes `type: chat` (gosidian
2.91), as a widget for any page and as a page of their own.

### Added
- **The tools `chat_configure` and `chat_remove`**, which gosidian calls
  for its notes `type: chat`: a bot, its scopes, who may chat, its limits
  and the run token of its pipeline. The bots live in memory, their
  secrets with them; gosidian hands them again every five minutes.
- **The API of a bot**: its title and scopes (`GET /api/bots/<bot>`), a
  message (`POST /api/bots/<bot>/messages`), which starts the bot's
  pipeline and gives back its answer, its sources with their links, and
  the turn's id, and a rating of an answer from -10 to 10, with a comment
  (`POST /api/bots/<bot>/ratings`).
- **Who may chat**: gosidian's users with the token gosidian signs, a
  site's users with a token the site signs (JWT, HS256), the pages of a
  site with its key from its origins (CORS), or anyone.
- **Conversations** kept by the plugin, not by the page: the pipeline
  gets the turns before (`CHAT_MAX_HISTORY`), and a rating names an answer
  of the same conversation. A conversation is its owner's: another token,
  key or address naming it gets a new one.
- **Limits**: messages a minute and in a conversation, characters of a
  message (the bot's `limits`, else `CHAT_PER_MINUTE`, `CHAT_PER_SESSION`,
  `CHAT_MAX_MESSAGE`), and messages a minute of one address
  (`CHAT_IP_PER_MINUTE`).
- **The widget** `chat.js`, without a framework, in a shadow root: the
  answers escaped and then marked (bold, code, lists, http links,
  citations), the sources, the scopes to choose, the ratings (👍, 👎, or
  from -10 to 10 with a comment), light and dark.
- **A page per bot**, `/embed/<bot>`, which gosidian shows in the bot's
  note: the token in its fragment, a strict Content-Security-Policy, and
  only gosidian may frame it, at its public address and at those
  `CHAT_FRAME_ANCESTORS` adds.
