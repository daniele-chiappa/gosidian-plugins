// A fake Claude Code for the tests: --version, --help, and -p, which plays
// a scenario the prompt names (FAKE:{…}) the way Claude Code does: the init
// event, a request through ANTHROPIC_BASE_URL with the step's key (and a
// background one with haiku's model), the files it writes, the tool calls,
// and the result event. Its version comes from the wrapper the fake
// installer writes (--fake-version): a version 1.x resolves the aliases to
// models of the 4.5 generation, which take no effort, a newer one to the
// 5.5; a version with "broken" fails. With ANTHROPIC_DEFAULT_SONNET_MODEL
// (a compatible endpoint) the model is the one given, and its requests carry
// an effort all the same (high without --effort), as 2.1.304's do to a
// model it does not know. The MCP servers of --mcp-config are connected as
// Claude Code does, ${VAR} in their url and headers read from its
// environment, and the init event says their state. A step that keeps its
// session (--session-id, or --resume of one in any project's folder of
// $HOME/.claude/projects, as 2.1.352 does) writes a line per prompt and
// answer to it, with the scenario's say; recall answers with the says of
// the session's earlier prompts, and bloat adds that many bytes. A resumed
// session's result counts the whole session, as 2.1.353's does: its cost
// and usage are those of every step so far.
// With --agents (a file, as 2.1.281 reads in print mode) the scenario's
// agents names those it starts, each a call of the Agent tool, a request
// and a message of its own, whose cost and tokens the result's
// total_cost_usd and modelUsage count and its usage does not (Claude Code's
// documentation, cost-tracking).
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";

const args = process.argv.slice(2);
let version = "0.0.0";
if (args[0] === "--fake-version") {
  version = args[1];
  args.splice(0, 2);
}
const out = (o: unknown) => process.stdout.write(JSON.stringify(o) + "\n");

if (args.includes("--version")) {
  console.log(`${version} (Claude Code)`);
  process.exit(0);
}
if (args.includes("--help")) {
  console.log(`Usage: claude [options] [command] [prompt]

Options:
  --effort <level>                      Effort level for the current session
                                        (low, medium, high, xhigh, max)
  --json-schema <schema>                JSON Schema for structured output
  -r, --resume [value]                  Resume a conversation by session ID or
  --session-id <uuid>                   Use a specific session ID for the
  --system-prompt-snapshot <on|off>     Record the system prompt once per`);
  process.exit(0);
}

const opt = (name: string) => {
  const i = args.indexOf(name);
  return i >= 0 ? args[i + 1] : undefined;
};
const prompt = fs.readFileSync(0, "utf8");
const sc: any = prompt.startsWith("FAKE:") ? JSON.parse(prompt.slice(5)) : {};

// The session: the file of the one --resume names, which must be there, or
// a new one's in the working folder's.
const projects = path.join(process.env.HOME ?? "", ".claude", "projects");
let sessionFile: string | undefined;
let earlier: string[] = [];
if (opt("--resume")) {
  const id = opt("--resume")!;
  const dirs = fs.existsSync(projects) ? fs.readdirSync(projects) : [];
  const dir = dirs.find((d) => fs.existsSync(path.join(projects, d, `${id}.jsonl`)));
  if (!dir) {
    process.stderr.write(`No conversation found with session ID: ${id}\n`);
    process.exit(1);
  }
  sessionFile = path.join(projects, dir, `${id}.jsonl`);
  earlier = fs.readFileSync(sessionFile, "utf8").split("\n").filter(Boolean).map((l) => JSON.parse(l)).filter((e) => e.type === "user").map((e) => e.say ?? "");
} else if (opt("--session-id")) {
  sessionFile = path.join(projects, process.cwd().replace(/[^A-Za-z0-9]/g, "-"), `${opt("--session-id")}.jsonl`);
}
if (sc.recall) sc.text = earlier.join(",") || "(nothing)";
const old = version.startsWith("1.");
const alias = opt("--model") ?? "sonnet";
const pinned = Boolean(process.env.ANTHROPIC_DEFAULT_SONNET_MODEL);
const model = pinned || alias.startsWith("claude-") ? alias : old ? `claude-${alias}-4-5-20251001` : `claude-${alias}-5-5`;
const effort = opt("--effort") ?? (pinned ? "high" : undefined);
const hasEffort = pinned || !model.includes("4-5");

