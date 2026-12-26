# Changelog: gosidian-claude

The changes of the `claude` plugin, newest first. A tag `claude/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-claude:X.Y.Z`, and its release
notes are its section here.

## [0.7.0] — 2026-12-26

The manifest changes in the description of `usage`: accept it again, as
with every version.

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
- **`usage` gives the steps of the project that calls it alone**: it gave
  those of every project, with their run, model, branch, cost and error.
  gosidian says which project calls, no setting does; a call without one
  gets no steps. The subscription's session and week are given as before.
  A pipeline that draws a dashboard of every project's steps now sees its
  own project's only: run one in each.

## [0.6.1] — 2026-12-26

What a review of the code found, and hono at the version that fixes its
latest advisory. The manifest is the same but for the version.

`CLAUDE_GID` is now the first slot's group, as `CLAUDE_UID` is the first
slot's user.

### Security
- **The server's git no longer enters a repository the agent made in a
  submodule's folder**: what that repository's settings named ran as the
  server when the step's work was committed.
- **`out/` cannot be put in another folder's place**: in a step without a
  repository the server could give back, as the step's files, some that
  only it reads.
- **Each slot has a group of its own**, and a step's folder lets in its
  slot alone: with `CLAUDE_WORKERS` above 1, a step could read and change
  the files of another one running beside it.
- What a step leaves in `/tmp`, `/var/tmp` and `/dev/shm`, which the
  steps of every project see, is removed at its end.
- `steps.json`, the last steps of every project, is readable by the server
  alone.
- **hono** 4.13.18 → 4.13.26, which the MCP SDK brings in
  (GHSA-fchq-xxfc-3c5m, CVE-2026-154431, low): its AWS Lambda adapters put
  the `Host` header into the request URL without a check. The plugin does
  not use them: hono is there for the SDK's HTTP transport only.

### Fixed
- A process the agent leaves running with its output open no longer keeps
  the step going past its limits.
- Files and folders the agent made for itself alone (modes 0600 and 0700,
  as `mktemp` makes them) are given back and committed: they failed the
  step with an internal error.
- A file that cannot be written (a full disk) fails its step, with the
  reason, and no longer stops the plugin and every other step.
- A step whose commit fails says what it spent, so the run counts it.
- An answer of the API cut short counts towards the step's tokens for what
  the API had said of it, its input at least: it counted nothing.
- `output.schema` with an `$id`: a second step with the same one was
  refused until the plugin restarted.
- A git command stopped at its limit, or by a canceled call, ends with what
  it started (its ssh), and the commands after it no longer run.

## [0.6.0] — 2026-12-24

The manifest changes: `run` takes `agents` and gives it back, `version`
gives `update_failed` and `failed_update`, and its SHA is another, to
accept.

### Added
- **Sub-agents** (`run`'s `agents`): the agent may hand pieces of the work
  to agents with a context of their own. gosidian writes them from the
  agent notes a team's role names. A sub-agent has never more than the
  step: its tools within the step's, the same MCP token, the step's model;
  its time, tokens and cost count in the step's. The output's `agents` says
  the tools each had and how many times it was started. Their definitions
  stay outside the repository, whose `.claude/agents` is neither changed
  nor read. They need Claude Code 2.1.281 or later.
- **An update of Claude Code that fails is told, and tried again**: the
  plugin stays on the version it has and the steps run as before.
  `<agent>.version` gives `update_failed` and `failed_update`: what failed
  (the update, or only the check of the registry), why in one line, since
  when, the tries and the next one. The plugin tries the same update again a
  minute later, then after twice the time each try, up to
  `CLAUDE_RETRY_MAX_MINUTES` (new, 60; the first install, the only one it
  tried again before, waited 30 at most). The failure is in the volume, so a
  restart goes on from it.

### Changed
- With no version installed a step is refused at once, with the reason and
  the time of the next try, instead of downloading again for each step;
  gosidian keeps a team's task waiting until then, and tells the team.
- A version or a tag the registry does not have fails `update` as before,
  with a plainer message, and is not tried again.

### Fixed
- The reason of an install that failed is npm's own line (the code and what
  it says), not the last lines of its output, and no longer hidden when the
  package that failed is the platform's binary, optional for npm: a corrupt
  or cut download said only "no native binary".
- What an install left halfway when the container stopped is removed at the
  start, and a version counts as installed only when it is whole.
- A full disk while the plugin writes its state leaves no temporary file.

