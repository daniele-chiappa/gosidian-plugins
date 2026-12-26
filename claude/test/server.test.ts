// The plugin as gosidian sees it: the bearer, the manifest (nodes for the
// pipelines, tools with their access for the agents), run with the tokens
// left in its _meta and a file given back as a resource, version, update
// and usage; a preset with repositories and gosidian's MCP; pr on a fake
// Gitea.
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";
import { mockAPI } from "./mock-api.ts";
import { bareRepo, fake, FakeInstaller, FakeRegistry, fakeGitea, git, mcpEndpoint, preset, TOKEN } from "./helpers.ts";
import { Ajv } from "ajv";
import { parsePreset, versionOutput } from "../src/preset.ts";
import { manifest, start } from "../src/server.ts";

test("gosidian's view: bearer, manifest, run, version, update, usage", async () => {
  const api = await mockAPI();
  const runsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const versionsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-v-"));
  const logs: string[] = [];
  const registry = new FakeRegistry({ latest: "1.0.0" });
  const app = await start({
    preset: preset(api.url),
    credentials: { anthropic: TOKEN },
    token: "t0k",
    port: 0,
    workers: 1,
    versionsDir,
    installer: new FakeInstaller(),
    registry,
    env: { runsDir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: (m, f) => void logs.push(JSON.stringify({ m, ...f })) },
  });
  const url = `http://127.0.0.1:${(app.server.address() as any).port}`;
  try {
    assert.equal((await fetch(url + "/mcp", { method: "POST", body: "{}" })).status, 401);
    let health = await (await fetch(url + "/health")).json();
    assert.equal(health.agent, "claude-test");
    assert.equal(health.claude_code, null, "nothing installed before the first install");
    await app.versions.ensure();
    await app.versions.probing;
    health = await (await fetch(url + "/health")).json();
    assert.equal(health.claude_code, "1.0.0");

    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url + "/mcp"), { requestInit: { headers: { Authorization: "Bearer t0k" } } }));
    const man: any = (await client.callTool({ name: "gosidian_manifest", arguments: {} })).structuredContent;
    assert.equal(man.name, "claude-test");
    assert.equal(man.gosidian, 1);
    assert.deepEqual(man.nodes.map((n: any) => [n.name, n.tool]), [["run", "run"], ["version", "version"], ["update", "update"], ["usage", "usage"]]);
    assert.deepEqual(man.tools.map((n: any) => [n.name, n.access]), [["run", "write"], ["version", "read"], ["update", "write"], ["usage", "read"]]);
    assert.equal(man.nodes[0].contract, "agent-run/1");
    assert.equal(man.nodes[1].contract, undefined);
    assert.equal(man.nodes[0].mcp, undefined, "no MCP in the preset");
    for (const k of ["repo", "mcp"]) {
      assert.equal(man.nodes[0].input_schema.properties[k], undefined, k);
      assert.equal(man.nodes[0].output_schema.properties[k], undefined, k);
    }
    assert.deepEqual(man.nodes[0].files, ["files"]);
    assert.equal(man.nodes[0].file_refs, true);
    assert.equal(man.nodes[1].files, undefined);
    assert.deepEqual(man.permissions, { files: true, network: ["gosidian", new URL(api.url).host, "registry.npmjs.org"] });
    assert.deepEqual(man.nodes[0].input_schema.properties.model.enum, ["sonnet", "haiku"]);
    const listed = await client.listTools();
    assert.deepEqual(listed.tools.map((t) => t.name), ["gosidian_manifest", "run", "version", "update", "usage"]);

    const res: any = await client.callTool({ name: "run", arguments: { prompt: fake({ write: { "fig 1.md": "x" }, text: "ok ![](fig 1.md)" }), tools: ["Write"] }, _meta: { "gosidian/llm_tokens_left": 5000, "gosidian/project": "rag", "gosidian/run": "r-1" } });
    assert.ok(!res.isError, JSON.stringify(res.content));
    assert.equal(res.structuredContent.text, "ok ![](fig 1.md)");
    assert.equal(res.structuredContent.usage.total_tokens, 1155);
    assert.deepEqual(res.structuredContent.model, { name: "sonnet", id: "claude-sonnet-4-5-20251001", endpoint: "anthropic" });
    const resource = res.content.find((c: any) => c.type === "resource");
    assert.equal(decodeURIComponent(new URL(resource.resource.uri).pathname), "/fig 1.md");
    assert.equal(Buffer.from(resource.resource.blob, "base64").toString(), "x");

    const bad: any = await client.callTool({ name: "run", arguments: { prompt: "x", model: "opus" }, _meta: { "gosidian/project": "rag" } });
    assert.ok(bad.isError);
    assert.match(bad.content[0].text, /allowed values/);
    await new Promise((ok) => setTimeout(ok, 5)); // the steps differ by their time
    const none: any = await client.callTool({ name: "run", arguments: { prompt: "x" }, _meta: { "gosidian/llm_tokens_left": 0, "gosidian/project": "rag" } });
    assert.match(none.content[0].text, /no language-model tokens left/);

    registry.tags.latest = "2.0.0";
    const ver: any = (await client.callTool({ name: "version", arguments: {} })).structuredContent;
    assert.equal(ver.installed, "1.0.0");
    assert.equal(ver.latest, "2.0.0");
    assert.equal(ver.update_available, true);
    assert.deepEqual(ver.aliases, { sonnet: "claude-sonnet-4-5-20251001", haiku: "claude-haiku-4-5-20251001" });
    assert.deepEqual(ver.models, [
      { id: "claude-haiku-5-5", display_name: "Claude Haiku 5.5", effort: ["low", "medium", "high", "xhigh", "max"] },
      { id: "claude-haiku-4-5-20251001", display_name: "Claude Haiku 4.5", effort: [] },
    ]);

    const aside: any = (await client.callTool({ name: "update", arguments: { switch: false } })).structuredContent;
    assert.equal(aside.switched, false);
    assert.equal(aside.new_version, "2.0.0");
    assert.deepEqual(aside.new_aliases, { sonnet: "claude-sonnet-5-5", haiku: "claude-haiku-5-5" });
    assert.equal(aside.release_notes, "https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md");
    const sw: any = (await client.callTool({ name: "update", arguments: {} })).structuredContent;
    assert.equal(sw.switched, true);
    assert.equal(sw.current, "2.0.0");
    const badUpdate: any = await client.callTool({ name: "update", arguments: { version: "newest" } });
    assert.ok(badUpdate.isError);

    const _meta = { "gosidian/project": "rag" };
    const usage: any = (await client.callTool({ name: "usage", arguments: { max_age: 0 }, _meta })).structuredContent;
    assert.equal(usage.applicable, true);
    assert.equal(usage.source, "headers");
    assert.equal(usage.session.left_percent, 75);
    assert.equal(usage.week.used_percent, 50);
    assert.equal(typeof usage.min_left_percent.session, "number");
    // The steps, newest first: the one that ran, then the two that failed.
    assert.deepEqual(usage.steps.map((s: any) => [s.model, s.error ? "error" : s.subtype]), [
      [undefined, "error"],
      ["opus", "error"],
      ["claude-sonnet-4-5-20251001", "success"],
    ]);
    assert.match(usage.steps[0].error, /no language-model tokens left/);
    assert.equal(usage.steps[2].tokens, 1155);
    assert.equal(usage.steps[2].project, "rag");
    assert.equal(usage.steps[2].run, "r-1");
    assert.equal(usage.steps[2].claude_code, "1.0.0");
    assert.equal(usage.steps[2].endpoint, "anthropic");
    const one: any = (await client.callTool({ name: "usage", arguments: { steps: 1 }, _meta })).structuredContent;
    assert.equal(one.steps.length, 1);
    const since: any = (await client.callTool({ name: "usage", arguments: { since: usage.steps[1].at }, _meta })).structuredContent;
    assert.equal(since.steps.length, 1, "only those after since");
    // Another project's steps are not the caller's, nor any without a
    // project; what the caller writes names none.
    for (const m of [{ "gosidian/project": "other" }, {}, undefined]) {
      const u: any = (await client.callTool({ name: "usage", arguments: {}, ...(m ? { _meta: m } : {}) })).structuredContent;
      assert.deepEqual(u.steps, [], JSON.stringify(m));
      assert.equal(u.week.used_percent, 50, "the subscription is everyone's");
    }
    const asked: any = await client.callTool({ name: "usage", arguments: { project: "rag" }, _meta: { "gosidian/project": "other" } });
    assert.ok(asked.isError);
    assert.doesNotMatch(JSON.stringify(asked), /claude-sonnet|r-1/);
    assert.ok((await client.callTool({ name: "usage", arguments: { since: "ieri" } })).isError);
    assert.equal(JSON.parse(fs.readFileSync(path.join(versionsDir, "steps.json"), "utf8")).length, 3, "kept in the volume");
    await client.close();
    for (const l of logs) assert.ok(!l.includes(TOKEN));
  } finally {
    await app.close();
    await api.close();
    fs.rmSync(runsDir, { recursive: true, force: true });
    fs.rmSync(versionsDir, { recursive: true, force: true });
  }
});

