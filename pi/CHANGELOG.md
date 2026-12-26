# Changelog: gosidian-pi

The changes of the `pi` plugin, newest first. A tag `pi/vX.Y.Z` publishes
`ghcr.io/daniele-chiappa/gosidian-pi:X.Y.Z`, and its release notes are its
section here.

## [0.5.0] — 2026-12-26

The manifest is the same but for the version.

### Security
- **A repository's `url` with a password or a token in it is refused**
  (`https://user:password@…`, a token as the user name of an `https://`
  one, `ssh://git:password@…`): git wrote it in the repository's
  configuration, which the agent reads. A step on that repository fails
  before anything runs, with an error that says what to do and does not
  repeat the credentials; the plugin says it at its start too, and the
  other steps run. **If a preset has one, move that repository to SSH**,
  with a deploy key in `key_file` and the host's keys in `known_hosts`,
  and change the password or the token. `git@host:…` and
  `ssh://git@host/…` are as before. The same holds for `pr.api`, whose
  token goes in `pr.token_file`.

### Changed
- The README says which tokens are not counted: those of an answer cut
  short, when the provider tells them only at the end.

## [0.4.10] — 2026-12-26

What a review of the code found, and hono at the version that fixes its
latest advisory. The manifest is the same but for the version.

`PI_GID` is now the first slot's group, as `PI_UID` is the first slot's
user.

### Security
- **The server's git no longer enters a repository the agent made in a
  submodule's folder**: what that repository's settings named ran as the
  server when the step's work was committed.
- **The proxy forwards the chat completions of the step's model alone**: a
  step's token opened the endpoint's other paths and models, with the
  preset's key.
- **Each slot has a group of its own**, and a step's folder lets in its
  slot alone: with `PI_WORKERS` above 1, a step could read the files of
  another one running beside it.
- What a step leaves in `/tmp`, `/var/tmp` and `/dev/shm`, which the
  steps of every project see, is removed at its end.
- **hono** 4.13.18 → 4.13.26, which the MCP SDK brings in
  (GHSA-fchq-xxfc-3c5m, CVE-2026-154431, low): its AWS Lambda adapters put
  the `Host` header into the request URL without a check. The plugin does
  not use them: hono is there for the SDK's HTTP transport only.

### Fixed
- pi ending before it had read a long prompt, or a file that could not be
  written (a full disk), stopped the plugin and every other step: now they
  fail their step, with the reason.
- A process the agent leaves running with its output open no longer keeps
  the step going past its limits.
- Files and folders the agent made for itself alone (modes 0600 and 0700,
  as `mktemp` makes them) are given back and committed; one it left
  unreadable no longer fails a step that went well, nor stays on disk.
- A step whose commit fails says what it spent, so the run counts it.
- `output.schema` with an `$id`: a second step with the same one was
  refused until the plugin restarted.
- A git command stopped at its limit, or by a canceled call, ends with what
  it started (its ssh), and the commands after it no longer run.

## [0.4.9] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r34 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.

## [0.4.8] — 2026-12-17

minimatch and semver at versions that fix their latest advisories, and
Node named by its patch release. Nothing changes in the plugin's code or for gosidian.
The manifest is the same but for the version.

