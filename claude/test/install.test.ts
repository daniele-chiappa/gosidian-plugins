// An install that fails, with the real npm on a fake registry: the version
// in use stays, the steps run on it, the version node says what failed, why
// and since when, and the store tries again by itself. Without a version the
// steps are refused; a restart goes on from where the store was.
import { test, type TestContext } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { NpmInstaller, npmReason, NpmRegistry } from "../src/npm.ts";
import { Versions, type Installer, type VersionsOptions } from "../src/versions.ts";
import { fakeNpm, quickNpm, type Fault, type FakeNpm } from "./fake-registry.ts";
import { FakeInstaller, FakeRegistry } from "./helpers.ts";

// The fake's native binary is an x86-64 program, as the plugin's image.
const x64 = process.arch === "x64" && process.platform === "linux";
const HOUR = 3600_000;

interface Store {
  v: Versions;
  dir: string;
  logs: string[];
  // again is a new store on the same folder, as after a restart.
  again(o?: Partial<VersionsOptions>): Versions;
}

function store(t: TestContext, o: Partial<VersionsOptions> & Pick<VersionsOptions, "installer" | "registry">, dir = fs.mkdtempSync(path.join(os.tmpdir(), "claude-inst-"))): Store {
  const logs: string[] = [];
  const all: Versions[] = [];
  const make = (more: Partial<VersionsOptions> = {}) => {
    const v = new Versions({
      dir, channel: "latest", aliases: ["haiku"], retryFirstMs: HOUR, retryMaxMs: 4 * HOUR,
      prober: { probe: async () => "claude-haiku-5-5" }, log: (m, f) => void logs.push(JSON.stringify({ m, ...f })), ...o, ...more,
    });
    all.push(v);
    return v;
  };
  t.after(() => {
    for (const v of all) v.stop();
    fs.rmSync(dir, { recursive: true, force: true });
  });
  return { v: make(), dir, logs, again: make };
}

async function npmStore(t: TestContext, npm: FakeNpm, o: Partial<VersionsOptions> = {}): Promise<Store> {
  const q = quickNpm();
  t.after(async () => {
    q.done();
    await npm.close();
  });
  return store(t, { installer: new NpmInstaller({ npm: q.npm, registry: npm.url }), registry: new NpmRegistry(npm.url), ...o });
}

const versionOf = (v: Versions) => v.use(async (m) => m.version);

async function until(what: string, fn: () => boolean): Promise<void> {
  for (let i = 0; i < 1000 && !fn(); i++) await new Promise((ok) => setTimeout(ok, 10));
  assert.ok(fn(), `timed out: ${what}`);
}