test("no version installed: a run is refused with the time of the next try, and version says why; the health check stays up", async () => {
  const api = await mockAPI();
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const installer = new FakeInstaller();
  installer.fail.add("1.0.0");
  const app = await start({
    preset: preset(api.url),
    credentials: { anthropic: TOKEN },
    token: "",
    port: 0,
    workers: 1,
    versionsDir: dir,
    installer,
    registry: new FakeRegistry({ latest: "1.0.0" }),
    env: { runsDir: dir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: () => {} },
  });
  const url = `http://127.0.0.1:${(app.server.address() as any).port}`;
  try {
    app.versions.start();
    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url + "/mcp")));
    const run: any = await client.callTool({ name: "run", arguments: { prompt: fake({}) } });
    assert.ok(run.isError);
    assert.match(run.content[0].text, /^Claude Code is not installed, and no step can run without it: installing Claude Code 1\.0\.0 failed/);
    // What gosidian reads to hold a team's task, as for a provider's limit.
    assert.deepEqual(run.structuredContent.wait, { reason: "Claude Code is not installed", until: app.versions.failed!.next_try });
    const ver: any = (await client.callTool({ name: "version", arguments: {} })).structuredContent;
    assert.deepEqual([ver.installed, ver.update_failed, ver.failed_update.step, ver.failed_update.tries], [null, true, "update", 1]);
    const valid = new Ajv({ strict: false }).compile(versionOutput);
    assert.ok(valid(ver), JSON.stringify(valid.errors));
    const health = await fetch(url + "/health");
    assert.equal(health.status, 200);
    assert.match((await health.json()).error, /^installing Claude Code 1\.0\.0 failed/);
    // The node update tries at once.
    installer.fail.clear();
    const up: any = (await client.callTool({ name: "update", arguments: {} })).structuredContent;
    assert.deepEqual([up.old_version, up.current, up.switched], [null, "1.0.0", true]);
    const now: any = (await client.callTool({ name: "version", arguments: {} })).structuredContent;
    assert.deepEqual([now.update_failed, now.failed_update], [false, null]);
    assert.ok(valid(now), JSON.stringify(valid.errors));
    assert.ok(!(await client.callTool({ name: "run", arguments: { prompt: fake({}) } })).isError);
    await client.close();
  } finally {
    await app.close();
    await api.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("a preset without Anthropic's endpoints: its hosts, no probe, no subscription, the steps on its models", async () => {
  const local = await mockAPI();
  const runsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const versionsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-v-"));
  const p = parsePreset(`
name: claude-local
endpoints:
  ollama: {url: ${local.url}, auth: none}
  vllm: {url: "http://vllm.lan:8000", auth: bearer, key_env: VLLM_KEY}
models:
  - {name: qwen3-coder, endpoint: ollama, id: "qwen3-coder:30b", context: 65536}
  - {name: glm, endpoint: vllm, id: glm-4.6}
tools: {allowed: [Read, Grep, Glob, Write]}
`);
  const app = await start({
    preset: p,
    credentials: { ollama: "", vllm: "vllm-key" },
    token: "",
    port: 0,
    workers: 1,
    versionsDir,
    installer: new FakeInstaller(),
    registry: new FakeRegistry({ latest: "2.0.0" }),
    env: { runsDir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: () => {} },
  });
  const url = `http://127.0.0.1:${(app.server.address() as any).port}`;
  try {
    await app.versions.ensure();
    await app.versions.probing;
    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url + "/mcp")));
    const man: any = (await client.callTool({ name: "gosidian_manifest", arguments: {} })).structuredContent;
    assert.deepEqual(man.permissions.network, ["gosidian", new URL(local.url).host, "vllm.lan:8000", "registry.npmjs.org"]);
    assert.deepEqual(man.nodes[0].input_schema.properties.model.enum, ["qwen3-coder", "glm"]);
    const ver: any = (await client.callTool({ name: "version", arguments: {} })).structuredContent;
    assert.equal(ver.installed, "2.0.0");
    assert.deepEqual(ver.aliases, {});
    assert.match(ver.probe_skipped, /no Anthropic endpoint/);
    assert.deepEqual(ver.models, []);
    assert.equal(local.requests.length, 0, "no probe, no list of models");
    const run: any = (await client.callTool({ name: "run", arguments: { prompt: fake({}) }, _meta: { "gosidian/project": "rag" } })).structuredContent;
    assert.deepEqual(run.model, { name: "qwen3-coder", id: "qwen3-coder:30b", endpoint: "ollama" });
    assert.equal(run.cost_source, "none");
    assert.equal(run.subscription, undefined);
    assert.equal(local.requests[0].body.model, "qwen3-coder:30b");
    assert.equal(local.requests[0].headers.authorization, undefined);
    const usage: any = (await client.callTool({ name: "usage", arguments: {}, _meta: { "gosidian/project": "rag" } })).structuredContent;
    assert.equal(usage.applicable, false);
    assert.match(usage.reason, /no endpoint of the preset is a subscription/);
    assert.deepEqual([usage.steps[0].model, usage.steps[0].endpoint], ["qwen3-coder:30b", "ollama"]);
    await client.close();
  } finally {
    await app.close();
    await local.close();
    fs.rmSync(runsDir, { recursive: true, force: true });
    fs.rmSync(versionsDir, { recursive: true, force: true });
  }
});