## [0.5.1] — 2026-12-22

### Security
- **The transcript of a step's session is read from the file that was
  checked**: with no user of its own for the step (a server not run as
  root), the plugin checked the file by its path and then read the path
  again, and a link put there in between would have been followed. It opens
  the file once, refusing a link, and counts the bytes it reads, so a file
  that grows stays under `max_mb`. The image, whose steps have users of
  their own, reads as before. Found by CodeQL.

## [0.5.0] — 2026-12-19

A step may keep Claude Code's session and a later one resume it, with
what the agent read, did and answered before: gosidian's discussions
resume, for each role, the session of its last answer. The manifest
changes: the run node takes `session` and gives it back, and its SHA is
another, to accept.

### Added
- **Sessions**: `with.session` is `new` or the `id` an earlier step gave
  back (`session.id`), which the step resumes (`--resume`); the output's
  `session` says `id`, `resumed`, `kept` and why not. The server keeps the
  transcript of a step that succeeded in `/var/lib/gosidian-claude/sessions/`,
  which only root reads, tied to the gosidian project and the endpoint,
  written into the step's home and read back as the slot's user; one step
  of a session at a time. The preset's `sessions` keeps them `keep_days`
  from their last step (7) up to `max_mb` (20); `keep_days: 0` keeps none.
- A resumed step renders its system prompt afresh
  (`--system-prompt-snapshot off`, on a version whose `--help` names it):
  the one the session recorded names an earlier step's folder.
- A resumed step's tokens and cost are its own: Claude Code's result
  counts a resumed session whole (checked on 2.1.353), so the output takes
  the tokens the proxy saw for the step, and the cost less the session's
  at its last step kept. `--max-budget-usd` stays the step's.

## [0.4.8] — 2026-12-18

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

## [0.4.7] — 2026-12-07

The MCP SDK's patch release; nothing changes for gosidian. The
manifest is the same but for the version.

### Changed
- **@modelcontextprotocol/sdk** 1.32.1 → 1.32.2.

## [0.4.6] — 2026-12-03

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

## [0.4.5] — 2026-12-01

cross-spawn at a version that fixes its advisory; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **cross-spawn** 7.0.6 → 7.1.2, which the MCP SDK brings
  ([GHSA-ghv9-86vm-4v8m](https://github.com/advisories/GHSA-ghv9-86vm-4v8m),
  critical): on Windows, an argument passed to a batch file through
  `cmd.exe` could break out of its quotes and run other commands. The
  plugin runs only in its Linux image, where cross-spawn hands the command
  to Node unchanged; the fix comes out at once all the same.

## [0.4.4] — 2026-11-30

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

## [0.4.3] — 2026-11-23

### Changed
- **The run says how many steps it bears at once** (`max_concurrent` on
  the node `run`, as many as `CLAUDE_WORKERS`), and so does the tool `run`; `version`, `update`, `usage` and `pr` take no worker's place. gosidian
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
  structured content, agent-run/1): A subscription under the preset's `min_left_percent` carries it with the time the quota resets, and so does an answer of the API that is a limit (429, 529, a usage limit reached).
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

## [0.3.3] — 2026-10-29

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

## [0.3.2] — 2026-10-25

From gosidian's fitness pilot, second run (2026-10-25).

### Changed
- **The workspace says where the vault's notes go**: a step that writes
  no file but has gosidian's MCP in writing is told that the notes the
  task asks for go into the vault with its tools (`memory_create`,
  `memory_update`, `memory_edit`), in a section `## gosidian`; with the
  MCP in reading, that it cannot change them. Before, the plugin said
  only «You cannot write files in this task: answer with text.», and an
  agent put its notes in its answer instead of the vault.

### Fixed
- **A step that fails after the agent ran says what it spent**: the
  error's structured content holds its `usage` (with `total_tokens`) and,
  when known, its `cost`, so gosidian (2.117.0 and later) counts it in the
  task and in the team's budget. A step stopped at `max_tokens` used to
  cost nothing there; in the pilot two such steps spent 6.2 M tokens. On
  Anthropic's endpoints a step stopped before Claude Code gave its result
  has no cost: its tokens count.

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

A fix: a step's limits and the call's cancellation stop Claude Code at
once. Nothing else changes for gosidian; the manifest is the same but for
the version.