const faults: [string, Fault, RegExp][] = [
  ["the network down", { down: true }, /^the npm registry did not answer: \S+$/],
  ["a registry that breaks", { status: 503 }, /^the npm registry answered 503$/],
  ["a registry that refuses", { status: 403 }, /^the npm registry answered 403$/],
  ["a corrupt package", { integrity: true, wrapper: true }, /^installing Claude Code 2\.0\.0 failed: npm install failed \(1\): EINTEGRITY: a package is corrupt/],
  ["a corrupt package of the platform, optional for npm", { integrity: true }, /^installing Claude Code 2\.0\.0 failed: npm install failed \(1\): EINTEGRITY: a package is corrupt/],
  ["a download cut halfway", { cut: true, wrapper: true }, /^installing Claude Code 2\.0\.0 failed: npm install failed \(1\): ECONNRESET/],
  ["a download of the platform's cut halfway", { cut: true }, /^installing Claude Code 2\.0\.0 failed: npm install failed \(1\): ECONNRESET/],
];
for (const [name, fault, why] of faults) {
  test(`${name}: the version in use stays, the steps run, and the next try updates`, { skip: !x64 }, async (t) => {
    const npm = await fakeNpm({ latest: "1.0.0" }, { "1.0.0": 0, "2.0.0": 0 });
    const s = await npmStore(t, npm, { retryFirstMs: 300 });
    await s.v.ensure();
    npm.tags.latest = "2.0.0";
    npm.pad = 1 << 20;
    npm.fault = fault;
    const before = Date.now();
    await assert.rejects(s.v.update(undefined, true), /\(1\.0\.0 stays in use; the next try is at 20/);
    const info: any = await s.v.info();
    assert.equal(info.installed, "1.0.0");
    assert.equal(info.update_failed, true);
    assert.equal(info.failed_update.step, "update");
    assert.match(info.failed_update.error, why);
    assert.ok(!info.failed_update.error.includes("\n"), "one line");
    assert.ok(Date.parse(info.failed_update.since) >= before);
    assert.ok(Date.parse(info.failed_update.next_try) > Date.parse(info.failed_update.last_try));
    assert.equal(await versionOf(s.v), "1.0.0");
    assert.deepEqual(fs.readdirSync(path.join(s.dir, "versions")).filter((d) => !d.startsWith(".")), ["1.0.0"]);
    npm.fault = {};
    await until("the store updates by itself", () => s.v.current() === "2.0.0" && !s.v.failed);
    const after: any = await s.v.info();
    assert.deepEqual([after.installed, after.update_failed, after.failed_update], ["2.0.0", false, null]);
    assert.deepEqual(fs.readdirSync(path.join(s.dir, "versions")).sort(), ["1.0.0", "2.0.0"], "nothing left of the failed tries");
  });
}

test("a version that installs and does not start never replaces the one in use", { skip: !x64 }, async (t) => {
  const npm = await fakeNpm({ latest: "1.0.0" }, { "1.0.0": 0, "2.0.0": 3 });
  const s = await npmStore(t, npm);
  await s.v.ensure();
  npm.tags.latest = "2.0.0";
  await assert.rejects(s.v.update(undefined, true), /2\.0\.0 failed: the installed binary does not start as 2\.0\.0: --version ended with 3/);
  assert.equal(await versionOf(s.v), "1.0.0");
  assert.deepEqual(s.v.installed(), ["1.0.0"]);
  assert.equal(s.v.failed!.version, "2.0.0");
});

test("a version the registry does not have: the call's mistake, nothing to try again", { skip: !x64 }, async (t) => {
  const npm = await fakeNpm({ latest: "1.0.0" }, { "1.0.0": 0 });
  const s = await npmStore(t, npm);
  await s.v.ensure();
  await assert.rejects(s.v.update("9.0.0", true), { message: "the npm registry has no version 9.0.0 of Claude Code" });
  await assert.rejects(s.v.update("next", true), { message: "the npm registry has no version for the tag next" });
  assert.equal(s.v.failed, undefined);
  // The preset's own version is no call's: it may come later.
  npm.tags = {};
  await assert.rejects(s.v.update(undefined, true), /no version for the tag latest \(1\.0\.0 stays in use/);
  assert.equal(s.v.failed!.spec, "latest");
});

test("a disk full: npm's partial files go, and what failed is known even when it cannot be written", { skip: !x64 || !smallShm() }, async (t) => {
  // The version in use, by hand: /dev/shm runs no binary.
  const byHand: Installer = {
    install: async (_v, dir) => {
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, "claude"), "");
      return { bin: "claude", effort_levels: [], flags: [] };
    },
  };
  const npm = await fakeNpm({ latest: "1.0.0" }, { "1.0.0": 0, "2.0.0": 0 });
  const q = quickNpm();
  t.after(async () => {
    q.done();
    await npm.close();
  });
  const dir = fs.mkdtempSync("/dev/shm/claude-inst-");
  const s = store(t, { installer: byHand, registry: new NpmRegistry(npm.url) }, dir);
  await s.v.ensure();
  await s.v.probing;
  npm.tags.latest = "2.0.0";
  npm.pad = 80 << 20;
  const v = s.again({ installer: new NpmInstaller({ npm: q.npm, registry: npm.url }) });
  await assert.rejects(v.update(undefined, true), /installing Claude Code 2\.0\.0 failed: npm install failed \(\d+\): ENOSPC/);
  assert.deepEqual(fs.readdirSync(path.join(dir, "versions")), ["1.0.0"]);
  assert.equal(v.current(), "1.0.0");
  // Another's file fills what npm gave back: the state cannot be written.
  const fd = fs.openSync(path.join(dir, "full"), "w");
  assert.throws(() => {
    for (;;) if (fs.writeSync(fd, Buffer.alloc(4096)) < 4096) throw new Error("ENOSPC");
  }, /ENOSPC/);
  fs.closeSync(fd);
  await assert.rejects(v.update(undefined, true), /1\.0\.0 stays in use/);
  assert.equal(v.failed!.tries, 2);
  assert.equal(((await v.info()) as any).failed_update.tries, 2);
  assert.ok(s.logs.some((l) => l.includes("writing the versions' state failed")));
  assert.equal(await versionOf(v), "1.0.0");
  assert.deepEqual(fs.readdirSync(dir).sort(), ["full", "state.json", "versions"], "no half state left");
});