test("repositories and gosidian's MCP: the manifest, a run with both, its steps' log", async () => {
  const api = await mockAPI();
  const bare = bareRepo();
  const token = "gsd_mcp_SERVER-TEST-TOKEN";
  const mcp = await mcpEndpoint(token);
  const runsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const versionsDir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-v-"));
  const p = preset(api.url, `repos:
  - {name: app, url: "${bare}"}
  - {name: web, url: "git@git.example.com:team/web.git", key_file: /run/secrets/web-key, known_hosts: "git.example.com ssh-ed25519 AAAA", pr: {kind: gitea, api: "https://gitea.example.com/api/v1", repo: team/web, token_file: /run/secrets/gitea}}
mcp: [read]`);
  const man: any = manifest(p);
  assert.equal(man.nodes[0].mcp, true);
  assert.equal(man.tools[0].mcp, undefined, "a tool of the agents takes no MCP of its own");
  assert.equal(man.nodes[0].max_concurrent, 1, "the run bears the workers, as a node and as a tool");
  assert.equal(man.tools[0].max_concurrent, 1);
  assert.deepEqual(man.nodes.slice(1).map((n: any) => n.max_concurrent), [undefined, undefined, undefined, undefined], "version, update, usage and pr take no worker");
  assert.equal((manifest(p, undefined, 4) as any).tools[0].max_concurrent, 4);
  assert.deepEqual(man.permissions, { files: true, network: ["gosidian", new URL(api.url).host, "git.example.com", "gitea.example.com", "registry.npmjs.org"], mcp: ["read"] });
  assert.deepEqual(man.nodes[0].input_schema.properties.mcp.enum, ["none", "read"]);
  assert.deepEqual(man.nodes[0].input_schema.properties.repo.properties.name.enum, ["app", "web"]);
  assert.ok(man.nodes[0].output_schema.properties.repo && man.nodes[0].output_schema.properties.mcp);
  assert.equal(man.nodes[0].output_schema.properties.repo.properties.files.type, "array");
  // pr, for the repositories with pull requests: no contract, no files, no MCP.
  assert.deepEqual(man.nodes.map((n: any) => n.name), ["run", "version", "update", "usage", "pr"]);
  assert.deepEqual(man.tools.map((n: any) => [n.name, n.access]).at(-1), ["pr", "write"]);
  const prNode = man.nodes[4];
  assert.equal(prNode.tool, "pr");
  for (const k of ["contract", "files", "file_refs", "mcp"]) assert.equal(prNode[k], undefined, k);
  assert.deepEqual(prNode.input_schema.properties.repo.enum, ["web"]);
  assert.deepEqual(prNode.input_schema.required, ["repo", "action"]);
  const app = await start({
    preset: p,
    credentials: { anthropic: TOKEN },
    token: "",
    port: 0,
    workers: 1,
    versionsDir,
    installer: new FakeInstaller(),
    registry: new FakeRegistry({ latest: "2.0.0" }),
    env: { runsDir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: () => {} },
  });
  const url = `http://127.0.0.1:${(app.server.address() as any).port}`;
  try {
    await app.versions.ensure();
    await app.versions.probing;
    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url + "/mcp")));
    const meta = { "gosidian/project": "rag", "gosidian/run": "r-9", "gosidian/mcp_url": mcp.url, "gosidian/mcp_token": token };
    const res: any = await client.callTool({ name: "run", arguments: { prompt: fake({ edit: { "repo/c.txt": "c\n" }, text: "Added c." }), tools: ["Write"], repo: { name: "app" }, mcp: "read" }, _meta: meta });
    assert.ok(!res.isError, JSON.stringify(res.content));
    const o = res.structuredContent;
    assert.deepEqual(o.mcp, { level: "read", url: mcp.url, status: "connected" });
    assert.match(o.repo.branch, /^agent\/r-9-[0-9a-f]{16}$/);
    assert.equal(git(bare, "rev-parse", o.repo.branch).trim(), o.repo.commit);
    assert.ok(!JSON.stringify(res).includes(token), "the token is not in the answer");
    const bad: any = await client.callTool({ name: "run", arguments: { prompt: fake({}), mcp: "read" }, _meta: { "gosidian/project": "rag", "gosidian/run": "r-10" } });
    assert.ok(bad.isError);
    assert.match(bad.content[0].text, /^with\.mcp read: the call carries no gosidian\/mcp_url/);
    const failed: any = await client.callTool({ name: "run", arguments: { prompt: fake({}), repo: { name: "app", branch: "main" } }, _meta: { "gosidian/project": "rag" } });
    assert.match(failed.content[0].text, /branch main: a step commits under agent\//);
    const usage: any = (await client.callTool({ name: "usage", arguments: {}, _meta: { "gosidian/project": "rag" } })).structuredContent;
    assert.deepEqual(usage.steps.map((s: any) => s.repo ?? null), [{ name: "app" }, null, { name: "app", branch: o.repo.branch, commit: o.repo.commit }]);
    await client.close();
  } finally {
    await app.close();
    await api.close();
    await mcp.close();
    fs.rmSync(runsDir, { recursive: true, force: true });
    fs.rmSync(versionsDir, { recursive: true, force: true });
  }
});