### Fixed
- **A step's limits and the call's cancellation stop Claude Code**:
  `max_seconds`, `max_turns`, `max_tokens`, `max_cost` and a canceled call
  sent their signal from the server, root without `CAP_KILL`, which may
  not signal the slot's user: the signal failed, and Claude Code ran on
  until it ended by itself; only the end of the step stopped what was
  left. The server now sends it as the slot's user (agent-kit's
  `signal.ts`), so Claude Code stops at the limit. The check of a new
  version, run as nobody, is stopped at its time limit the same way. The
  separation test runs a step past its `max_seconds`.

## [0.2.0] — 2026-10-20

The run node keeps gosidian's common contract of the agents, `agent-run/1`,
and Claude Code runs on other endpoints than Anthropic's: OpenRouter,
Ollama, vLLM, any that speaks the Messages API, with no gateway in
between. A step may work on a repository of the preset, which the plugin
clones and commits, and use gosidian's MCP. A preset of 0.1 works as it
is; the run's output changes in two fields (below).

### Added
- **Endpoints**: a preset's `endpoints`, by name, each with its `url`, its
  `auth` (`oauth`, `api_key`, `bearer` or `none`), its key (`key_file` or
  `key_env`) and `headers` of its own (OpenRouter's `HTTP-Referer` and
  `X-Title`). The proxy sends a step's requests to the endpoint of its
  model, with that endpoint's credential; to an endpoint other than
  Anthropic's it sends the step's model in every message (a background
  task's too), drops the effort of a model that takes none, and answers
  the token count (404: Claude Code estimates) and the list of models
  itself. The manifest's `permissions.network` lists every endpoint's
  host.
- **Models of their own**: a model of the preset may be an object, `name`,
  `endpoint`, `id` (the endpoint's), `context`, `max_output`, `cost`
  (dollars per million tokens) and `effort`. On a compatible endpoint
  Claude Code runs on the model's name, with `ANTHROPIC_DEFAULT_OPUS_MODEL`,
  `…_SONNET_MODEL` and `…_HAIKU_MODEL` pinned to it,
  `CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS=1`, and
  `CLAUDE_CODE_MAX_CONTEXT_TOKENS` and `CLAUDE_CODE_MAX_OUTPUT_TOKENS` from
  the model; without `--max-budget-usd`, since Claude Code knows no price
  of the endpoint's models: the plugin keeps `max_cost` at the preset's
  prices. Example presets for OpenRouter and Ollama.
- **The contract `agent-run/1`** (the node `run` declares it): the settings
  `system_mode` (`append`, or `replace`: `--system-prompt-file`), `access`
  (`read`, `edit`, `exec`: the tools of each level the preset allows; a
  level the preset cannot give fails the node, naming the tools),
  `max_tokens` (the step's, under the run's tokens left; 300,000 by
  default, 2,000,000 at most) and `max_cost`; the output's `stop` (`done`,
  or `length` when the answer was cut), `cost_source` (`agent`, `prices`
  or `none`), `executor` (the plugin and Claude Code, with their versions)
  and `allowed_tools`.
- The steps that `usage` gives name their `endpoint`; `version` says
  `probe_skipped` for a preset without an Anthropic endpoint, which has no
  alias to probe.
- **Repositories**: a preset's `repos`, the closed list a step may work on
  (URL, deploy key and pinned host keys for SSH, base branch, the prefix of
  the steps' branches, the protected ones, the author, the limits, pull
  requests on Gitea), and the run's `repo` (`name`, `base`, `branch`,
  `push`, `pr`). The server clones the repository into the step's `repo/`
  on a branch of its own (`<prefix><run>-<step>`), Claude Code edits the
  files, and after a step that succeeded the server commits what changed,
  pushes the branch and opens the pull request; the output's `repo` says
  the branch, the commit and what changed, and so do the steps of `usage`.
  The agent never holds the credentials: the git folder lies outside
  `repo/`, readable and not writable, `work/` is sticky, git runs without
  hooks or configuration of anyone's, and a hard link, a file that is not
  a plain one or more than the preset's limits commit nothing. The system
  prompt says where the repository is, and that the agent does not commit.
  The manifest's `permissions.network` gains the repositories' hosts.
- **gosidian's MCP**: a preset's `mcp`, the levels a step may ask for
  (`read`, `write`), and the run's `mcp`. The manifest's run node says
  `"mcp": true` and `permissions.mcp` lists the levels; a step with `read`
  or `write` gives Claude Code gosidian's MCP server at the endpoint of the
  call's `_meta`, with its token, and approves its tools
  (`mcp__gosidian__*`). The token is in Claude Code's environment only
  (`GOSIDIAN_MCP_TOKEN`, which `--mcp-config` names), never in its
  arguments; the output's `mcp` gives the level, the endpoint and the
  server's state. A call without the token fails, with why.