// smallShm says whether /dev/shm is a disk a test may fill (Docker's is 64 MB).
function smallShm(): boolean {
  try {
    const s = fs.statfsSync("/dev/shm");
    return s.bsize * s.blocks <= 128 << 20;
  } catch {
    return false;
  }
}

test("the tries come at growing intervals up to the longest, and since stays the first failure's", async (t) => {
  const installer = new FakeInstaller();
  const registry = new FakeRegistry({ latest: "1.0.0" });
  const s = store(t, { installer, registry });
  await s.v.ensure();
  registry.tags.latest = "2.0.0";
  installer.fail.add("2.0.0").add("2.0.1");
  const waits: number[] = [];
  let since = "";
  for (let i = 0; i < 5; i++) {
    await assert.rejects(s.v.update(undefined, false));
    const f = s.v.failed!;
    waits.push((Date.parse(f.next_try) - Date.parse(f.last_try)) / HOUR);
    since ||= f.since;
    assert.deepEqual([f.since, f.tries, f.switch], [since, i + 1, false]);
  }
  assert.deepEqual(waits, [1, 2, 4, 4, 4]);
  // Another version fails too: its tries are its own, no update has worked since.
  await assert.rejects(s.v.update("2.0.1", true));
  assert.deepEqual([s.v.failed!.version, s.v.failed!.tries, s.v.failed!.since], ["2.0.1", 1, since]);
  installer.fail.clear();
  await s.v.update(undefined, true);
  assert.equal(s.v.failed, undefined);
  assert.equal(JSON.parse(fs.readFileSync(path.join(s.dir, "state.json"), "utf8")).failed_update, undefined);
});

test("a registry that does not answer the check says since when, with nothing to try again", async (t) => {
  const registry = new FakeRegistry({ latest: "1.0.0" });
  const s = store(t, { installer: new FakeInstaller(), registry });
  await s.v.ensure();
  const answer = registry.distTags;
  registry.distTags = async () => {
    throw new Error("the npm registry answered 502");
  };
  const first: any = await s.v.info();
  assert.deepEqual([first.update_failed, first.latest, first.registry_error], [true, null, "the npm registry answered 502"]);
  assert.deepEqual(first.failed_update, { step: "check", error: "the npm registry answered 502", since: first.failed_update.since });
  await new Promise((ok) => setTimeout(ok, 5));
  const later: any = await s.again().info();
  assert.equal(later.failed_update.since, first.failed_update.since, "after a restart too");
  assert.equal(await versionOf(s.v), "1.0.0");
  registry.distTags = answer;
  const back: any = await s.v.info();
  assert.deepEqual([back.update_failed, back.failed_update], [false, null]);
});

