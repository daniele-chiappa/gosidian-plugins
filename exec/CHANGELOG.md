# Changelog: gosidian-exec

The changes of the `exec` plugin, newest first. A tag `exec/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-exec:X.Y.Z`, and its release
notes are its section here.

## [0.2.0] — 2026-12-26

The manifest changes: accept it again (`gosidian plugin show exec`, then
`gosidian plugin accept exec <sha>`).

### Changed
- **The manifest says how many steps run at once** (`max_concurrent` of the
  node `run`, as many as `EXEC_WORKERS`): gosidian, 2.165 or later, queues
  the others, where their time does not run. They waited in the plugin, and
  a step could reach its node's `timeout` before it started. From now on
  another `EXEC_WORKERS` is another manifest, to accept again.

### Security
- **A repository's `url` with a password or a token in it is refused**
  (`https://user:password@…`, a token as the user name of an `https://`
  one, `ssh://git:password@…`): git wrote it in the repository's
  configuration, which the step reads. A step on that repository fails
  before anything runs, with an error that says what to do and does not
  repeat the credentials; the plugin says it at its start too, and the
  other steps run. **If a preset has one, move that repository to SSH**,
  with a deploy key in `key_file` and the host's keys in `known_hosts`,
  and change the password or the token. `git@host:…` and
  `ssh://git@host/…` are as before.

## [0.1.13] — 2026-12-26

What a review of the code found, and hono at the version that fixes its
latest advisory. The manifest is the same but for the version.

### Security
- What a step leaves in `/tmp`, `/var/tmp` and `/dev/shm`, which the
  steps of every project see, is removed at its end.
- **hono** 4.13.18 → 4.13.26, which the MCP SDK brings in
  (GHSA-fchq-xxfc-3c5m, CVE-2026-154431, low): its AWS Lambda adapters put
  the `Host` header into the request URL without a check. The plugin does
  not use them: hono is there for the SDK's HTTP transport only.

### Fixed
- A file that cannot be written (a full disk), of the step's or of what a
  host sends back, fails its step, with the reason, and no longer stops the
  plugin and every other step.
- Files and folders a script made for itself alone (modes 0600 and 0700, as
  `mktemp` makes them) are given back: they failed the step with an
  internal error.
- `repo` with a `depth` finds every branch and tag, not the default
  branch's alone.
- A git command stopped at its limit, or by a canceled call, ends with what
  it started (its ssh), and the commands after it no longer run.

## [0.1.12] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r34 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.

## [0.1.11] — 2026-12-17

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **SQLite** 3.54.1-r0 → 3.54.1-r1, the library Python links
  (CVE-2026-119586, high): the flaw is in the `sqlite3` command's
  `.recover`, and the image does not have that command.
- **BusyBox** 1.37.0-r32 → 1.37.0-r34 (CVE-2026-38753 and CVE-2026-38754,
  low): a crafted script could crash its `awk` or its `ash`.

## [0.1.10] — 2026-12-14