- The image has `git` and `openssh-client`, for the repositories.

### Changed
- **The run's `model` is an object**, `{name, id, endpoint}`: it was the
  resolved model's id, a string, which is now `model.id`.
- **The run's `tools` counts the calls of each tool** (`{"Read": 3}`), as
  the contract has it: the list of the tools Claude Code had is now
  `allowed_tools`.
- `cost` on a compatible endpoint is the tokens the proxy counted at the
  model's prices (0 without them), not Claude Code's estimate.
- `subscription` is in a step's output only when its model is on the
  subscription's endpoint, and `limits.min_left_percent` holds only those
  steps; a preset needs an `oauth` endpoint for it (at most one).
- A preset's `credentials` and `upstream` are the endpoint `anthropic`;
  `endpoints` replaces them (a preset has one or the other).

### Deprecated
- `max_budget_usd`, in the preset's limits and in the run's settings: it is
  `max_cost` now, and still read in 0.2.

## [0.1.1] — 2026-10-17

Dependency updates; nothing changes for gosidian. The manifest is the same
but for the version.

### Changed
- @modelcontextprotocol/sdk 1.32.0.
- @types/node 24.19.1: Node's types stay on the image's Node, 24, and
  Dependabot leaves their majors alone.

## [0.1.0] — 2026-10-17

The first version: Claude Code as a node of gosidian's pipelines. Needs
gosidian 2.85 or later (a list of files, the run's token budget), 2.89 for
the nodes as tools of the agents with files, and 2.94 for a node whose
files are optional and for a dashboard's pipeline every hour.

### Added
- **The run node**: Claude Code headless (`claude -p`, checked on 2.1.301)
  on a prompt, a system prompt added to its own, a model of the preset (an
  alias, which the installed version resolves, or a model's id), an effort
  level, the files of the project (by reference, a list too) and the tools
  within the preset's; the answer as text, as JSON or as the structured
  output of a JSON Schema (`--json-schema`); the files the agent writes in
  `out/` given back as attachments; the model the alias resolved to, the
  effort the requests carried (and a note when the model takes none), the
  turns, the usage, the cost, the denied tool calls, and the
  subscription's limits after the step.
- **Claude Code installed at runtime, not shipped**: the image holds no
  Claude Code (its license is not open). The plugin installs it from the npm
  registry into its volume at the first start (the newest, or the preset's
  version), runs the platform's native binary without npm's install
  scripts, and keeps the auto-updater off.
- **The version and update nodes**, for an update that someone approves:
  `version` says the version in use, the newest on npm, the models its
  aliases resolve to and the API's models with their effort levels;
  `update` installs a version aside, probes each alias with a prompt of
  two words, and with `switch` puts it in use once the running steps end
  (a version that fails its probe is not). With `switch: false` a pipeline
  prepares the update, puts it in use when the aliases keep their models,
  and otherwise writes a request with the new aliases. A version in use
  whose probe failed is probed again at the start, and before an update
  compares its aliases with the new ones.
- **The usage node**: the subscription's session (5 hours) and week, used
  and left in percent, and when each resets, from the API's
  `anthropic-ratelimit-unified-*` headers. `limits.min_left_percent` keeps
  a step from starting when less is left. It gives the last steps too
  (`steps`, `since`), each with its project and run, model, effort, turns,
  tokens, cost and error, kept in the volume across restarts
  (`CLAUDE_KEEP_STEPS`): a dashboard's pipeline reads them.
- **Limits**: turns and dollars (Claude Code's own), seconds, the run's
  `max_llm_tokens`, and a cancel by gosidian; Claude Code is stopped, with
  every process of its user.
- **Security**: the subscription's token or the API key stays in a proxy
  of the plugin, which forwards only messages and the list of models;
  Claude Code runs as another user, with an environment of ten variables,
  its file tools confined to the step's folder, no settings, hooks, skills
  or MCP servers of any file, no session kept; only regular files come
  back. `scripts/separation-test.sh` checks it on the image, and
  `scripts/smoke-test.sh` tries the real Claude Code and API.
- **Each node a tool of the agents**, with its access: `run` and `update`
  write, `version` and `usage` read.