test("a repository whose address holds credentials: the step is refused before Claude Code, and neither the error, the logs nor usage repeat them", async () => {
  const api = await mockAPI();
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const logs: string[] = [];
  const app = await start({
    preset: preset(api.url, 'repos:\n  - {name: app, url: "https://bot:s3cret@git.example.com/team/app.git"}\n  - {name: tok, url: "https://s3cret@git.example.com/team/tok.git"}'),
    credentials: { anthropic: TOKEN },
    token: "",
    port: 0,
    workers: 1,
    versionsDir: dir,
    installer: new FakeInstaller(),
    registry: new FakeRegistry({ latest: "1.0.0" }),
    env: { runsDir: dir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: (m, f) => void logs.push(JSON.stringify({ m, ...f })) },
  });
  try {
    await app.versions.ensure();
    await app.versions.probing;
    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(`http://127.0.0.1:${(app.server.address() as any).port}/mcp`)));
    const before = api.requests.length;
    const _meta = { "gosidian/project": "rag" };
    for (const name of ["app", "tok"]) {
      const res: any = await client.callTool({ name: "run", arguments: { prompt: fake({}), repo: { name } }, _meta });
      assert.ok(res.isError);
      assert.match(res.content[0].text, new RegExp(`^repository ${name} is refused: .*key_file.*known_hosts`));
      assert.doesNotMatch(JSON.stringify(res), /s3cret/);
    }
    assert.equal(api.requests.length, before, "Claude Code did not run");
    assert.ok(!((await client.callTool({ name: "run", arguments: { prompt: fake({}) }, _meta })) as any).isError, "a step without it runs");
    const usage: any = (await client.callTool({ name: "usage", arguments: {}, _meta })).structuredContent;
    assert.equal(usage.steps.filter((s: any) => /is refused/.test(s.error)).length, 2);
    assert.doesNotMatch(JSON.stringify(usage), /s3cret/);
    await client.close();
    assert.equal(logs.filter((l) => l.includes("repository refused")).length, 2, "told at the start");
    assert.doesNotMatch(logs.join(""), /s3cret/);
    assert.doesNotMatch(fs.readFileSync(path.join(dir, "steps.json"), "utf8"), /s3cret/);
  } finally {
    await app.close();
    await api.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("pr: a step's pull request merged with the preset's token, its branch deleted; a refusal of Gitea's, or of the plugin's, fails the node", async () => {
  const api = await mockAPI();
  const gitea = await fakeGitea({ 7: "agent/r-9-0123456789abcdef", 8: "agent/r-9-fedcba9876543210", 9: "feature/x" });
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-srv-"));
  const tokenFile = path.join(dir, "gitea-token");
  fs.writeFileSync(tokenFile, "gitea-test-token\n", { mode: 0o600 });
  const logs: string[] = [];
  const app = await start({
    preset: preset(api.url, `repos:\n  - {name: app, url: "${bareRepo()}", pr: {kind: gitea, api: "${gitea.api}", repo: team/app, token_file: "${tokenFile}"}}`),
    credentials: { anthropic: TOKEN },
    token: "",
    port: 0,
    workers: 1,
    versionsDir: dir,
    installer: new FakeInstaller(),
    registry: new FakeRegistry({ latest: "1.0.0" }),
    env: { runsDir: dir, maxFilesBytes: 1 << 20, maxOutFiles: 5, maxOutBytes: 1 << 20, log: (m, f) => void logs.push(JSON.stringify({ m, ...f })) },
  });
  const url = `http://127.0.0.1:${(app.server.address() as any).port}`;
  try {
    const client = new Client({ name: "gosidian-test", version: "0" });
    await client.connect(new StreamableHTTPClientTransport(new URL(url + "/mcp")));
    assert.deepEqual((await client.listTools()).tools.map((t) => t.name), ["gosidian_manifest", "run", "version", "update", "usage", "pr"]);
    const res: any = await client.callTool({ name: "pr", arguments: { repo: "app", url: "https://git.example.com/team/app/pulls/7", action: "merge" } });
    assert.ok(!res.isError, JSON.stringify(res.content));
    assert.deepEqual(res.structuredContent, {
      repo: "app", number: 7, url: "https://git.example.com/team/app/pulls/7", action: "merge", branch: "agent/r-9-0123456789abcdef",
      merged: true, closed: true, sha: "c0ffee".padEnd(40, "0"), branch_deleted: true,
    });
    assert.deepEqual(gitea.seen, ["GET /pulls/7", 'POST /pulls/7/merge {"Do":"merge","delete_branch_after_merge":false}', "GET /pulls/7", "DELETE /branches/agent/r-9-0123456789abcdef"]);
    assert.ok(gitea.auths.every((a) => a === "token gitea-test-token"));
    gitea.merge = 409;
    const conflict: any = await client.callTool({ name: "pr", arguments: { repo: "app", number: 8, action: "merge", style: "squash" } });
    assert.ok(conflict.isError);
    assert.equal(conflict.content[0].text, "repository app: pull request #8: the merge: 409 merge conflict");
    const closed: any = await client.callTool({ name: "pr", arguments: { repo: "app", number: 8, action: "close", delete_branch: false } });
    assert.deepEqual([closed.structuredContent.merged, closed.structuredContent.closed, closed.structuredContent.branch_deleted], [false, true, false]);
    const foreign: any = await client.callTool({ name: "pr", arguments: { repo: "app", url: "https://git.example.com/team/other/pulls/7", action: "close" } });
    assert.match(foreign.content[0].text, /is a pull request of team\/other, not of repository app/);
    const notAStep: any = await client.callTool({ name: "pr", arguments: { repo: "app", number: 9, action: "close" } });
    assert.match(notAStep.content[0].text, /its branch "feature\/x" is not under agent\//);
    const noNumber: any = await client.callTool({ name: "pr", arguments: { repo: "app", action: "merge" } });
    assert.ok(noNumber.isError);
    assert.match(noNumber.content[0].text, /must match a schema in anyOf/);
    assert.equal(gitea.seen.filter((s) => s.startsWith("DELETE")).length, 1, "only the merged one's branch");
    await client.close();
    assert.ok(logs.some((l) => l.includes('"m":"pr done"')));
    for (const l of logs) assert.ok(!l.includes("gitea-test-token"));
  } finally {
    await app.close();
    await api.close();
    await gitea.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