test("without a version the steps are refused at once, with the next try, and run once an install works", async (t) => {
  const installer = new FakeInstaller();
  installer.fail.add("1.0.0");
  const s = store(t, { installer, registry: new FakeRegistry({ latest: "1.0.0" }), retryFirstMs: 200 });
  s.v.start();
  // A step that comes during the install waits for it.
  await assert.rejects(versionOf(s.v), (e: any) => {
    assert.match(e.message, /^Claude Code is not installed, and no step can run without it: installing Claude Code 1\.0\.0 failed: .+ Failing since .+; the next try is at .+, or at once with the node update$/);
    assert.deepEqual(e.wait, { reason: "Claude Code is not installed", until: s.v.failed!.next_try });
    return true;
  });
  assert.equal(s.v.error, "installing Claude Code 1.0.0 failed: npm install failed (1): 404 Not Found");
  await assert.rejects(versionOf(s.v), /is not installed/);
  assert.equal(installer.installs.length, 1);
  installer.fail.clear();
  await until("the next try installs", () => s.v.current() === "1.0.0");
  assert.equal(await versionOf(s.v), "1.0.0");
  assert.equal(s.v.error, "");
});

test("a restart: what an install left halfway goes, the failure stays, the tries go on", async (t) => {
  const installer = new FakeInstaller();
  const registry = new FakeRegistry({ latest: "1.0.0" });
  const s = store(t, { installer, registry });
  await s.v.ensure();
  await s.v.probing;
  registry.tags.latest = "2.0.0";
  installer.fail.add("2.0.0");
  await assert.rejects(s.v.update(undefined, true));
  s.v.stop();
  const f = s.v.failed!;
  // The container was stopped during a try: npm's folder, the install's, a
  // version of an older plugin renamed before its meta was written.
  const versions = path.join(s.dir, "versions");
  for (const d of [".npm-abc/cache", ".2.0.0-1a2b3c4d/node_modules", "2.0.0/node_modules"]) fs.mkdirSync(path.join(versions, d), { recursive: true });
  fs.writeFileSync(path.join(s.dir, "state.json.0a0b0c0d"), "{");

  const later = s.again();
  later.start();
  assert.deepEqual(fs.readdirSync(versions), ["1.0.0"]);
  assert.deepEqual(fs.readdirSync(s.dir).sort(), ["state.json", "versions"]);
  assert.deepEqual(later.failed, f);
  assert.equal(await versionOf(later), "1.0.0");
  assert.equal(installer.installs.length, 2, "the next try is not due yet");
  later.stop();

  // Its time came while the container was down.
  installer.fail.clear();
  const state = JSON.parse(fs.readFileSync(path.join(s.dir, "state.json"), "utf8"));
  state.failed_update.next_try = new Date(Date.now() - HOUR).toISOString();
  fs.writeFileSync(path.join(s.dir, "state.json"), JSON.stringify(state));
  const due = s.again();
  due.start();
  await until("the due try updates", () => due.current() === "2.0.0" && !due.failed);
});

test("a restart without a version tries at once, and remembers since when", async (t) => {
  const installer = new FakeInstaller();
  installer.fail.add("1.0.0");
  const s = store(t, { installer, registry: new FakeRegistry({ latest: "1.0.0" }) });
  await assert.rejects(s.v.ensure());
  s.v.stop();
  const again = s.again();
  again.start();
  await until("the second try", () => again.failed!.tries === 2);
  assert.equal(again.failed!.since, s.v.failed!.since);
  installer.fail.clear();
  const third = s.again();
  third.start();
  assert.equal(await versionOf(third), "1.0.0", "a step waits for the install of the start");
});

test("npmReason: the code and the first line npm says, no path, no stack, no credentials", () => {
  assert.equal(npmReason("npm error code E404\nnpm error 404 Not Found - GET https://bot:s3cret@npm.example.com/x - no\nnpm error A complete log of this run can be found in: /x/y.log\n").text, "E404: Not Found - GET https://***@npm.example.com/x - no");
  assert.equal(npmReason("npm error code ENOTFOUND\nnpm error syscall getaddrinfo\nnpm error errno ENOTFOUND\nnpm error network request to https://npm.example.com failed\nnpm error network In most cases").text, "ENOTFOUND: request to https://npm.example.com failed");
  assert.deepEqual(npmReason(""), { code: "", text: "no message" });
});
