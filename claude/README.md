# gosidian-claude

A gosidian plugin whose node runs [Claude Code](https://code.claude.com)
headless: an agent that works in several turns with its tools (Read, Grep,
Glob; Write, Edit or Bash when its preset allows them) on the files a
pipeline hands it, and answers with text or JSON, giving back the files it
writes. Two more nodes keep its version: `version` says whether a newer one
is out and what its aliases resolve to, `update` installs one aside, tries
it and puts it in use. A fourth, `usage`, says how much of the
subscription's session and week is left. With repositories that have pull
requests, a fifth, `pr`, merges or closes the pull request a step opened.

**Claude Code is not in the image**: its license is not open ("© Anthropic
PBC. All rights reserved"). At the first start the plugin installs it from
the npm registry into its volume, the newest version unless the preset
names one, and from then on only when the `update` node asks. The
auto-updater is off (`DISABLE_AUTOUPDATER=1`).

**One container is one agent.** Its preset names the endpoints (Anthropic's
API, with a subscription's token or an API key, and others that speak its
Messages API: OpenRouter, Ollama, vLLM), the models on each, the effort
levels a node may pick, the tools the agent may use and the limits of a
step; the repositories a step may work on, and the access to gosidian's
MCP a step may ask for. The node decides the rest: the prompt, the system
prompt, the model, the effort, the files, what the agent may do within the
preset's tools, the limits within the preset's, the JSON the answer must
be, the repository and gosidian's MCP. The node keeps gosidian's common
contract of the agents, `agent-run/1`.

## A step

1. gosidian calls `run` with the node's settings. Each file the node names
   comes by reference (`file_refs`), a list of them too. The tokens the run
   may still spend come in the call's `_meta`.
2. With `limits.min_left_percent`, a step on the subscription's endpoint
   first checks the subscription: a session or week with less left fails
   the node, with the time it resets.
3. The plugin makes a folder for the step. With `repo`, it clones the
   repository into `repo/`, on a branch of the step's own (below): the
   clone counts in `max_seconds`. The files are fetched into `in/`,
   checked against their size and SHA-256; `out/` is empty.
4. It runs `claude -p` there, the prompt on its standard input, as the
   user of the step's slot, with an environment of its own (below), and
   follows its events (`--output-format stream-json`). It stops it at
   `max_seconds`, at `max_tokens` or when the run's tokens are spent, at
   `max_cost` on an endpoint other than Anthropic's (at the preset's
   prices), or when gosidian cancels the call; Claude Code itself stops at
   `max_turns`, and on Anthropic's endpoints at `max_cost`.
5. The result decides: anything but `success` fails the node with the
   reason (`error_max_turns`, `error_max_budget_usd`, an error of the
   endpoint…). With `schema`, the answer is Claude Code's structured output,
   checked again against the schema; with `json`, the text read as JSON.
   With `repo`, the plugin then commits what the agent changed in `repo/`,
   pushes the branch and opens the pull request; a step that failed
   commits nothing.
6. The files the agent wrote in `out/` go back to gosidian, which stores
   them as attachments; the folder is removed, and every process of the
   slot's user is stopped.

What Claude Code runs with (checked on 2.1.301 and 2.1.304):

```
claude -p --output-format stream-json --verbose
  --model <model> [--effort <effort>] --max-turns <n> [--max-budget-usd <max_cost>]
  --tools <tools> --allowedTools <tools>[,mcp__gosidian__*]
  --permission-mode dontAsk --permission-prompts none --restricted
  --setting-sources "" --settings '{"disableAllHooks":true}'
  --strict-mcp-config --mcp-config '{"mcpServers":{}}'   # or gosidian's, below
  --disable-slash-commands --no-session-persistence   # or, with session, below:
                           # --session-id <id> or --resume <id>, --system-prompt-snapshot off
  --append-system-prompt-file <step>/system.md [--json-schema <schema>]
  [--agents <step>/agents.json]   # with agents, and Agent among the tools
```

- On Anthropic's endpoints `--model` is the model's id (an alias, which
  the version resolves, or a `claude-*` id) and `--max-budget-usd` is
  `max_cost`. On another endpoint it is the model's name, the proxy sends
  the endpoint's id, and the plugin keeps `max_cost` at the preset's
  prices: Claude Code knows no price of the endpoint's models. `--effort`
  only for a model that takes one.
- `system_mode: replace` puts `--system-prompt-file` in place of
  `--append-system-prompt-file`: the step's system prompt replaces Claude
  Code's own (which keeps only a line naming itself).

- Only the node's tools exist (`--tools`), and only they are approved
  (`--allowedTools`): anything else that would ask is denied
  (`dontAsk`), and the denials come back in the output.
- `--restricted` confines the file tools to the step's folder, removes the
  tools that run code unless `--tools` names them, and ignores the
  settings files; `--setting-sources ""`, the empty MCP configuration and
  `--disable-slash-commands` leave no hooks, MCP servers or skills of any
  file.
- With `mcp`, the one MCP server is gosidian's:
  `{"mcpServers":{"gosidian":{"type":"http","url":"<gosidian/mcp_url>","headers":{"Authorization":"Bearer ${GOSIDIAN_MCP_TOKEN}"}}}}`.
  Claude Code reads `${GOSIDIAN_MCP_TOKEN}` from its environment, so the
  token is never in its arguments, which any process may read; and
  `mcp__gosidian__*` approves every tool of the server (`--tools` leaves
  MCP tools alone, and `--restricted` keeps them). Checked on 2.1.304.
- Its environment is only `PATH`, `HOME` and `TMPDIR` (the step's folder),
  `LANG`, `ANTHROPIC_BASE_URL` (the proxy), `ANTHROPIC_API_KEY` (the step's
  key), `DISABLE_AUTOUPDATER`, `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`,
  `DISABLE_TELEMETRY` and `DISABLE_ERROR_REPORTING`; and, for a model on
  another endpoint, `ANTHROPIC_DEFAULT_OPUS_MODEL`,
  `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL` and
  `ANTHROPIC_DEFAULT_FABLE_MODEL` (the
  model's name: a background task uses haiku's) and
  `CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS=1` (an endpoint may refuse the
  fields of a beta); `CLAUDE_CODE_MAX_CONTEXT_TOKENS` and
  `CLAUDE_CODE_MAX_OUTPUT_TOKENS` when the model sets `context` and
  `max_output` (Claude Code takes an id it does not know for 200K of
  context and 32K of output); `GOSIDIAN_MCP_TOKEN` with `mcp`.
- With `agents`, also `CLAUDE_CODE_SUBAGENT_MODEL` (the step's model) and
  `CLAUDE_CODE_SUBAGENT_MODEL_FORCE`,
  `CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS`, `CLAUDE_CODE_FORK_SUBAGENT=0`,
  `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS` and
  `CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH=1`: written from Claude Code's
  documentation, not yet seen in a run of the real one.

## Security

Claude Code runs its allowed tools without asking, and a document it reads
can try to steer it (prompt injection). The plugin keeps what matters out
of its reach:

- **The credentials never reach Claude Code.** Claude Code talks to a
  proxy of the plugin on 127.0.0.1 with a key valid for its step only. The
  proxy sends the step's requests to the endpoint of its model, with the
  endpoint's credential in place of the key: the subscription's token
  (`Authorization: Bearer`, with the `oauth-2025-04-20` beta), an API key
  of Anthropic's (`x-api-key`), another endpoint's key (`Authorization:
  Bearer`, no beta of Anthropic's), or none; and the endpoint's own
  headers. It forwards only the messages and the list of models (the
  account's endpoints are refused); to another endpoint it sends the step's
  model in every message, and answers the token count (404: Claude Code
  then estimates) and the list of models itself. It keeps each step within
  its tokens, and counts them. It logs methods, paths and statuses, never a
  header.
- **Claude Code runs as another user.** The server runs as root with only
  the `SETUID` and `SETGID` capabilities. It runs Claude Code as the user
  of its slot (`agent1` to `agent8`, uid and group 10001 up), who reads
  neither the server's environment (the credential, the plugin's token),
  the files only root reads, nor the folder of another slot's step. A
  limit of the step, or the call's cancellation, stops Claude Code at
  once: the server, without `CAP_KILL`, signals it as that user. At the
  end of a step that user's processes are stopped, those a tool left behind
  included, and what it left in `/tmp`, `/var/tmp` and `/dev/shm`, which
  every step sees, is removed.
- **The files given back are files.** A link in `out/` (made with Bash) is
  skipped, and `out/` itself cannot be replaced: the server reads only
  regular files of one link.
- **The repository's credentials never reach Claude Code.** The server
  clones, commits and pushes, with the deploy key and the pull requests'
  token of the preset, files only root reads; the agent only edits the
  files of `repo/`. The git folder lies outside it, readable by the agent
  (`git log`, `git diff`) and not writable; `work/` is sticky, so `repo/`
  stays where it is. Git runs without hooks, without the system's or a
  user's configuration, without filters; a hard link, a file that is not a
  plain one, or more files or bytes than the preset allows commit nothing.
  A step commits on a branch of its own, under the preset's prefix, never
  on the base or a protected branch.
- **The network is the container's.** Claude Code needs only the proxy,
  and with `mcp` gosidian's MCP, with a token of the run's project that
  gosidian makes for the call and revokes when it returns; the server
  needs the endpoints (`api.anthropic.com`, `openrouter.ai`, a host of the
  LAN…), the repositories' hosts, the npm registry and gosidian: the
  manifest's `permissions.network` lists them. With Bash or WebFetch
  allowed, the container's network should reach nothing else.
- **The kept sessions are root's.** A step with `session` leaves its
  transcript (what the agent read, did and answered) in
  `/var/lib/gosidian-claude/sessions/`, which only root reads, for a
  later step to resume; the server writes it into the step's home and
  reads it back as the slot's user, so it reaches no other file. A session
  is the project's that made it: a step of another project, or on another
  endpoint, never resumes it. It goes `keep_days` after its last step.
  What the agent writes in its own session (its Bash could) it finds when
  the session is resumed, and only then.
- **gosidian's MCP token stays in the step.** It is in Claude Code's
  environment, which only the slot's user and root read, never in its
  arguments; the output names the level and the endpoint, never the
  token. The agent may use it as the MCP tools do, its Bash too: what it
  reads in the vault can steer it, so `write` is for the pipelines that
  need it.

`scripts/separation-test.sh` checks this on the image, with a fake Claude
Code that tries: the user it runs as, the environment of root's processes,
the token in any process, a link to `/etc/passwd`, a process left behind;
on a repository, the deploy key, a hook and the configuration of the git
folder, a commit and a push of its own, moving `repo/`, a hard link to a
file only root reads, the MCP token in a command line; a hard link the
server must refuse to commit; and the folder of the kept sessions, while
a session is kept and resumed.

```yaml
services:
  claude:
    image: ghcr.io/daniele-chiappa/gosidian-claude:0.7.0
    restart: unless-stopped
    environment:
      GOSIDIAN_PLUGIN_TOKEN: ${CLAUDE_PLUGIN_TOKEN:?}
    volumes:
      - ./claude.yaml:/etc/gosidian-claude/preset.yaml:ro
      - ./secrets/claude-oauth-token:/run/secrets/claude-oauth-token:ro
      - claude-versions:/var/lib/gosidian-claude   # the versions of Claude Code
    read_only: true
    tmpfs: ["/tmp:size=1g"]        # the steps' folders and files
    cap_drop: [ALL]
    cap_add: [SETUID, SETGID]      # to run Claude Code as the slot's user
    security_opt: ["no-new-privileges:true"]
    mem_limit: 2g
volumes:
  claude-versions:
```

Root without capabilities reads only the files it may: a token file owned
by another user and mode 0600 needs `cap_add: [DAC_READ_SEARCH]` too (the
slot's users never get it), or a file owned by root.

Without root, the plugin still works, and says so at startup: Claude Code
then runs as the server's user and its tools could read the credential.

## Anthropic's terms

The plugin takes a subscription's token or an API key; which one is the
choice of whoever installs it, under Anthropic's terms
([legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)):

- **A subscription's token** (`claude setup-token`, Pro or Max) is for the
  ordinary use of Claude Code by the subscriber. Use it in this plugin for
  your own pipelines, on your own work.
- **A product or service that serves others**, or that lets other people's
  requests run on Claude, uses an **API key** (Claude Console) under the
  Commercial Terms: it must not route them through the credentials of a
  subscription.

The steps of a subscription count against its limits, shared with the
subscriber's own sessions: `limits.min_left_percent` keeps the pipelines
from using what is left of a session or a week.

**Other models.** Claude Code runs on another vendor's model, or a local
one, through an endpoint that speaks the Messages API (OpenRouter, Ollama,
vLLM), but Anthropic supports Claude Code with Claude models only, and
gives no help with the others behind a gateway. A small local model calls
tools less reliably than Claude, and may answer without reading the files:
try it on the pipeline's own tasks first.

## The preset

`/etc/gosidian-claude/preset.yaml` (`CLAUDE_PRESET`). Examples are in
[presets/](presets/): the subscription (`claude.yaml`), OpenRouter
(`openrouter.yaml`), Ollama on a GPU of the LAN (`ollama.yaml`).

```yaml
name: claude                     # the plugin's name in gosidian
description: Claude Code on the subscription
endpoints:                       # by name; at least one
  anthropic:
    url: https://api.anthropic.com
    auth: oauth                  # oauth, api_key, bearer or none
    key_file: /run/secrets/claude-oauth-token   # or key_env: a variable
version: latest                  # latest, stable, next, or a version (2.1.301)
models: [haiku, sonnet, opus]    # the first is the default (below)
effort:
  allowed: [low, medium, high, xhigh, max]
  default: medium                # none: Claude Code's own
tools:
  allowed: [Read, Grep, Glob]    # Write, Edit, Bash, WebFetch… on purpose
  default: [Read, Grep, Glob]
limits:
  default: {max_turns: 20, max_seconds: 10m, max_tokens: 3000000, max_cost: 1}
  max: {max_turns: 60, max_seconds: 14m, max_tokens: 6000000, max_cost: 5}
  min_left_percent: {session: 0, week: 0}   # a subscription only; 0: off
system: |                        # added to Claude Code's system prompt
  Answer in the language of the task.
repos:                           # the repositories a step may work on (below)
  - name: app
    url: git@git.example.com:team/app.git
    key_file: /run/secrets/app-deploy-key
    known_hosts: "git.example.com ssh-ed25519 AAAA…"
mcp: [read]                      # gosidian's MCP a step may ask for: read, write
```

`version` matters only when no version is installed: from then on the
version changes only with the `update` node. A change of the preset
changes the manifest: `gosidian plugin show`, then `gosidian plugin
accept`.

The limits' defaults are 20 turns, 10 minutes, 3,000,000 tokens and $1; at
most 100 turns, 14 minutes, 6,000,000 tokens and $10. `max_tokens` counts
the four kinds together (input, output, read from and written to the
cache), as the run's `max_llm_tokens` does. `max_cost` is in US dollars:
on Anthropic's endpoints at the API's list prices (Claude Code's
`total_cost_usd`; with a subscription they measure the work, they are not
billed), on the others at the model's prices in the preset.

### Endpoints

| Field | |
|---|---|
| `url` | the API's base, `http` or `https`: the proxy adds `/v1/messages` |
| `auth` | `oauth`: a subscription's token (`claude setup-token`), as a bearer with the OAuth beta; `api_key`: a key of the Claude API, as `x-api-key`; `bearer`: another endpoint's key, as a bearer; `none`: no header |
| `key_file`, `key_env` | where the server reads the key: a file, or a variable of its environment. One of them, but with `none` |
| `headers` | headers sent with every request (OpenRouter's `HTTP-Referer` and `X-Title`), never one of authentication |

An endpoint with `oauth` or `api_key` is **Anthropic's**: the aliases of
Claude Code, the effort levels, the API's list of models, and, with
`oauth`, the subscription's limits. A preset has at most one `oauth`
endpoint. The others are **compatible**: they speak the Messages API with
models of their own, and the proxy sends each message to the step's
model, answers the token count (404: Claude Code estimates the tokens) and
the list of models (the preset's) itself, and keeps no subscription. The
endpoint must stream the answers (server-sent events) as they come.

### Models

A model is a name, or an object:

| Field | Default | |
|---|---|---|
| `name` | required | how a node picks it: letters, digits, `.` `_` `:` `[` `]` `-` |
| `endpoint` | the only endpoint | the endpoint it is on |
| `id` | the name | the model as the endpoint knows it: an alias or a `claude-*` id on Anthropic's, `anthropic/claude-sonnet-5.5` on OpenRouter, `qwen3-coder:30b` on Ollama |
| `context`, `max_output` | Claude Code's | tokens of context and of one answer (`CLAUDE_CODE_MAX_CONTEXT_TOKENS`, `CLAUDE_CODE_MAX_OUTPUT_TOKENS`) |
| `cost` | none | `input`, `output`, `cache_read`, `cache_write`: US dollars per million tokens, those not given 0; for the cost of a step on a compatible endpoint, and its `max_cost` |
| `effort` | true on Anthropic's, false on the others | whether the endpoint takes an effort level: with false, no `--effort`, and the proxy drops the effort Claude Code sends all the same |

A name alone (`haiku`, `claude-opus-5-5`) is a model of the first
Anthropic endpoint. An **alias** (`haiku`, `sonnet`, `opus`) is resolved by
the installed version of Claude Code, and each version may resolve it to a
newer model: `version` and `update` say to which. A model's full id stays
the same model. Without `models` the preset has haiku, sonnet and opus,
when it has an Anthropic endpoint.

On a compatible endpoint Claude Code runs on the model's name, every alias
of its own pinned to it (a background task uses haiku's), and the proxy
puts the model's `id` in every message. A model without prices costs 0, and
`max_cost` never stops it.

**Anthropic, a subscription** (the old form, below, is the same):

```yaml
endpoints:
  anthropic: {url: https://api.anthropic.com, auth: oauth, key_file: /run/secrets/claude-oauth-token}
models: [haiku, sonnet, opus]
limits:
  min_left_percent: {session: 20, week: 10}
```

**OpenRouter** (`https://openrouter.ai/api`, its key as a bearer; Anthropic's
models and other vendors'):

```yaml
endpoints:
  openrouter:
    url: https://openrouter.ai/api
    auth: bearer
    key_file: /run/secrets/openrouter-api-key
    headers: {HTTP-Referer: "https://gosidian.example", X-Title: gosidian}
models:
  - {name: sonnet-5.5, id: anthropic/claude-sonnet-5.5, context: 1000000, max_output: 32000, cost: {input: 2, output: 10}}
  - {name: glm-5.3, id: z-ai/glm-5.3, context: 1000000, max_output: 32000, cost: {input: 1.4, output: 4.4}}
```

**Ollama on a GPU of the LAN** (0.14 or later serves `/v1/messages`; no key).
An agent wants 64K tokens of context at least: start Ollama with
`OLLAMA_CONTEXT_LENGTH=65536`. Ollama counts no tokens and has no
`cache_control` or `tool_choice`:

```yaml
endpoints:
  ollama: {url: "http://gpu.lan:11434", auth: none}
models:
  - {name: qwen3-coder, id: "qwen3-coder:30b", context: 65536, max_output: 8192}
```

**vLLM** (0.11.1 or later serves `/v1/messages` too), with a served name
without `/` and a parser of the model's tool calls:

```bash
vllm serve Qwen/Qwen3-Coder-30B-A3B-Instruct --served-model-name qwen3-coder \
  --max-model-len 65536 --enable-auto-tool-choice --tool-call-parser qwen3_coder \
  --api-key "$VLLM_API_KEY"
```

```yaml
endpoints:
  vllm: {url: "http://gpu.lan:8000", auth: bearer, key_env: VLLM_API_KEY}   # without --api-key: auth none
models:
  - {name: qwen3-coder, context: 65536, max_output: 8192}
```

One preset may have several endpoints, Anthropic's and others: each model
names its own, and the node's `model` picks among all of them.

### Repositories

`repos` is the closed list of the repositories a step may work on (the
node's `repo`). The plugin's server clones one on a branch of the step's
own, the agent edits its files, and the server commits what changed,
pushes the branch and, where the preset says so, opens a pull request,
which the node `pr` then merges or closes.

| Field | Default | |
|---|---|---|
| `name` | required | how a node picks it: lower-case letters, digits and `-` |
| `url` | required | `git@host:owner/app.git` or `ssh://…` (SSH), `https://…` without credentials, or a path on the plugin's disk |
| `key_file` | | the deploy key, for SSH (required there): a file only root reads, which the agent never does |
| `known_hosts`, `known_hosts_file` | | the host keys SSH accepts, checked out of band (required for SSH); one or the other |
| `base` | `main` | the branch a step starts from, unless the node names another |
| `branch_prefix` | `agent/` | the steps' branches: `<prefix><run>-<step>`, or the node's `branch` under the prefix |
| `protected` | | branches a step never commits on, besides `base` |
| `author` | `gosidian agent <agent@gosidian.invalid>` | `name` and `email` of the commits |
| `depth` | 0 | the commits a clone fetches; 0 is the whole history |
| `max_files`, `max_bytes` | 500, 20 MiB | a step that changed more commits nothing, and fails |
| `pr` | | pull requests on Gitea: `kind: gitea`, `api` (up to `/api/v1`), `repo` (`owner/name`), `token_file` (the plugin's token, which only root reads) |

A `url` with a password or a token in it (`https://user:password@…`, a user
name alone in an `https://` one, `ssh://git:password@…`) is refused: git
would write it where the agent reads it. The plugin says so at its start,
without repeating it, and a step on that repository fails before anything
runs; the other steps run. A repository that needs credentials goes over
SSH, with `key_file` and `known_hosts`.

The manifest's `permissions.network` gains the repositories' hosts and
their pull requests' APIs. A deploy key should open its own repository
alone, and the repository's server should keep the base branch and the
protected ones from it too.

### gosidian's MCP

`mcp` lists the levels of gosidian's MCP a step may ask for (`read`,
`write`); none by default. With it, the manifest's run node says
`"mcp": true` and `permissions.mcp` lists the levels, which accepting the
manifest grants. A node with `mcp: read` or `write` gets, in the call's
`_meta`, the MCP endpoint and a token of the run's project that lasts the
call; Claude Code gets gosidian's server and the permission to use its
tools. A call that asks for `mcp` and carries no token fails: gosidian is
too old for it, or the manifest was not accepted with its
`permissions.mcp`.

### Sessions

`sessions` says how long a session no step used is kept (`keep_days`, 7
by default; 0 keeps none, and the node has no `session`) and how big its
transcript may grow (`max_mb`, 20 by default: a bigger one is not kept,
and the next step starts a new session). A transcript grows by a few
tens of KB a step.

```yaml
sessions: {keep_days: 7, max_mb: 20}
```

### The old form, deprecated names

A preset of 0.1 works as it is: `credentials` (one of `oauth_token_file`,
`oauth_token_env`, `api_key_file`, `api_key_env`) and `upstream`
(`https://api.anthropic.com` by default) are the endpoint `anthropic`, and
its `models` are names on it. A preset has either `endpoints` or
`credentials`, not both.

`max_budget_usd` is the old name of `max_cost`, in the preset's limits and
in a node's settings: it still works in 0.2, and goes later.

## The nodes

Each node is also a tool for the agents, with the access a token needs
(`run`, `update` and `pr` write, `version` and `usage` read), in the projects the
owner exposes the plugin in.

### `<agent>.run`

The node keeps gosidian's contract `agent-run/1` (the manifest says
`"contract": "agent-run/1"`): its settings and output are those of every
agent, and a few of its own.

| Setting | Default | |
|---|---|---|
| `prompt` | required | the task |
| `system` | | the role: instructions for the system prompt |
| `system_mode` | `append` | `append`: added to Claude Code's system prompt (`--append-system-prompt-file`); `replace`: in its place (`--system-prompt-file`) |
| `model` | the preset's first | one of the preset's models, by name |
| `effort` | the preset's (or Claude Code's) | one of the preset's levels, that the installed version takes; ignored for a model without effort |
| `files` | | a vault path or a list of them (`{{ trigger.files }}`), in `in/` |
| `access` | | `read` (Read, Grep, Glob), `edit` (also Write, Edit), `exec` (also Bash): those the preset allows. A level whose tools the preset allows none of fails the node, naming them |
| `tools` | access's, else the preset's default | a subset of the preset's allowed; with `access`, within its tools |
| `max_turns`, `max_seconds`, `max_tokens`, `max_cost` | the preset's | at most the preset's max; `max_tokens` also at most the run's tokens left |
| `max_budget_usd` | | deprecated: `max_cost` |
| `json` | false | the answer is a JSON value |
| `schema` | | a JSON Schema the answer must follow (`--json-schema`) |
| `repo` | | a repository of the preset (only with `repos`): `name`, `base` (the preset's), `branch` (`<prefix><run>-<step>`), `resume` (continue `branch`, which an earlier step pushed), `push` (true), `pr` (`true`, or `title` and `body`; a repository with `pr` in the preset) |
| `mcp` | `none` | `read` or `write`, the preset's levels (only with `mcp`): gosidian's MCP for the step |
| `agents` | | [sub-agents](#sub-agents) the agent may hand work to, at most 20: `name`, `description` (when to use it), `prompt`, `tools` |
| `session` | | keep the step's session, to resume it later: `new`, or the `id` of one an earlier step of the project kept (`session.id` of its output). Only while the preset keeps sessions ([below](#sessions)) |

With `session`, Claude Code keeps the step's session (`--session-id`),
and a step given an id resumes it (`--resume`): the agent goes on from
what it read, did and answered before, its system prompt the step's own
(`--system-prompt-snapshot off`, on a version that has it). The server
keeps the transcript of a step that succeeded, tied to the project and
the endpoint; a step of the same session waits for the one running. A
session the plugin no longer has (older than `keep_days`, another
project's, another endpoint's) starts a new one, and `session.note` says
why. Claude Code counts a resumed session whole, its tokens and its cost
so far: the output counts the step's, the tokens the proxy saw and the
difference of the cost. gosidian's discussions resume the session of a
role's last answer ([discussions](https://github.com/daniele-chiappa/gosidian/blob/main/docs/discussions.md)).

With `repo`, the system prompt says where the repository is: in `repo/`,
on the step's branch, which the agent must not commit, push or change;
`in/` and `out/` keep their meaning. The commit's message is the preset's
name and the first line of the prompt (72 characters at most), the
agent's answer (4,000 at most), and the project and run of gosidian.

Output:

- `text`, and `json` with `json` or `schema`;
- `model`: `name` (the preset's), `id` (the endpoint's: on Anthropic's,
  the alias as the version resolved it, `claude-haiku-5-5`) and
  `endpoint`;
- `stop`: `done`, or `length` when the model's last answer was cut at its
  output tokens;
- `turns`;
- `usage`: `input`, `output`, `cache_read`, `cache_write` and
  `total_tokens`, all four together, which counts in the run's
  `max_llm_tokens`;
- `cost`: US dollars, and `cost_source`: `agent` (Claude Code's
  `total_cost_usd`, on Anthropic's endpoints), `prices` (the tokens the
  proxy counted at the model's prices, on the others) or `none` (a model
  without prices: 0);
- `tools`: the calls of each tool (`{"Read": 3, "Grep": 1}`), the agent's
  own, as `turns` are: not its sub-agents';
- `agents`, with `agents`: each sub-agent's `name`, the `tools` it had,
  those of its `tools` `left_out` because the step does not have them, and
  its `calls` (how many times it was started);
- `denials`: the tool calls refused, each `tool` and its `input`;
- `executor`: `plugin` (`gosidian-claude`), `version` (the plugin's),
  `agent` (`claude-code`), `agent_version` (the version that ran);
- `repo`, with `repo`: `name`, `base`, `branch`, `commit` (none when
  nothing changed, and `note` says so), `changed` (files), `files` (their
  paths in the repository, sorted: added, modified, deleted, a renamed
  file as its old path and its new one; none when nothing changed),
  `insertions`, `deletions`, `pushed`, `resumed` (with `resume`, the
  branch was there: the files and lines are then the branch's since
  `base`), `pr_url`;
- `mcp`, with `mcp`: `level`, `url` and `status` (gosidian's server as
  Claude Code found it at the start: `connected`, `failed`…); never the
  token;
- `session`, with `session`: `id` (the one to pass to a later step),
  `resumed` (the step resumed the session it was given), `kept` (a later
  step may resume it: not when its transcript is over `max_mb`), `note`
  (why not, or why a new one started);
- the plugin's own: `effort` (`requested` and `applied`, the effort of the
  requests the proxy saw; a model without effort levels gets none, and
  `note` says so), `subtype` (`success`), `allowed_tools` (the tools
  Claude Code had), `claude_code` (the version that ran, as
  `executor.agent_version`), `subscription` (the subscription's limits
  after the step, below; only on the subscription's endpoint);
- from gosidian, `files`, and `skipped`.

The node's `timeout` (5 minutes by default) must cover `max_seconds`:

```yaml
- id: judge
  use: claude.run
  with:
    prompt: "Valuta le risposte in in/ secondo i criteri del bando."
    files: "{{ trigger.files }}"
    model: sonnet
    effort: high
    access: read
    schema:
      type: object
      required: [score, reasons]
      properties: {score: {type: integer, minimum: 0, maximum: 10}, reasons: {type: array, items: {type: string}}}
    max_cost: 0.5
  timeout: 14m
```

#### Sub-agents

With `agents` the agent may hand pieces of the work to **sub-agents**,
each with a context of its own, which gives back only its answer
(Claude Code's Agent tool). A team's role of gosidian names agent notes,
and gosidian writes this setting from them
([sub-agents](https://github.com/daniele-chiappa/gosidian/blob/main/docs/agents.md#sub-agents)).
A sub-agent never has more than the step:

- its `tools` are those of the step that it names, or all of them when it
  names none, with gosidian's MCP as the step has it (`mcp__gosidian__*`,
  the same token); one the step does not have is left out and said in the
  output, and a sub-agent left with none fails the node before it starts;
- its model is the step's, whatever its definition or the agent asks for;
  its turns are at most `max_turns`, each time it is started;
- its system prompt is the workspace's, the preset's `system` and its own
  `prompt`: not the step's `system`. For a team's role gosidian writes the
  role's guides in each `prompt`, and leaves its skills to the step's agent;
- it starts no other, runs while the agent waits, and there are no agents
  but these (Claude Code's own, Explore or Plan, are off);
- its time, tokens and cost count in the step's limits and output.

The definitions are a file beside the step's folder, given with
`--agents`: a repository's own `.claude/agents` is neither changed nor
read, and nothing of them enters the commit. They need Claude Code 2.1.281
or later: on an older one the node says so.

### `<agent>.version`

No settings. Output: `installed`, `channel` (the preset's `version`),
`latest` (the npm registry's tag), `update_available`, `aliases` (alias →
model, from the probe of the installed version), `probed_at`,
`effort_levels` (those its `--effort` takes), `models` (the list of an
Anthropic endpoint, each with the effort levels it supports),
`installed_versions`, `state`, `release_notes`, `update_failed` and
`failed_update`. A preset without an Anthropic endpoint has no alias to
probe and no list: `probe_skipped` says so.

`update_failed` is true while the last update failed, or while the registry
does not answer the check for a newer version; the steps run all the same,
on `installed`. `failed_update` (null otherwise) says:

- `step`: `update` (the download, the install or the probe of a version) or
  `check` (only the question to the registry, `registry_error`);
- `error`: why, in one line, and `since`: when it began to fail;
- for an update, the `version`, the `tries` so far, `last_try` and
  `next_try`, which the plugin makes by itself
  ([when an update fails](#when-an-update-fails)).

### `<agent>.update`

| Setting | Default | |
|---|---|---|
| `version` | the preset's (`latest`) | a tag of the registry or a version |
| `switch` | true | put it in use once its probe passes |

It installs the version aside (`npm install --ignore-scripts`, the
platform's native binary), checks `--version`, reads the effort levels of
its `--help`, and **probes** each alias of the preset's Anthropic
endpoints: one run with a prompt of two words, no tools and one turn, whose
result names the model.
A version that fails its probe is not put in use. With `switch` the plugin
waits for the running steps, puts the new version in use, and the steps
that come meanwhile wait for it. It keeps the version in use, the one
before and the newest of the others (`CLAUDE_KEEP_VERSIONS`, 3).

Output: `old_version`, `new_version`, `current`, `switched`,
`old_aliases`, `new_aliases`, `changed` (the aliases that now resolve to
another model), `release_notes` (Claude Code's changelog),
`installed_versions`.

#### When an update fails

The network is down, the registry refuses, a package does not match its
checksum, the disk is full, the new version does not start or does not pass
its probe: the node fails and says why, what was downloaded goes, and **the
version in use stays**; the steps run on it as before. The plugin tries the
same update again (the same `version` and `switch`) a minute later, then
after twice the time each try, up to `CLAUDE_RETRY_MAX_MINUTES` (60), until
one works; an `update` that a pipeline or a person runs meanwhile is made at
once, and takes its place. `<agent>.version` says what fails and since when.
A restart of the container does not lose it: the failure is in the volume,
with the next try. A `version` the registry does not have is a mistake of
the call: the node fails, and nothing is tried again.

Only when **no version is installed** (the first start) are the steps
refused: at once, with the reason, since when, and the time of the next try.
gosidian keeps a task of a team's waiting until that time and tells the
team, as for a provider's limit; `update` tries at once.

### The update request

Claude Code is meant to run at its newest version, and a version brings
the models its aliases resolve to. A pipeline of the owner's checks each
day and decides with the probe's result:

- the new version is installed and probed aside (`switch: false`);
- when every alias resolves to the **same model** as before, a second
  `update` puts it in use: it is installed already, so only the probe runs
  again, after the running steps end;
- when **an alias moves to another model**, the pipeline writes a request
  with the aliases before and after, and the switch waits for whoever
  approves it: a second pipeline, started by the commit of the request
  note, runs `update` with that `version` once its status says so.

```yaml
trigger: {on: schedule, every: "day 07:00"}
nodes:
  - id: check
    use: claude.version
  - id: prepare
    use: claude.update
    when: "{{ check.update_available }}"
    with: {version: "{{ check.latest }}", switch: false}
    timeout: 14m
  - id: decide
    use: starlark
    when: "{{ check.update_available }}"
    with:
      input: {p: "{{ prepare }}"}
      code: |
        same = len(input["p"]["changed"]) == 0
        output = {"apply": same, "ask": not same, "version": input["p"]["new_version"]}
  - id: apply
    use: claude.update
    when: "{{ decide.apply }}"
    with: {version: "{{ decide.version }}"}
    timeout: 14m
  - id: request
    use: note.write
    when: "{{ decide.ask }}"
    with:
      path: "requests/claude-code-{{ decide.version }}.md"
      frontmatter: {status: pending, version: "{{ decide.version }}"}
      body: |
        Aliases before: {{ prepare.old_aliases }}
        Aliases after: {{ prepare.new_aliases }}
        Release notes: {{ prepare.release_notes }}
```

A version that fails its probe is never put in use: the step fails and
says why. An update that keeps failing stops no step, so nobody notices
unless the pipeline says it, for example with the `notify` plugin:

```yaml
  - id: tell
    use: notify.send
    when: "{{ check.update_failed }}"
    with:
      to: ["#team/agents"]
      title: "Claude Code does not update"
      text: "On {{ check.installed }}, since {{ check.failed_update.since }}: {{ check.failed_update.error }}"
```

### `<agent>.usage`

| Setting | Default | |
|---|---|---|
| `max_age` | 300 | seconds: older values are read again |
| `steps` | 20 | how many of the project's last steps to give (at most 1000) |
| `since` | | only the steps that ended after this time (RFC 3339) |

Output, the same block as a step's `subscription`:
`applicable`, `source`, `read_at`, `status`, `session` and `week` (each
`used_percent`, `left_percent`, `resets_at`, `status`), `week_models`
(when the API gives a model's weekly window), `representative_claim` (the
window that limits first). Without a subscription (an API key, or no
Anthropic endpoint): `applicable: false`. And:

- `min_left_percent`: the preset's share of the session and of the week
  the steps leave free;
- `steps`: the last steps of the project that calls (the pipeline's, or
  the one an agent calls the tool for), newest first, never another
  project's; each `at` (when it ended),
  `seconds`, `project` and `run` (gosidian's), `model` (its id),
  `endpoint`, `effort`,
  `subtype`, `turns`, `tokens` (and `input`, `output`, `cache_read`,
  `cache_write`), `cost`, `claude_code`, `repo` (`name`, `branch`,
  `commit`); a step that failed has `error` and the model (and the
  repository) it asked for. The plugin keeps the last
  `CLAUDE_KEEP_STEPS` in its volume (`steps.json`), those of every
  project together, across restarts.

A dashboard is a pipeline that reads `usage` each hour (`every: "hour
:05"`, after gosidian 2.93) and writes a note.

The values come from the `anthropic-ratelimit-unified-*` headers of the
API's answers (`5h` and `7d`: utilization, reset, status), which the proxy
keeps. Claude Code's `/usage` reads `GET /api/oauth/usage` instead, which
needs a token with the `user:profile` scope: one from `claude setup-token`
has only `user:inference` and gets 403, so the plugin tries it once and
then keeps to the headers. Values older than `max_age` are read again with
a request of one token to the cheapest model.

### `<agent>.pr`

Only with a repository that has `pr` in the preset. It merges or closes a
pull request a step opened, with the preset's token, then deletes its
branch: a pipeline, or the coordinator of a team of agents, takes the
agent's work or drops it. Only a pull request of the repository itself
(the URL of another fails), from a branch under the preset's prefix
(`agent/`): any other fails the node before anything changes. It needs no
files and no MCP.

| Setting | Default | |
|---|---|---|
| `repo` | required | a repository of the preset with `pr` |
| `number`, `url` | one of them | the pull request: its number, or its URL as `run` gives it (`repo.pr_url`) |
| `action` | required | `merge` (into its base) or `close` (unmerged) |
| `style` | `merge` | how a merge is made, Gitea's `Do`: `merge`, `rebase` or `squash` |
| `delete_branch` | true | then delete the pull request's branch; never a protected one |
| `title`, `message` | Gitea's | the merge commit's |

Output: `repo`, `number`, `url`, `action`, `branch` (the pull request's),
`merged`, `closed`, `sha` (the merge commit, when merged),
`branch_deleted` (the branch is gone: deleted now, or before) and `note`
(a merge or a close done already, a branch kept and why). A pull request
merged or closed already is no error, so a retry finds it as it is.
Gitea's refusals fail the node with their status: 405 (not mergeable, or
not yet), 409 (a conflict with the base), 404. A branch Gitea does not
delete leaves the merge or the close as it is, and `note` says why.

```yaml
- id: take
  use: claude.pr
  with:
    repo: app
    url: "{{ agent.repo.pr_url }}"
    action: merge
    style: squash
```

## Environment

| Variable | Default | |
|---|---|---|
| `GOSIDIAN_PLUGIN_TOKEN` | empty | the bearer token gosidian sends; empty: none |
| `CLAUDE_PRESET` | `/etc/gosidian-claude/preset.yaml` | the preset |
| `CLAUDE_VERSIONS_DIR` | `/var/lib/gosidian-claude` | the versions of Claude Code (a volume) |
| `CLAUDE_KEEP_VERSIONS` | 3 | versions kept installed |
| `CLAUDE_RETRY_MAX_MINUTES` | 60 | the longest wait before an update that failed is tried again (at least 1, at most 34560) |
| `CLAUDE_KEEP_STEPS` | 200 | the last steps kept in the volume for `usage`, those of every project together |
| `CLAUDE_NPM_REGISTRY` | `https://registry.npmjs.org` | where Claude Code comes from |
| `CLAUDE_WORKERS` | 1 | steps at once (at most 8 as root, a user each), the `max_concurrent` of `run` in the manifest: gosidian queues the others. Another number is another manifest, to accept again |
| `CLAUDE_RUNS_DIR` | `/tmp/gosidian-claude` | the steps' folders |
| `CLAUDE_MAX_FILES_BYTES` | 256 MiB | the files of one step together |
| `CLAUDE_MAX_OUT_FILES`, `CLAUDE_MAX_OUT_BYTES` | 50, 50 MiB | the files given back |
| `CLAUDE_UID`, `CLAUDE_GID` | 10001 | the first slot's user and group, as root |
| `PORT` | 8000 | MCP at `/mcp`, `GET /health` without a token |

`/health` says the version in use (`claude_code`) and what the store is
doing (`state`), and with no version installed why (`error`). A step that
comes during the first install waits for it; after one that failed it is
refused until the next works ([when an update fails](#when-an-update-fails)).

## Building and testing

```bash
docker build --build-arg VERSION=0.7.0 --build-context kit=agent-kit -t gosidian-claude:0.7.0 claude/
claude/scripts/test.sh               # types and tests, in the image's Node
claude/scripts/separation-test.sh    # the image as in production: users, secrets, links, leftovers
TOKEN_FILE=… claude/scripts/smoke-test.sh   # the real Claude Code and API: install, probe, run, version, usage
```

The tests need neither Claude Code nor a credential: a fake Claude Code
(`test/fake-claude.ts`) and a fake API (`test/mock-api.ts`) stand in, and
the events of a session recorded from Claude Code 2.1.301 are in
`test/fixtures/`. The smoke test spends a few requests of the subscription,
and never prints the token. The image is built for amd64.

## Licenses

MIT, like gosidian. Claude Code is not in the image, and is Anthropic's;
the other packages are under their own licenses: see
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