### Security
- **minimatch** 11.0.9 → 11.0.10
  ([GHSA-3924-r96c-gp9w](https://github.com/advisories/GHSA-3924-r96c-gp9w),
  low), which pi brings: a `__proto__` key in the options of one match
  could change how later ones read the same pattern. The override in
  package.json takes 11.0.10, the latest over two weeks old.
- **semver** 7.8.5 → 7.8.6
  ([GHSA-rfgr-cjwv-66j6](https://github.com/advisories/GHSA-rfgr-cjwv-66j6),
  moderate), which pi brings too: a crafted version range took very long to
  read. It is an override as well.
- **BusyBox** 1.37.0-r32 → 1.37.0-r34 (CVE-2026-38753 and CVE-2026-38754,
  low), as the image is built again on Alpine's packages of the day.

### Changed
- **Node** 24.23.0 → 24.22.3: the Dockerfile names `node:24.22.3-alpine`
  instead of `node:24-alpine`, which follows Node's latest release (24.23.0
  came out on 2026-11-30, and 0.4.7 took it); Dependabot proposes the next
  one after its two weeks.
- `scripts/test.sh` and the separation test, and the CI, take the Node of
  the Dockerfile: the tests run on the Node the image ships.

## [0.4.7] — 2026-12-02

minimatch at a version that fixes its advisories, and the MCP SDK's
patch release. Nothing changes in the plugin's code or for gosidian. The
manifest is the same but for the version.

### Security
- **minimatch** 11.0.3 → 11.0.9
  ([GHSA-cf2h-pxjq-68xw](https://github.com/advisories/GHSA-cf2h-pxjq-68xw),
  high; [GHSA-hqmv-qgp3-jx75](https://github.com/advisories/GHSA-hqmv-qgp3-jx75)
  and [GHSA-c859-jr93-m5j4](https://github.com/advisories/GHSA-c859-jr93-m5j4),
  moderate), which pi brings: a long wildcard pattern took quadratic time
  to compile. pi 1.5.2 pins 11.0.3, so an override in package.json takes
  11.0.9, the latest over two weeks old.

### Changed
- **@modelcontextprotocol/sdk** 1.32.1 → 1.32.2.

## [0.4.6] — 2026-12-01

cross-spawn at a version that fixes its advisory, and pi 1.5.2, whose
minimatch fixes its own: 0.4.5, with pi 1.5.2 alone, was not published.
Nothing changes in the plugin's code or for gosidian. The manifest is the
same but for the version.

### Security
- **cross-spawn** 7.0.6 → 7.1.2
  ([GHSA-ghv9-86vm-4v8m](https://github.com/advisories/GHSA-ghv9-86vm-4v8m),
  critical), which pi, its MCP adapter and the MCP SDK bring: on Windows,
  an argument passed to a batch file through `cmd.exe` could break out of
  its quotes and run other commands. The plugin runs only in its Linux
  image, where cross-spawn hands the command to Node unchanged; the fix
  comes out at once all the same. pi pins 7.0.6 (up to 1.7.0), so an
  override in package.json takes 7.1.2.
- **minimatch** 10.2.6 → 11.0.3
  ([GHSA-g3hv-75wg-m249](https://github.com/advisories/GHSA-g3hv-75wg-m249),
  medium), which pi brings: a pattern of many brace groups expanded into
  an amplified set of parts. 10.x has no fix; pi takes 11 from 1.5.0.

### Changed
- **pi** (`@earendil-works/pi-coding-agent`) 1.1.0 → 1.5.2. Its breaking
  changes are for extensions, themes and the SDK, which the plugin does
  not use (`--no-extensions`). An OpenAI-compatible endpoint no longer
  gets `"tools": []` once a step's tools are off, which vLLM 0.20 and
  later refused.
- **undici** 8.12.2 → 8.12.3, now pinned by pi itself: the override of
  0.3.4 is gone.
- 211 Node packages in the image, 234 before (THIRD_PARTY_NOTICES.md).

### Known limits
- crossbeam-channel, crossbeam-epoch, memmap2 and anyhow, inside
  Alpine's ripgrep and fd, keep their advisories until Alpine builds
  those tools again.

## [0.4.5] — 2026-11-30

Tagged but not published: pi 1.5.2 came out with 0.4.6, above.

## [0.4.4] — 2026-11-30

hono and its Node server at versions that fix their advisories; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **@hono/node-server** 2.1.4 → 2.1.7 and **hono** 4.13.13 → 4.13.18, which the
  MCP SDK brings: two advisories of the server (GHSA-jpvv-r467-5p4w,
  GHSA-qv5m-9pm6-hqp3, moderate) and five of hono (GHSA-4m76-xfj5-7975,
  GHSA-h7mg-cq63-vhpq, GHSA-46wx-v44x-9hh2, GHSA-4h7h-rv7c-7m2v,
  moderate; GHSA-3gg2-335m-rxc6, low). The plugin reaches only the
  server's conversion of Node's requests, through the SDK's HTTP
  transport; hono's router, middleware and helpers are not used.

## [0.4.3] — 2026-11-23

### Changed
- **The run says how many steps it bears at once** (`max_concurrent` on
  the node `run`, as many as `PI_WORKERS`), and its `pr` takes no worker's place. gosidian
  2.165.0 and later queue the other steps itself, where
  their time does not run; before, they waited inside the plugin while
  gosidian's timeout of the call ran. The manifest changes: accept it
  again. An older gosidian ignores the field.

### Security
- **zlib** 1.3.2-r1 → 1.4-r0 (CVE-2026-4738) and **OpenSSL** 3.5.9-r0 →
  3.5.9-r1 (five Alpine advisories): the Dockerfile runs `apk upgrade`,
  since `node:24-alpine` lags the repository's fixes.

## [0.4.2] — 2026-11-16

### Added
- **A step that waits for a limit says so** (`wait` in the error's
  structured content, agent-run/1): A provider's error that is a limit (402, 429, 529; 403 or 503 that name a limit, a quota, a key's limit) carries it, with the time it resets when the error says it.
  gosidian (from 2.160.0) holds such a step of a
  team's task and tries again later in the same attempt, where it failed
  the task's attempt before; an older gosidian reads the error as before.
  The manifest does not change.

## [0.4.1] — 2026-11-05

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

## [0.4.0] — 2026-10-29

For gosidian's teams of agents: a step may continue the branch
of an earlier one, so that a task's attempt sent back starts from the work
it did. A preset of 0.3 works as it is; the node's `repo` gains `resume`,
and the run's `repo` the field `resumed`.

### Added
- **`resume`** in the node's `repo`: the step continues `branch`, which an
  earlier step pushed. The work tree has its files as that step left
  them, the commit goes on top of its commits, and the push stays a
  fast-forward; `files`, `insertions` and `deletions` are then the
  branch's since `base`, the earlier steps' with this one's, which a pull
  request shows. A branch that is not there any more starts from `base`,
  as without `resume`, and the agent is told so. The output's
  `repo.resumed` says which.
- The system prompt of a resumed step says that the branch holds an
  earlier attempt's work, and to fix what went wrong rather than start
  again.

## [0.3.4] — 2026-10-29

undici 8.12.2 for three advisories; nothing changes for gosidian. The
manifest is the same but for the version.

### Security
- **undici** 8.10.2 → 8.12.2, which pi installs as the process's `fetch`:
  its calls to the model endpoint go through it.
  [GHSA-xjj6-f33q-929c](https://github.com/advisories/GHSA-xjj6-f33q-929c)
  (high: an answer with too many content encodings stopped the process),
  [GHSA-4qv8-2p9j-2685](https://github.com/advisories/GHSA-4qv8-2p9j-2685)
  (medium: the EventSource parser's memory) and
  [GHSA-f72v-6w45-q472](https://github.com/advisories/GHSA-f72v-6w45-q472)
  (medium: Subresource Integrity). pi 1.1.0 pins undici 8.10.2, so the
  plugin's `package.json` overrides it.

## [0.3.3] — 2026-10-26

pi 1.1.0, and dependency updates for an advisory; nothing changes for
gosidian. The manifest is the same but for the version.

### Security
- **zod** 4.6.5 → 4.6.6 ([GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5),
  high), through which the MCP SDK checks the tools' arguments.

### Changed
- **pi** (`@earendil-works/pi-coding-agent`) 1.0.4 → 1.1.0, alone: none
  of the packages it needs changes. In gosidian's lab a step with files
  and a JSON answer on a local model, and a step that reads and writes
  notes through gosidian's MCP, work as with 1.0.4; the image passes the
  separation test.
- @modelcontextprotocol/sdk 1.32.1, @types/node 24.19.2.

## [0.3.2] — 2026-10-25

From gosidian's fitness pilot, second run (2026-10-25).

### Changed
- **The workspace says where the vault's notes go**: a step that writes
  no file but has gosidian's MCP in writing is told that the notes the
  task asks for go into the vault with its tools (`memory_create`,
  `memory_update`, `memory_edit`), in a section `## gosidian`; with the
  MCP in reading, that it cannot change them. Before, nothing said so.

### Fixed
- **A step that fails after the agent ran says what it spent**: the
  error's structured content holds its `usage` (with `total_tokens`) and,
  when known, its `cost`, so gosidian (2.117.0 and later) counts it in the
  task and in the team's budget. A step stopped at `max_tokens` used to
  cost nothing there; in the pilot two such steps spent 6.2 M tokens.

## [0.3.1] — 2026-10-25

The step's tokens: `max_tokens` counts the four kinds together, cache reads
included, and an agent that reads long notes for 40 turns spends a few
millions. In gosidian's fitness pilot the agents that read the WHO
guidelines stopped at 300,000 in seven turns.

### Changed
- **The limits' token defaults**: 3,000,000 a step (was 300,000) and at
  most 6,000,000 (was 2,000,000). A preset that sets them keeps its own;
  `max_cost` stays the step's real bound.

## [0.3.0] — 2026-10-24

For gosidian's teams of agents: the run says which files a step changed,
and a new node, `pr`, merges or closes the pull request a step opened. A
preset of 0.2 works as it is; the manifest gains `pr` for a preset whose
repositories have pull requests, and the run's `repo` the field `files`.

### Added
- **The node `pr`** (a preset with a repository that has `pr`): merges
  (`action: merge`; `style` `merge`, `rebase` or `squash`, Gitea's `Do`;
  `title` and `message` of the merge commit) or closes (`action: close`)
  a pull request of a repository of the preset, named by its `number` or
  its `url` (the run's `repo.pr_url`), with the preset's token, then
  deletes its branch (`delete_branch`, true by default). Only a pull
  request a step opened: of the repository itself (the URL of another
  fails) and from a branch under the preset's prefix, checked before
  anything changes; a protected branch is never deleted. A merge or a
  close done already is no error, so a retry finds the pull request as it
  is. Gitea's refusals (405, not mergeable; 409, a conflict) fail the node
  with their status. Output: `repo`, `number`, `url`, `action`, `branch`,
  `merged`, `closed`, `sha` (the merge commit), `branch_deleted`, `note`.
  The node needs no files and no MCP, and the manifest's
  `permissions.network` already lists the pull requests' API.
- **The files a step changed**: the run's `repo.files`, the paths in the
  repository of the files the commit added, modified or deleted (a
  renamed file as its old path and its new one), sorted; empty when
  nothing changed. `changed` stays their count.

### Changed
- A pull request that cannot reach Gitea (the network, the time limit)
  fails the step with that reason, after the repository's name, instead
  of an internal error.

## [0.2.1] — 2026-10-20

A fix: a step's limits and the call's cancellation stop pi at once.
Nothing else changes for gosidian; the manifest is the same but for the
version.

### Fixed
- **A step's limits and the call's cancellation stop pi**: `max_seconds`,
  `max_turns`, `max_tokens`, `max_cost` and a canceled call sent their
  signal from the server, root without `CAP_KILL`, which may not signal
  the slot's user: the signal failed, and pi ran on until it ended by
  itself; only the end of the step stopped what was left. The server now
  sends it as the slot's user (agent-kit's `signal.ts`), so pi stops at
  the limit. A call canceled between two runs of pi (a retry for the
  JSON) stops the second at once. The separation test runs a step whose
  bash sleeps past its `max_seconds`.

## [0.2.0] — 2026-10-20

The run node keeps gosidian's common contract of the agents, `agent-run/1`:
the settings and output of [claude](../claude) too, so a pipeline picks an
executor without learning it. A step may work on a repository of the
preset, and use gosidian's MCP with a token of the call. A preset of 0.1
works as it is; the run's output changes in one field (below).

### Added
- **The contract `agent-run/1`** (the node `run` declares it): the setting
  `effort`, pi's thinking level by the contract's name, and `access`
  (`read`: read, grep, find, ls; `edit`: also edit, write; `exec`: also
  bash; the tools of the level the preset allows, which `tools` narrows; a
  level whose own tools the preset allows none of fails the node, naming
  them); the output's `cost` (pi's sum at the preset's prices) and
  `cost_source` (`agent`, or `none` for a model without prices), and
  `executor` (the plugin and pi, with their versions). A preset names its
  default level `effort` too.
- **Repositories**: a preset's `repos`, the closed list a step may work
  on (URL, deploy key and pinned host keys over SSH, base branch, the
  prefix of the steps' branches, the protected ones, the author, the
  limits, pull requests on Gitea), and the node's `repo` (`name`, `base`,
  `branch`, `push`, `pr`). The server clones the repository into `repo/`
  on a branch of the step's own (`agent/<run>-<step>`), the agent edits its
  files, and when the step ends well the server commits what changed (the
  preset and the task's first line, the answer, gosidian's project and
  run), pushes the branch and opens the pull request; the output's `repo`
  says what. The agent reads neither the deploy key nor anything it could
  push with, and cannot write the git folder, move `repo/`, commit or
  push; a hard link, a file that is not a plain one, or more files or bytes
  than the preset allows commit nothing, and a step that fails commits
  nothing. The manifest lists the repositories' hosts in
  `permissions.network`. The image has git and openssh-client.
- **gosidian's MCP**: a preset's `mcp` (`read`, `write`) makes the node
  `mcp: true` and asks for `permissions.mcp`; the node's `mcp` (`none`,
  `read`, `write`) has pi reach gosidian's MCP over streamable HTTP with
  the token gosidian hands for the call (`gosidian/mcp_url`,
  `gosidian/mcp_token` in its `_meta`). pi loads its built-in MCP
  extension alone, with gosidian's tools declared as its own
  (`mcp__gosidian__<tool>`) and no codemode. The token is only in pi's
  environment, which `mcp.json` names, never in its arguments or a file;
  the plugin checks that gosidian takes it before pi starts. The output's
  `mcp` gives the level and the endpoint.
- `scripts/test.sh`: the type check and the tests in a throwaway
  node:24-alpine, with git. The separation test also runs a step with
  gosidian's MCP and two on a repository, on a git server over SSH.

### Changed
- **The run's `model` is an object**, `{name, id, endpoint}`: it was the
  model's name, a string, which is now `model.name`; `endpoint` is the
  host of the preset's endpoint.
- pi's folder for a step is sticky, and its files (the model, the
  settings, gosidian's MCP) are the server's: the agent cannot change
  them, which a JSON retry would read again. The working folder is sticky
  too.

### Deprecated
- `thinking`, in the node's settings and in the preset: it is `effort`
  now, and still read in 0.2.
- `usage.cost` in the run's output: it is `cost` now, and still given in
  0.2.

## [0.1.2] — 2026-10-17

Dependency updates; nothing changes for gosidian. The manifest is the same
but for the version.

### Changed
- @modelcontextprotocol/sdk 1.32.0.
- @types/node 24.19.1: Node's types stay on the image's Node, 24, and
  Dependabot leaves their majors alone.

## [0.1.1] — 2026-10-12

The first public release: 0.1.0 with the MCP SDK's fix. Needs gosidian
2.81 or later, and 2.85 for a list of files and the run's token budget.

### Security
- **@modelcontextprotocol/sdk** to 1.31.0
  ([GHSA-6qxp-vccf-f47h](https://github.com/advisories/GHSA-6qxp-vccf-f47h):
  the SDK's OAuth client could send credentials to an authorization server
  an MCP server chose). The plugin uses the SDK as a server, without OAuth,
  and runs pi without MCP; it should not ship it anyway.

## [0.1.0] — 2026-10-12

A pi agent (pi.dev 1.0.4) as a node of gosidian's pipelines; not
published.

### Added
- **The run node**: a prompt, a system prompt (added or in place of pi's),
  a model of the preset, the thinking level, the temperature, the files of
  the project (by reference, a list too), the tools within the preset's;
  the answer as text or JSON, the files the agent writes in `out/` given
  back as attachments, the usage and cost.
- **One container, one agent**: a preset names the endpoint (any
  OpenAI-compatible API) and its key, the models with their prices,
  sampling and request body, the tools it may use, and the limits of a
  step. Two examples: `pi-locale` (llama.cpp, Qwen3.8-27B at 3 bits) and
  `pi-openrouter`.
- **Limits**: turns, seconds, tokens (and the run's `max_llm_tokens`),
  dollars; pi is stopped at the first one reached.
- **JSON answers**: checked against a JSON Schema, with turns that ask the
  agent to fix them.
- **`inline_files`**: the text files in the prompt too, for a model that
  does not read them with its tools.
- **Security**: the endpoint's key stays in a proxy of the plugin; pi runs
  as another user, who reads neither the key nor the server's
  environment; the processes a step leaves are stopped; only regular files
  come back. `scripts/separation-test.sh` checks it on the image.