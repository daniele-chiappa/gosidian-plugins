// The sub-agents of a step (with.agents), with the fake Claude Code: what
// their definitions hold, that none has more than the step, where the file
// is, what the output says and counts, and what refuses the step before
// Claude Code starts.
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { mockAPI } from "./mock-api.ts";
import { bareRepo, fake, git, LOCAL_KEY, mcpEndpoint, preset, testEnv, twoEndpoints } from "./helpers.ts";
import { AGENTS_FROM, subAgentsOf } from "../src/agents.ts";
import { agentPrompt, runStep, type Env } from "../src/run.ts";

const never = new AbortController().signal;
const REVIEWER = { name: "reviewer", description: "Reads a change and says what is wrong", prompt: "You review.", tools: ["Read", "Grep", "WebSearch", "Agent"] };
const WRITER = { name: "writer", description: "Writes the text", prompt: "You write." };

async function withAgents(fn: (env: Env, api: Awaited<ReturnType<typeof mockAPI>>) => Promise<void>, o: { extra?: string; version?: string } = {}) {
  const api = await mockAPI();
  const te = await testEnv(preset(api.url, o.extra), { install: false });
  te.registry.tags.latest = o.version ?? AGENTS_FROM;
  await te.env.versions.ensure();
  await te.env.versions.probing;
  try {
    await fn(te.env, api);
  } finally {
    await te.close();
    await api.close();
  }
}

const envOf = (res: { files: { name: string; data: Buffer }[] }) => JSON.parse(res.files.find((f) => f.name === "env.json")!.data.toString());