// mcpServers connects each http server of --mcp-config with an initialize
// request: connected when it answers 200.
const expand = (v: string) => v.replace(/\$\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (_, k) => process.env[k] ?? "");
const mcpServers: { name: string; status: string }[] = [];
for (const [name, srv] of Object.entries<any>(JSON.parse(opt("--mcp-config") ?? "{}").mcpServers ?? {})) {
  const headers = Object.fromEntries(Object.entries<string>(srv.headers ?? {}).map(([k, v]) => [k, expand(v)]));
  const ok = await fetch(expand(srv.url), {
    method: "POST",
    headers: { ...headers, "content-type": "application/json", accept: "application/json, text/event-stream" },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "initialize", params: { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "fake-claude", version } } }),
  }).then((r) => r.status === 200, () => false);
  mcpServers.push({ name, status: ok ? "connected" : "failed" });
}

out({ type: "system", subtype: "init", cwd: process.cwd(), tools: (opt("--tools") ?? "").split(",").filter(Boolean), mcp_servers: mcpServers, model, claude_code_version: version, per_turn_effort_active: hasEffort });

if (version.includes("broken")) {
  process.stderr.write("Error: this version is broken\n");
  process.exit(1);
}

const body = {
  model,
  max_tokens: 1000,
  stream: true,
  messages: [{ role: "user", content: prompt }],
  ...(hasEffort ? { output_config: { effort: effort ?? "medium" } } : { thinking: { type: "enabled", budget_tokens: 100 } }),
};
const r = await fetch(`${process.env.ANTHROPIC_BASE_URL}/v1/messages?beta=true`, {
  method: "POST",
  headers: { "x-api-key": process.env.ANTHROPIC_API_KEY ?? "", "anthropic-version": "2023-06-01", "anthropic-beta": "claude-code-20250219", "content-type": "application/json" },
  body: JSON.stringify(body),
});
const answer = await r.text();
// A background task (a title, say): haiku's model, no stream.
if (sc.background && r.ok) {
  const b = await fetch(`${process.env.ANTHROPIC_BASE_URL}/v1/messages`, {
    method: "POST",
    headers: { "x-api-key": process.env.ANTHROPIC_API_KEY ?? "", "anthropic-version": "2023-06-01", "content-type": "application/json" },
    body: JSON.stringify({ model: process.env.ANTHROPIC_DEFAULT_HAIKU_MODEL ?? "claude-haiku-5-5", max_tokens: 50, messages: [{ role: "user", content: "a title" }] }),
  });
  await b.text();
}
// The sub-agents the scenario starts: one that is not defined ends the run.
const defs: Record<string, any> = opt("--agents") ? JSON.parse(fs.readFileSync(opt("--agents")!, "utf8")) : {};
const started: string[] = sc.agents ?? [];
for (const [i, name] of started.entries()) {
  if (!defs[name]) {
    process.stderr.write(`Agent type '${name}' not found. Available agents: ${Object.keys(defs).join(", ")}\n`);
    process.exit(1);
  }
  out({ type: "assistant", message: { id: `msg_a${i}`, type: "message", role: "assistant", model, content: [{ type: "tool_use", id: `toolu_a${i}`, name: "Agent", input: { description: "work", prompt: "do it", subagent_type: name, model: "opus" } }] }, parent_tool_use_id: null });
  const a = await fetch(`${process.env.ANTHROPIC_BASE_URL}/v1/messages?beta=true`, {
    method: "POST",
    headers: { "x-api-key": process.env.ANTHROPIC_API_KEY ?? "", "anthropic-version": "2023-06-01", "content-type": "application/json" },
    body: JSON.stringify({ ...body, model: process.env.CLAUDE_CODE_SUBAGENT_MODEL_FORCE === "1" ? model : "claude-opus-5-5", system: defs[name].prompt }),
  });
  await a.text();
  out({ type: "assistant", message: { id: `msg_s${i}`, type: "message", role: "assistant", model, content: [{ type: "tool_use", id: `toolu_s${i}`, name: "Read", input: {} }, { type: "text", text: "a sub-agent's words" }] }, parent_tool_use_id: `toolu_a${i}` });
}
const all = 1 + started.length;
const steps = 1 + earlier.length;
const result = (o: Record<string, unknown>) => ({
  type: "result",
  subtype: "success",
  is_error: false,
  num_turns: sc.turns ?? 1,
  result: sc.text ?? "ok",
  total_cost_usd: Number((0.0123 * steps * all).toFixed(6)),
  usage: { input_tokens: 100 * steps, output_tokens: 5 * steps, cache_read_input_tokens: 1000 * steps, cache_creation_input_tokens: 50 * steps },
  modelUsage: { [model]: { inputTokens: 100 * all, outputTokens: 5 * all, cacheReadInputTokens: 1000 * all, cacheCreationInputTokens: 50 * all, costUSD: 0.0123 * all } },
  permission_denials: sc.denials ?? [],
  terminal_reason: "completed",
  stop_reason: sc.stop_reason ?? "end_turn",
  ...o,
});
if (!r.ok) {
  out(result({ is_error: true, result: `API Error: ${r.status} ${answer}`, api_error_status: r.status }));
  process.exit(1);
}
for (const [name, content] of Object.entries(sc.write ?? {})) fs.writeFileSync(path.join("out", name), String(content));
// edit writes files under the working folder (repo/a.txt), as Write and
// Edit would.
for (const [name, content] of Object.entries(sc.edit ?? {})) {
  fs.mkdirSync(path.dirname(name), { recursive: true });
  fs.writeFileSync(name, String(content));
}
if (sc.env) {
  const gitconfig = path.join(process.env.HOME ?? "", ".gitconfig");
  fs.writeFileSync("out/env.json", JSON.stringify({
    env: process.env,
    argv: args,
    cwd: process.cwd(),
    cwd_mode: fs.statSync(".").mode & 0o7777,
    system: fs.readFileSync((opt("--append-system-prompt-file") ?? opt("--system-prompt-file"))!, "utf8"),
    in: fs.readdirSync("in"),
    agents: defs,
    ...(fs.existsSync(gitconfig) ? { gitconfig: fs.readFileSync(gitconfig, "utf8") } : {}),
  }));
}
// sh runs a command the way the Bash tool would (separation-test.sh), and
// keeps what it printed in out/sh.txt.
if (sc.sh) {
  const r = spawnSync("/bin/sh", ["-c", sc.sh], { encoding: "utf8", timeout: 20_000 });
  fs.writeFileSync("out/sh.txt", (r.stdout ?? "") + (r.stderr ?? ""));
}
if (sc.sleep) await new Promise((ok) => setTimeout(ok, sc.sleep * 1000));
// calls are tool_use blocks, an assistant event each (as Claude Code
// streams them), the first again as it would be repeated.
const calls: string[] = sc.calls ?? [];
calls.forEach((name, i) => {
  const block = { type: "tool_use", id: `toolu_${i + 1}`, name, input: {} };
  out({ type: "assistant", message: { id: "msg_0", type: "message", role: "assistant", model, content: [block] }, parent_tool_use_id: null });
  if (i === 0) out({ type: "assistant", message: { id: "msg_0", type: "message", role: "assistant", model, content: [block] }, parent_tool_use_id: null });
});
out({ type: "assistant", message: { id: "msg_1", type: "message", role: "assistant", model, content: [{ type: "text", text: sc.text ?? "ok" }] }, parent_tool_use_id: null });
if (sc.noresult) {
  process.stderr.write("Error: something went wrong\n");
  process.exit(1);
}
if (sessionFile) {
  fs.mkdirSync(path.dirname(sessionFile), { recursive: true, mode: 0o700 });
  fs.appendFileSync(sessionFile, JSON.stringify({ type: "user", say: sc.say ?? "", cwd: process.cwd() }) + "\n" + JSON.stringify({ type: "assistant", text: sc.text ?? "ok", pad: "x".repeat(sc.bloat ?? 0) }) + "\n", { mode: 0o600 });
}
const schema = opt("--json-schema");
out(result({
  ...(sc.subtype ? { subtype: sc.subtype, is_error: sc.subtype !== "success", errors: sc.errors ?? [] } : {}),
  ...(schema && sc.structured !== undefined ? { structured_output: sc.structured } : {}),
}));
process.exit(sc.subtype && sc.subtype !== "success" ? 1 : 0);
