# Changelog: gosidian-office

The changes of the `office` plugin, newest first. A tag `office/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-office:X.Y.Z`, and its release
notes are its section here.

## [0.2.2] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **Emptying a guide, model, effort or executor a role has from its
  profile** left the field empty, as if the role had none, and changed
  nothing: an empty field takes the role's own away, and the profile's
  holds. The value now comes back in the field at once, and a message under
  it says which profile it is in, to change it there or to write another
  for the role; a screen reader hears it, and finds it as the field's
  description. Emptying one the role wrote over its profile's still gives
  the profile's back, and says so too.
- **Choosing the executor's default access, or every plugin of the
  project, over the access or the tools of a role's profile** looked as if
  it changed the role, and changed nothing. The profile's choice now comes
  back at once, with the same message beside it. None and a list of tools,
  or another access, are the role's own as before.

## [0.2.1] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- **Unticking the last skill a role has from its profile** did nothing:
  the box went empty and the team stayed as it was. The change now writes
  `skills: []` in the role, none, as unticking the last sub-agent does;
  **Use the profile's** takes it back. It needs gosidian after 2.196.1: on
  an earlier one the draft counts the change and the skills stay.

## [0.2.0] — 2026-12-24

### Added
- **A role's sub-agents on the map** (gosidian's
  [teams of agents](https://github.com/daniele-chiappa/gosidian/blob/main/docs/agents.md#sub-agents)):
  the panel of a role lists the agent notes it names, each a button that
  opens it, with what gosidian says is wrong with them, in its words: a
  note that is missing or no agent, an executor that takes none, tools it
  does not give, a guide that does not fit. **Edit** ticks them among the
  project's agent notes, and unticking the last of a profile's writes
  `agents: []`. The list to choose from and the problems need
  gosidian 2.196.0 or later.

## [0.1.5] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.1.4] — 2026-12-14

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

## [0.1.3] — 2026-12-07

mcp-go 1.6.0 and the modules of the week; nothing changes for gosidian.
The manifest is the same but for the version.

### Security
- **mcp-go** 1.3.0 → 1.6.0 (GO-2026-6911): its default HTTP clients
  followed a cross-origin redirect with their headers and tokens. The
  plugin uses mcp-go's server alone, no client; the fix comes all the
  same.

### Changed
- **A request to `/mcp` over 4 MiB is refused 413**, mcp-go's bound since
  1.5: the plugin's one tool is its manifest. It was read whole before.
- **vite** 8.3.5 → 8.3.8 and **vitest** 5.1.0 → 5.1.1, the page's build
  and test tools.

## [0.1.2] — 2026-12-03

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r2 → 3.5.10-r0 (CVE-2026-107494, CVE-2026-121482 and
  CVE-2026-84786, high) and **busybox** 1.37.0-r31 → 1.37.0-r32
  (CVE-2026-140044, high): the Dockerfile runs `apk upgrade`, since
  `alpine:3.24` lags the repository's fixes.

### Changed
- The stage that builds the page names `node:24.22.3-alpine` instead of
  `node:24-alpine`, a Node over two weeks old; the page is the same.

## [0.1.1] — 2026-12-01

The image built again from its bases, with the packages of its Alpine
base upgraded; nothing changes in the code or for gosidian. The manifest
is the same but for the version.

### Security
- **OpenSSL** 3.5.9-r1 → 3.5.9-r2 (CVE-2026-107493 and CVE-2026-124709,
  high) and **apk-tools** 3.0.9 → 3.0.11: the Dockerfile runs
  `apk upgrade`, since `alpine:3.24` lags the repository's fixes.

## [0.1.0]

The first version: the office of a team of agents, in a window of
gosidian for the notes `type: team`, which whoever may write the team
changes on the map, and which turns in 3D. It needs gosidian 2.168.0 or
later, and 2.170.0 or later to change a team.

### Added
- **The 3D**: the same office seen by a perspective camera that
  turns around it, to look at. Drag, the wheel, two fingers, the camera's
  buttons and the keys on the view turn it, bring it nearer and back,
  within limits; walls with windows that come down between the camera and
  the office; the offices of the team's rooms behind a glass wall, with
  their people, their labels and a sign. A click on a role, a room's role
  or a character opens its panel, read only; **Edit** goes back to the
  map. Who works works at the desk and who waits for a person turns toward
  the camera, except with `prefers-reduced-motion`. Each browser remembers
  the last view chosen. The characters keep a fourth clip of the pack,
  `interact-left`.
- **The team changed on the map**: **Edit** starts a draft that
  gosidian's window keeps and the server checks at every change; only the
  window's **Save** writes it. The draft's bar (its changes, undo, throw
  away, the block line by line with its problems, the team's fields and
  rooms), the palette of the project's profiles (pressed, or dragged onto
  the map, a role added), the panel of a role as a form (name, profile,
  executor, model, effort, access, review, delegations, folders, tools,
  skills, guide; a profile's values said as such), a role dragged onto
  another to delegate. The problems that keep a draft from being saved,
  each on its role or room and line.
- **The map**: the team as an office seen from above, with an orthographic
  camera tilted to show the faces. A desk per role, the coordinator's at
  the head, the others in rows fitted to the map's shape and to the
  labels' measured widths, so that no two labels meet (a name too long
  for its column ends in an ellipsis, its marker and cost whole); the
  page as tall as its frame, with no scroll of its own;
  each role one of six CC0 characters of Kenney's Mini Characters, the
  same for the same name, its shirt in the role's color, with its name,
  its state and today's cost over it; the delegations as paths along the aisles, an
  arrow at each delegate.
- **Five states**, each a color and a shape: working, waiting for a
  person, held, queued, idle; a legend says them in words.
- **The header**: the team, its coordinator, today's spend against the
  day's budget, the agents at once, the problems of the block with their
  lines; with no team, the problems alone. With the pipelines off, no
  spend and no waits.
- **The panel** of a role: its fields, its open tasks and its agent note,
  each a button that asks gosidian to open it; a button to refresh.
- **The list** of the roles, the keys (Tab, the arrows, Home, End, Enter,
  Esc), the map's summary for screen readers and a live region for the
  changes of state; Italian and English; light and dark.
- **The bridge `office/1`**: `ready`, `refresh` and `open` to gosidian's
  window at its origin only; `team` and `error` taken only from the parent
  frame at that origin.
- **The server**: the page with its CSP (nothing inline), the references
  at `/app/about` with no script, the manifest on `/mcp` with the token,
  `/health` and the `healthcheck` command; the image runs as 65532,
  read-only, with the licenses under `/licenses`.

### Security
- **The image's Alpine packages at their latest fixes** (`apk upgrade`):
  zlib 1.4-r0 (CVE-2026-4738) and OpenSSL 3.5.9-r1, which `alpine:3.24`
  does not have yet.