The image built again with Go 1.27.5, for its security fixes; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **Go** 1.27.4 → 1.27.5, the toolchain of the steps (a project's `go
  build`, `go test`): GO-2026-7037 and GO-2026-7039 (allocations and
  memory in the parsing of media types and of `mime/multipart`'s headers),
  GO-2026-7038 (`encoding/json`'s memory on errors), GO-2026-7049 (an
  HTTPS proxy's HTTP/2 connection pooled under the target's authority),
  GO-2026-7051 (CPU in IDNA) and GO-2026-7052 (CPU in
  `httputil.ReverseProxy` with many trailers). The Dockerfile names
  `golang:1.27.5-alpine3.24`, on the Alpine of node's image, instead of
  `golang:1.27.4-alpine` (`golang:1.27-alpine` moved to 1.27.5 on
  2026-12-08, and to Alpine 3.25 with it); Dependabot moves it after its
  two weeks.

## [0.1.9] — 2026-12-13

The image built again from its bases, with Alpine's security fixes, and
Go named by its patch release; nothing changes in the code or for
gosidian. The manifest is the same but for the version.

### Security
- **Python** 3.14.10-r2 → 3.14.11-r0 (CVE-2026-119170, high), the Python
  of the steps, and **SQLite** 3.53.4-r0 → 3.54.1-r0 (CVE-2026-119373,
  CVE-2026-119374 and CVE-2026-119379, high), which it links, with
  **apk-tools** 3.0.12 and **libffi** 3.8.3: the image takes the Alpine
  repository's packages as they are when it is built.

### Changed
- **Go**, the toolchain of the steps, stays 1.27.4: the Dockerfile names
  `golang:1.27.4-alpine` instead of `golang:1.27-alpine`, which became
  Go 1.27.5 on 2026-12-08; Dependabot moves it after its two weeks.

## [0.1.8] — 2026-12-07

The MCP SDK's patch release; nothing changes for gosidian. The
manifest is the same but for the version.

### Changed
- **@modelcontextprotocol/sdk** 1.32.1 → 1.32.2.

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
- **Node** 24.23.0 → 24.22.3, for the plugin and the projects it runs: the
  Dockerfile names `node:24.22.3-alpine` instead of `node:24-alpine`, which
  follows Node's latest release (24.23.0 came out on 2026-11-30);
  Dependabot proposes the next one after its two weeks.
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

## [0.1.3] — 2026-11-16

The image built again from its bases as they are now; nothing changes in
the code or for gosidian. The manifest is the same but for the version.

### Security
- **git** 2.54.0 → 2.54.1 (CVE-2026-105437, high), from Alpine, which the
  sandbox runs for a script's repository.
- **Go** 1.27.4, the sandbox's toolchain from `golang:1.27-alpine`, past
  GO-2026-6859 in its standard library.

## [0.1.2] — 2026-11-05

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

## [0.1.1] — 2026-10-29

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

## [0.1.0] — 2026-10-20

The first release: a node `run` that runs a script or a command and keeps
`command-run/1`, the contract of gosidian's command nodes (gosidian 2.100.1,
`docs/plugins.md`, "Command nodes"), for the gate of a team of agents (the
tests and the build of a branch an agent pushed) and the operations on a
server.

### Added
- **The node `run`**: `script` (the preset's shell, `-e`) or `command` (a
  list, no shell); `target`; `files` by reference, in `in/`, checked by
  size and SHA-256; `repo`, a repository of the preset at a branch, a tag
  or a commit, in `repo/`, never committed; `env`, the node's variables
  (not `PATH`, `HOME`, `LD_*`, `GIT_*`, `PYTHON*` and the others the
  plugin or a shell's start reads); `timeout`; `output_limit`;
  `fail_on_error` (default true: an exit code other than 0, a signal or
  the timeout fails the node; false: the pipeline reads `exit_code`); and
  in the sandbox `processes`, `file_size`, `cpu_seconds`. The output:
  `exit_code`, `signal`, `timed_out`, the end of `stdout` and `stderr`,
  `truncated`, `seconds`, `repo` with the commit it ran on, `target`,
  `executor`, and the files of `out/` as attachments.
- **The sandbox** (`target: local`): an image with git, Node 24, Go 1.27,
  Python 3 with pip, make and a C/C++ compiler. A step runs as the user of
  its slot (`exec1` to `exec8`), in a folder only its slot's group may
  enter, with an environment of the plugin's (no variable of the
  server's), within `ulimit -u`, `-f` and `-t` it cannot raise, and the
  timeout: SIGTERM to its processes, SIGKILL 3 seconds later, sent as the
  slot's user. When it ends, every process of that user is stopped and its
  folder removed.
- **The hosts** (`target: <host>`): a closed list in the preset, reached
  over SSH with a key of the plugin's (a file only root reads) and pinned
  host keys. A step's folder is made in the host's workdir (a folder of
  the user's, not a link), its files sent and brought back as tars (the
  members checked, links skipped), the script run with the host's shell
  within `timeout -s KILL` when the host has it, else within the server's
  time; what it left running is stopped, and its folder removed. A host
  key that is not the pinned one fails the node.
- **The preset**: `shell`, `limits` (`default`, `max`), `env`, `network`
  (declared in the manifest, enforced by the container), `repos`
  (agent-kit's), `hosts`, and `cache`: `none` (the default) or `project`,
  a folder per project in a volume, whose name a step of another project
  cannot know.
- **The image** `ghcr.io/daniele-chiappa/gosidian-exec`, amd64, and a
  separation test of it as in production: the slots' users apart, no
  secret in a step's reach, a fork bomb and a file beyond its size
  stopped, the toolchains as a slot's user, a repository at a tag, and a
  host over SSH against a throwaway sshd.