test("a step's sub-agents: their tools within the step's, its model for all, their spend in the step's", async () => {
  await withAgents(async (env, api) => {
    const res = await runStep(env, { prompt: fake({ env: true, agents: ["reviewer", "reviewer", "writer"] }), system: "You are the lead.", model: "sonnet", tools: ["Read", "Grep", "Write"], max_turns: 7, agents: [REVIEWER, WRITER] }, undefined, never);
    const o: any = res.output;
    assert.deepEqual(o.agents, [
      { name: "reviewer", tools: ["Read", "Grep"], left_out: ["WebSearch", "Agent"], calls: 2 },
      { name: "writer", tools: ["Read", "Grep", "Write"], calls: 1 },
    ]);
    const seen = envOf(res);
    assert.deepEqual(Object.keys(seen.agents), ["reviewer", "writer"]);
    assert.deepEqual(Object.keys(seen.agents.reviewer).sort(), ["description", "maxTurns", "prompt", "tools"], "no permission, server, hook or model of its own");
    assert.deepEqual(seen.agents.reviewer.tools, ["Read", "Grep"]);
    assert.equal(seen.agents.reviewer.maxTurns, 7);
    // Its prompt is its own: the workspace, the preset's instructions, the
    // note's words, not the role's.
    assert.match(seen.agents.reviewer.prompt, /^## Workspace\n[^]*You cannot write files[^]*Rispondi in italiano\.\n\nYou review\.\n$/);
    assert.match(seen.agents.writer.prompt, /Write the files you produce in the folder out\//);
    assert.doesNotMatch(seen.agents.writer.prompt, /You are the lead/);
    const arg = (n: string) => seen.argv[seen.argv.indexOf(n) + 1];
    assert.equal(arg("--tools"), "Read,Grep,Write,Agent");
    assert.equal(arg("--allowedTools"), "Read,Grep,Write,Agent");
    assert.equal(seen.env.CLAUDE_CODE_SUBAGENT_MODEL, arg("--model"));
    assert.equal(seen.env.CLAUDE_CODE_SUBAGENT_MODEL_FORCE, "1");
    assert.equal(seen.env.CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS, "1");
    assert.equal(seen.env.CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH, "1");
    // The step's turns and tools are the agent's own; the tokens and the
    // cost are everybody's.
    assert.deepEqual(o.tools, { Agent: 3 });
    assert.equal(o.text, "ok");
    assert.equal(o.cost, 0.0492);
    assert.equal(o.usage.total_tokens, 4 * 1155);
    const models = api.requests.filter((r: any) => r.path.startsWith("/v1/messages")).map((r: any) => r.body?.model);
    assert.ok(models.every((m: string) => !m?.includes("opus")), `the model Claude asked for is not used: ${models}`);
  });
});

test("the sub-agents' tokens count in the step's limit", async () => {
  await withAgents(async (env) => {
    await assert.rejects(runStep(env, { prompt: fake({ agents: ["writer", "writer", "writer"] }), max_tokens: 2000, agents: [WRITER] }, undefined, never), /max_tokens|2000 tokens/);
  });
});

test("a repository with .claude/agents of its own: untouched, and nothing of the step's in the commit", async () => {
  const bare = bareRepo();
  const dir = path.dirname(bare);
  try {
    const seed = path.join(dir, "seed");
    fs.mkdirSync(path.join(seed, ".claude", "agents"), { recursive: true });
    fs.writeFileSync(path.join(seed, ".claude", "agents", "writer.md"), "---\nname: writer\n---\nThe repository's own.\n");
    git(seed, "add", ".");
    git(seed, "commit", "--quiet", "-m", "agents");
    git(seed, "push", "--quiet", bare, "main");
    await withAgents(async (env) => {
      const res = await runStep(env, { prompt: fake({ env: true, agents: ["writer"], edit: { "repo/a.txt": "one\n" } }), access: "edit", repo: { name: "app" }, agents: [WRITER] }, undefined, never);
      const o: any = res.output;
      assert.deepEqual(o.repo.files, ["a.txt"]);
      assert.equal(git(bare, "show", `${o.repo.branch}:.claude/agents/writer.md`), "---\nname: writer\n---\nThe repository's own.\n");
      const seen = envOf(res);
      assert.match(seen.agents.writer.prompt, /## Repository\nThe repository app is checked out/);
      assert.match(seen.agents.writer.prompt, /You write\.\n$/);
      const file = seen.argv[seen.argv.indexOf("--agents") + 1];
      assert.ok(!file.startsWith(seen.cwd + "/"), "outside the working folder");
    }, { extra: `repos:\n  - {name: app, url: "${bare}"}` });
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("gosidian's MCP: a sub-agent has the step's, unless its tools leave it out", async () => {
  const mcp = await mcpEndpoint("t0ken");
  try {
    await withAgents(async (env) => {
      const meta = { "gosidian/mcp_url": mcp.url, "gosidian/mcp_token": "t0ken" };
      const reader = { name: "reader", description: "Reads the vault", prompt: "You read.", tools: ["mcp__gosidian__memory_get", "mcp__other__x"] };
      const res = await runStep(env, { prompt: fake({ env: true }), tools: ["Read"], mcp: "read", agents: [REVIEWER, WRITER, reader] }, undefined, never, 0, meta);
      const defs = envOf(res).agents;
      assert.deepEqual(defs.reviewer.tools, ["Read"]);
      assert.doesNotMatch(defs.reviewer.prompt, /## gosidian/);
      assert.deepEqual(defs.writer.tools, ["Read", "mcp__gosidian__*"]);
      assert.match(defs.writer.prompt, /reads the vault of the run's project/);
      assert.deepEqual(defs.reader.tools, ["mcp__gosidian__memory_get"]);
      assert.ok(!JSON.stringify(defs).includes("t0ken"));
    }, { extra: "mcp: [read]" });
  } finally {
    await mcp.close();
  }
});

test("on a compatible endpoint the sub-agents run on the step's model too", async () => {
  const api = await mockAPI();
  const local = await mockAPI({ prefix: "/api" });
  const te = await testEnv(twoEndpoints(api.url, local.url), { install: false });
  te.registry.tags.latest = AGENTS_FROM;
  await te.env.versions.ensure();
  try {
    const res = await runStep(te.env, { prompt: fake({ env: true, agents: ["writer"] }), model: "qwen", agents: [WRITER] }, undefined, never);
    assert.equal(envOf(res).env.CLAUDE_CODE_SUBAGENT_MODEL, "qwen");
    assert.equal((res.output as any).agents[0].calls, 1);
    const o: any = res.output;
    assert.equal(o.usage.total_tokens, 2 * 1155);
    assert.equal(o.cost, 0.000545, "the preset's prices, on every request");
    assert.deepEqual(new Set(local.requests.map((r: any) => r.body?.model)), new Set(["qwen/qwen3-coder"]));
    assert.ok(!JSON.stringify(o).includes(LOCAL_KEY));
  } finally {
    await te.close();
    await local.close();
    await api.close();
  }
});

test("without sub-agents a step is as before: no Agent tool, no variable, an older version", async () => {
  await withAgents(async (env) => {
    for (const agents of [undefined, []]) {
      const res = await runStep(env, { prompt: fake({ env: true }), tools: ["Read"], ...(agents ? { agents } : {}) }, undefined, never);
      const seen = envOf(res);
      assert.ok(!seen.argv.includes("--agents"));
      assert.equal(seen.argv[seen.argv.indexOf("--tools") + 1], "Read");
      assert.deepEqual(Object.keys(seen.env).filter((k) => /AGENT|FORK/.test(k)), []);
      assert.equal((res.output as any).agents, undefined);
    }
  }, { version: "2.0.0" });
});

test("what refuses the step before Claude Code starts", async () => {
  await withAgents(async (env, api) => {
    const before = api.requests.length;
    const no = (agents: unknown[], why: RegExp, more: object = {}) => assert.rejects(runStep(env, { prompt: fake({}), tools: ["Read"], agents, ...more }, undefined, never), why);
    await no([WRITER, { ...REVIEWER, name: "writer" }], /two agents are named writer/);
    await no([{ ...REVIEWER, tools: ["Bash", "Edit"] }], /reviewer: none of its tools \(Bash, Edit\) is among the step's \(Read\)/);
    await no([WRITER], /writer: the step has no tools to give it/, { tools: [] });
    await no([{ ...WRITER, name: "-x" }], /pattern/);
    await no([{ ...WRITER, permissionMode: "bypassPermissions" }], /additional properties/);
    await no([{ name: "x", description: "", prompt: "p" }], /fewer than 1/);
    assert.equal(api.requests.length, before, "no request");
  });
  await withAgents(async (env) => {
    await assert.rejects(runStep(env, { prompt: fake({}), agents: [WRITER] }, undefined, never), { message: "with.agents needs Claude Code 2.1.281 or later, and 2.1.280 is in use: run the node update" });
  }, { version: "2.1.280" });
});

test("subAgentsOf and agentPrompt: no Agent for a sub-agent even when the step has it", () => {
  const [a] = subAgentsOf([WRITER], ["Read", "Agent"]);
  assert.deepEqual(a.tools, ["Read"]);
  const p = preset("http://api.test");
  assert.match(agentPrompt(p, a, ["a.md"]), /in\/ of your working directory: a\.md/);
});
