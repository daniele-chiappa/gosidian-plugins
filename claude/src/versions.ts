// The versions of Claude Code in the plugin's volume: none is in the image
// (its license is not open). Each is installed aside, in versions/<v>/,
// probed (each alias of the preset, haiku, sonnet, opus…, run once with a
// prompt of one word, to learn the model it resolves to), and made the
// version in use by a pointer, state.json. A step runs on the version in
// use and holds it while it runs: a switch waits for the running steps,
// and the steps that come during a switch wait for it. An update that fails
// leaves the version in use as it is: the store keeps what failed, why and
// since when, and tries again by itself, at growing intervals.
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { StepError } from "./files.ts";

export const PACKAGE = "@anthropic-ai/claude-code";
export const RELEASE_NOTES = "https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md";

const VERSION = /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$/;

// The first wait before a failed update is tried again, which doubles each
// time, and the longest one when the options give none.
const RETRY_FIRST_MS = 60_000;
export const RETRY_MAX_MINUTES = 60;

// NoSuchVersion: the registry has no such version, or no such tag. For a
// version or a tag a call named, the call is wrong, and trying again does
// not help.
export class NoSuchVersion extends StepError {
  spec: string;
  constructor(spec: string, message: string) {
    super(message);
    this.spec = spec;
  }
}

export function isVersion(s: string): boolean {
  return VERSION.test(s);
}

// compareVersions orders two versions x.y.z(-pre): negative when a is
// older; a prerelease comes before its release.
export function compareVersions(a: string, b: string): number {
  const x = VERSION.exec(a);
  const y = VERSION.exec(b);
  if (!x || !y) throw new Error(`not a version: ${!x ? a : b}`);
  for (let i = 1; i <= 3; i++) {
    const d = Number(x[i]) - Number(y[i]);
    if (d) return d;
  }
  if (x[4] === y[4]) return 0;
  if (!x[4]) return 1;
  if (!y[4]) return -1;
  return x[4] < y[4] ? -1 : 1;
}

// RWLock lets many readers (the steps) or one writer (a switch) hold it;
// a waiting writer goes before the readers that come after it.
export class RWLock {
  private readers = 0;
  private writer = false;
  private queue: { write: boolean; go: () => void }[] = [];

  private pump(): void {
    while (this.queue.length) {
      const next = this.queue[0];
      if (next.write) {
        if (this.writer || this.readers) return;
        this.queue.shift();
        this.writer = true;
        next.go();
        return;
      }
      if (this.writer) return;
      this.queue.shift();
      this.readers++;
      next.go();
    }
  }

  private take(write: boolean): Promise<() => void> {
    return new Promise((ok) => {
      this.queue.push({
        write,
        go: () =>
          ok(() => {
            if (write) this.writer = false;
            else this.readers--;
            this.pump();
          }),
      });
      this.pump();
    });
  }

  async read<T>(fn: () => Promise<T>): Promise<T> {
    const release = await this.take(false);
    try {
      return await fn();
    } finally {
      release();
    }
  }

  async write<T>(fn: () => Promise<T>): Promise<T> {
    const release = await this.take(true);
    try {
      return await fn();
    } finally {
      release();
    }
  }

  get state(): { readers: number; writer: boolean; waiting: number } {
    return { readers: this.readers, writer: this.writer, waiting: this.queue.length };
  }
}

export interface Probe {
  at: string;
  ok: boolean;
  aliases: Record<string, string>;
  error?: string;
}

export interface VersionMeta {
  version: string;
  // bin is the native binary, relative to the version's folder.
  bin: string;
  installed_at: string;
  // effort_levels are those --effort takes, from the version's --help.
  effort_levels: string[];
  // flags are the options the plugin passes only to a version that has
  // them (OPTIONAL_FLAGS), from its --help; a version installed before
  // the field has none written, and its --help is read at its first step.
  flags?: string[];
  probe?: Probe;
}

export interface Installer {
  // install puts a version into dir, a new folder, and says where its
  // binary is (relative to dir), the effort levels it takes and its
  // optional flags.
  install(version: string, dir: string): Promise<{ bin: string; effort_levels: string[]; flags?: string[] }>;
  // help is a binary's --help.
  help?(bin: string): Promise<string>;
}

// OPTIONAL_FLAGS are the options of Claude Code the plugin passes only to
// a version whose --help names them.
export const OPTIONAL_FLAGS = ["--system-prompt-snapshot"];

// helpFlags are the OPTIONAL_FLAGS a version's --help names.
export function helpFlags(help: string): string[] {
  return OPTIONAL_FLAGS.filter((f) => new RegExp(`(^|\\s)${f}(\\s|$)`, "m").test(help));
}

export interface Prober {
  // probe runs the binary once with the alias, and gives the model it
  // resolved to.
  probe(bin: string, alias: string): Promise<string>;
}

export interface Registry {
  distTags(): Promise<Record<string, string>>;
}

export interface VersionsOptions {
  dir: string;
  installer: Installer;
  prober: Prober;
  registry: Registry;
  // channel is the preset's version: a tag (latest) or a version.
  channel: string;
  // aliases are the preset's models a probe runs.
  aliases: string[];
  // noProbe says why there is nothing to probe: a preset without an
  // Anthropic endpoint has no aliases of Claude Code.
  noProbe?: string;
  // keep is how many versions stay installed at most (the one in use, the
  // one before it and the newest among them).
  keep?: number;
  // retryFirstMs and retryMaxMs are the first wait before a failed update is
  // tried again, and the longest.
  retryFirstMs?: number;
  retryMaxMs?: number;
  log?: (msg: string, fields?: Record<string, unknown>) => void;
}

// FailedUpdate is the update that failed last (the first install too), until
// one works: what it asked for, why it failed, since when no update works
// and when it is tried again. Times are ISO 8601.
export interface FailedUpdate {
  // spec is the tag or the version asked for, version what the tag was.
  spec: string;
  switch: boolean;
  version?: string;
  error: string;
  since: string;
  tries: number;
  last_try: string;
  next_try: string;
}

export interface UpdateResult {
  old_version: string | null;
  new_version: string;
  current: string | null;
  switched: boolean;
  old_aliases: Record<string, string>;
  new_aliases: Record<string, string>;
  changed: { alias: string; old: string | null; new: string }[];
  release_notes: string;
  installed_versions: string[];
}

interface State {
  current: string | null;
  previous: string | null;
  updated_at?: string;
  failed_update?: FailedUpdate;
  // registry_down_since is when the check for a newer version (info) began
  // to fail.
  registry_down_since?: string;
}

export class Versions {
  readonly lock = new RWLock();
  // phase says what the store is doing: ready, installing <v>, probing <v>,
  // switching <v>.
  phase = "ready";
  // failed and downSince are the state file's failed_update and
  // registry_down_since: a full disk may keep them from the file.
  failed: FailedUpdate | undefined;
  private downSince: string | undefined;
  private timer: NodeJS.Timeout | undefined;
  private o: VersionsOptions;
  private queue: Promise<unknown> = Promise.resolve();
  private first: Promise<void> | undefined;
  // reprobed: the version in use was probed again at the start (ensure).
  private reprobed = false;
  // probing is the probe after the first install, for whoever waits for it.
  probing: Promise<void> = Promise.resolve();
  // flagsRead are the flags of the versions whose meta has none, read from
  // their --help once.
  private flagsRead = new Map<string, Promise<string[]>>();

  constructor(o: VersionsOptions) {
    this.o = o;
    fs.mkdirSync(path.join(o.dir, "versions"), { recursive: true });
    this.sweep();
    const s = this.state();
    this.failed = s.failed_update;
    this.downSince = s.registry_down_since;
  }

  // start installs the preset's version when none is in use, at once even
  // after installs that failed, and goes on trying an update that failed
  // before the server stopped.
  start(): void {
    if (this.current()) this.schedule();
    this.ensure().catch(() => undefined); // fail logged it, and tries again
  }

  // stop ends the tries of a failed update.
  stop(): void {
    clearTimeout(this.timer);
  }

  // error is why no version is installed, "" with one in use.
  get error(): string {
    return this.failed && !this.current() ? this.failed.error : "";
  }

  // sweep removes what a server stopped during an install left: npm's
  // folder, the folder of the install, a version without its meta.
  private sweep(): void {
    const dir = path.join(this.o.dir, "versions");
    for (const v of fs.readdirSync(dir)) {
      if (v.startsWith(".") || (isVersion(v) && !this.meta(v))) this.remove(path.join(dir, v));
    }
    for (const f of fs.readdirSync(this.o.dir)) if (f.startsWith("state.json.")) this.remove(path.join(this.o.dir, f));
  }

  private remove(f: string): void {
    try {
      fs.rmSync(f, { recursive: true, force: true });
    } catch (e) {
      this.log("a folder was left behind", { dir: f, error: (e as Error).message });
    }
  }

  private log(msg: string, fields: Record<string, unknown> = {}): void {
    this.o.log?.(msg, fields);
  }

  private get statePath(): string {
    return path.join(this.o.dir, "state.json");
  }

  private state(): State {
    try {
      const s = JSON.parse(fs.readFileSync(this.statePath, "utf8"));
      return { ...s, current: s.current ?? null, previous: s.previous ?? null };
    } catch {
      return { current: null, previous: null };
    }
  }

  private writeState(current: string | null, previous: string | null): void {
    const tmp = `${this.statePath}.${crypto.randomBytes(4).toString("hex")}`;
    const s: State = { current, previous, updated_at: new Date().toISOString(), failed_update: this.failed, registry_down_since: this.downSince };
    try {
      fs.writeFileSync(tmp, JSON.stringify(s, null, 2) + "\n");
      fs.renameSync(tmp, this.statePath);
    } catch (e) {
      this.remove(tmp);
      throw e;
    }
  }

  // saveFailure writes failed and downSince beside the versions in use. A
  // disk that is full, which may be what failed, keeps them in memory only.
  private saveFailure(): void {
    const s = this.state();
    try {
      this.writeState(s.current, s.previous);
    } catch (e) {
      this.log("writing the versions' state failed", { error: (e as Error).message });
    }
  }

  current(): string | null {
    const c = this.state().current;
    return c && this.meta(c) ? c : null;
  }

  versionDir(v: string): string {
    return path.join(this.o.dir, "versions", v);
  }

  meta(v: string): VersionMeta | undefined {
    try {
      return JSON.parse(fs.readFileSync(path.join(this.versionDir(v), "meta.json"), "utf8"));
    } catch {
      return undefined;
    }
  }

  private writeMeta(m: VersionMeta): void {
    const f = path.join(this.versionDir(m.version), "meta.json");
    fs.writeFileSync(`${f}.tmp`, JSON.stringify(m, null, 2) + "\n");
    fs.renameSync(`${f}.tmp`, f);
  }

  binOf(m: VersionMeta): string {
    return path.join(this.versionDir(m.version), m.bin);
  }

  installed(): string[] {
    return fs
      .readdirSync(path.join(this.o.dir, "versions"))
      .filter((v) => isVersion(v) && this.meta(v))
      .sort((a, b) => compareVersions(b, a));
  }

  // resolve turns a tag of the registry into a version.
  async resolve(spec: string): Promise<string> {
    if (isVersion(spec)) return spec;
    let tags: Record<string, string>;
    try {
      tags = await this.o.registry.distTags();
    } catch (e) {
      this.registryDown(true);
      throw new StepError((e as Error).message);
    }
    this.registryDown(false);
    const v = tags[spec];
    if (!v || !isVersion(v)) throw new NoSuchVersion(spec, `the npm registry has no version for the tag ${spec}`);
    return v;
  }

  // registryDown keeps since when the registry does not answer.
  private registryDown(down: boolean): void {
    if (down === Boolean(this.downSince)) return;
    this.downSince = down ? new Date().toISOString() : undefined;
    this.saveFailure();
  }

  // serial runs the store's changes one at a time.
  private serial<T>(fn: () => Promise<T>): Promise<T> {
    const p = this.queue.then(fn, fn);
    this.queue = p.catch(() => undefined);
    return p;
  }

  private async install(v: string): Promise<VersionMeta> {
    const have = this.meta(v);
    if (have) return have;
    const tmp = path.join(this.o.dir, "versions", `.${v}-${crypto.randomBytes(4).toString("hex")}`);
    this.phase = `installing ${v}`;
    this.log("installing Claude Code", { version: v });
    try {
      const got = await this.o.installer.install(v, tmp);
      const m: VersionMeta = { version: v, bin: got.bin, installed_at: new Date().toISOString(), effort_levels: got.effort_levels, flags: got.flags ?? [] };
      // The meta goes in before the rename: a version is there whole, or not.
      fs.writeFileSync(path.join(tmp, "meta.json"), JSON.stringify(m, null, 2) + "\n");
      fs.rmSync(this.versionDir(v), { recursive: true, force: true });
      fs.renameSync(tmp, this.versionDir(v));
      this.log("Claude Code installed", { version: v, effort_levels: got.effort_levels });
      return m;
    } catch (e) {
      this.remove(tmp);
      throw e instanceof StepError ? e : new StepError(`installing Claude Code ${v} failed: ${(e as Error).message}`);
    } finally {
      this.phase = "ready";
    }
  }

  // probe runs each alias of the preset on a version, and keeps what they
  // resolved to; a version that fails it is not switched to.
  private async probe(m: VersionMeta): Promise<Record<string, string>> {
    this.phase = `probing ${m.version}`;
    const aliases: Record<string, string> = {};
    try {
      for (const a of this.o.aliases) {
        try {
          aliases[a] = await this.o.prober.probe(this.binOf(m), a);
        } catch (e) {
          const error = `${a}: ${(e as Error).message}`;
          this.writeMeta({ ...m, probe: { at: new Date().toISOString(), ok: false, aliases, error } });
          throw new StepError(`Claude Code ${m.version} failed its probe: ${error}`);
        }
      }
      this.writeMeta({ ...m, probe: { at: new Date().toISOString(), ok: true, aliases } });
      this.log("Claude Code probed", { version: m.version, aliases });
      return aliases;
    } finally {
      this.phase = "ready";
    }
  }

  private async switchTo(v: string): Promise<void> {
    this.phase = `switching ${v}`;
    try {
      // The steps running on the version in use end first.
      await this.lock.write(async () => {
        const s = this.state();
        if (s.current === v) return;
        this.writeState(v, s.current);
        this.prune();
      });
      this.log("Claude Code switched", { version: v });
    } finally {
      this.phase = "ready";
    }
  }

  // prune keeps the version in use, the one before it, and the newest of
  // the others, up to keep.
  private prune(): void {
    const keep = Math.max(2, this.o.keep ?? 3);
    const s = this.state();
    const all = this.installed();
    const stay = new Set([s.current, s.previous].filter(Boolean) as string[]);
    for (const v of all) if (stay.size < keep) stay.add(v);
    for (const v of all) {
      if (!stay.has(v)) {
        fs.rmSync(this.versionDir(v), { recursive: true, force: true });
        this.log("Claude Code removed", { version: v });
      }
    }
  }

  // ensure installs the preset's version when none is in use, and then
  // probes it, after the steps that waited for it have started (a probe
  // needs a slot): its failure is only logged, there is no other version.
  // A failed install is tried again (schedule).
  ensure(): Promise<void> {
    const cur = this.current();
    if (cur) {
      // A version in use whose probe failed (a step folder it could not
      // write, the network) is probed again at the start: its aliases are
      // what an update compares the new ones with.
      const m = this.meta(cur);
      if (m && !m.probe?.ok && !this.reprobed) {
        this.reprobed = true;
        this.probing = this.serial(() => this.probe(m)).then(
          () => undefined,
          (e) => this.log("probing the version in use failed", { error: (e as Error).message }),
        );
      }
      return Promise.resolve();
    }
    this.first ??= this.serial(async () => {
      if (this.current()) return;
      const m = await this.tracked(this.o.channel, true, async (v) => {
        const m = await this.install(v);
        this.writeState(v, null);
        return m;
      });
      this.probing = this.serial(() => this.probe(m)).then(
        () => undefined,
        (e) => this.log("the first probe failed", { error: (e as Error).message }),
      );
    }).finally(() => {
      this.first = undefined;
    });
    return this.first;
  }

  // tracked resolves spec and does fn with its version: when either fails
  // the failure is kept, and tried again at its time; when both work an
  // earlier failure is over. A version or a tag of a call's that the
  // registry does not have is the call's mistake: nothing to try again.
  private async tracked<T>(spec: string, doSwitch: boolean, fn: (v: string) => Promise<T>): Promise<T> {
    let version: string | undefined;
    try {
      version = await this.resolve(spec);
      const r = await fn(version);
      if (this.failed) {
        this.failed = undefined;
        clearTimeout(this.timer);
        this.saveFailure();
      }
      return r;
    } catch (e) {
      if (e instanceof NoSuchVersion && e.spec === spec && spec !== this.o.channel && spec !== this.failed?.spec) throw e;
      throw this.fail(spec, doSwitch, version, (e as Error).message);
    }
  }

  // fail keeps a failure and sets its next try; it gives the error to throw.
  private fail(spec: string, doSwitch: boolean, version: string | undefined, error: string): StepError {
    const now = Date.now();
    const at = new Date(now).toISOString();
    const last = this.failed;
    const tries = last?.spec === spec ? last.tries + 1 : 1;
    const wait = Math.min((this.o.retryFirstMs ?? RETRY_FIRST_MS) * 2 ** Math.min(tries - 1, 30), this.retryMax);
    const next = new Date(now + wait).toISOString();
    this.failed = { spec, switch: doSwitch, version, error, since: last?.since ?? at, tries, last_try: at, next_try: next };
    this.saveFailure();
    this.schedule();
    this.log("updating Claude Code failed", { spec, version, error, since: this.failed.since, tries, next_try: next });
    const cur = this.current();
    return new StepError(`${error} (${cur ? `${cur} stays in use; ` : ""}the next try is at ${next})`);
  }

  private get retryMax(): number {
    return this.o.retryMaxMs ?? RETRY_MAX_MINUTES * 60_000;
  }

  // schedule tries the failed update again at its time.
  private schedule(): void {
    clearTimeout(this.timer);
    if (!this.failed) return;
    const wait = Date.parse(this.failed.next_try) - Date.now();
    this.timer = setTimeout(() => this.retry(), Math.min(Math.max(wait, 0), this.retryMax));
    this.timer.unref();
  }

  // retry does what the failed update asked, unless one that came in the
  // meantime worked, or failed on its own. Without a version in use that is
  // the preset's.
  private retry(): void {
    const f = this.failed;
    if (!f) return;
    const p = this.current() ? this.serial(async () => void (this.failed === f && (await this.apply(f.spec, f.switch)))) : this.ensure();
    p.catch(() => undefined); // fail logged it, and tries again
  }

  // missing refuses a step when no version is installed: gosidian holds a
  // team's task until the next try (wait), and tells its team that it waits.
  private missing(): StepError {
    const f = this.failed;
    if (!f) return new StepError("Claude Code is not installed");
    return new StepError(
      `Claude Code is not installed, and no step can run without it: ${f.error}. Failing since ${f.since}; the next try is at ${f.next_try}, or at once with the node update`,
      undefined,
      { reason: "Claude Code is not installed", until: f.next_try },
    );
  }

  // use runs fn on the version in use, holding it: a switch waits for it.
  // Without one it waits for the install at work; after one that failed it
  // refuses at once, and the next is made at its time.
  async use<T>(fn: (m: VersionMeta, bin: string) => Promise<T>): Promise<T> {
    if (!this.current()) {
      if (this.failed && !this.first) throw this.missing();
      await this.ensure().catch(() => {
        throw this.missing();
      });
    }
    return this.lock.read(async () => {
      const v = this.current();
      const m = v ? this.meta(v) : undefined;
      if (!m) throw this.missing();
      return fn({ ...m, flags: await this.flagsOf(m) }, this.binOf(m));
    });
  }

  // flagsOf are a version's optional flags: its meta's, else those its
  // --help names, read once; none when it cannot be read.
  private flagsOf(m: VersionMeta): Promise<string[]> {
    if (m.flags) return Promise.resolve(m.flags);
    let p = this.flagsRead.get(m.version);
    if (!p) {
      const help = this.o.installer.help;
      p = help
        ? help.call(this.o.installer, this.binOf(m)).then(helpFlags, (e) => {
            this.log("reading the flags of Claude Code failed", { version: m.version, error: (e as Error).message });
            return [];
          })
        : Promise.resolve([]);
      this.flagsRead.set(m.version, p);
    }
    return p;
  }

  // update installs a version aside, probes it and, with doSwitch, makes it
  // the version in use. One that fails is tried again later (tracked).
  update(spec: string | undefined, doSwitch: boolean): Promise<UpdateResult> {
    return this.serial(() => this.apply(spec ?? this.o.channel, doSwitch));
  }

  private apply(spec: string, doSwitch: boolean): Promise<UpdateResult> {
    return this.tracked(spec, doSwitch, async (v) => {
      const old = this.current();
      // Without a probe that passed, the version in use would seem to change
      // every alias: it is probed again first, and if it fails again its
      // aliases stay unknown (null in changed).
      const om = old ? this.meta(old) : undefined;
      if (om && !om.probe?.ok && old !== v) {
        await this.probe(om).catch((e) => this.log("probing the version in use failed", { error: (e as Error).message }));
      }
      const oldAliases = (old && this.meta(old)?.probe?.aliases) || {};
      const m = await this.install(v);
      const aliases = await this.probe(m);
      if (doSwitch) await this.switchTo(v);
      const now = this.current();
      const changed = Object.entries(aliases)
        .filter(([a, id]) => oldAliases[a] !== id)
        .map(([alias, id]) => ({ alias, old: oldAliases[alias] ?? null, new: id }));
      return {
        old_version: old,
        new_version: v,
        current: now,
        switched: doSwitch && now === v && old !== v,
        old_aliases: oldAliases,
        new_aliases: aliases,
        changed,
        release_notes: RELEASE_NOTES,
        installed_versions: this.installed(),
      };
    });
  }

  // info is what the version node says, latest from the registry.
  async info(): Promise<Record<string, unknown>> {
    const cur = this.current();
    const m = cur ? this.meta(cur) : undefined;
    let latest: string | null = null;
    let registryError = "";
    try {
      latest = await this.resolve(isVersion(this.o.channel) ? "latest" : this.o.channel);
    } catch (e) {
      registryError = (e as Error).message;
    }
    const f = this.failed;
    const failed = f
      ? { step: "update", version: f.version ?? f.spec, error: f.error, since: f.since, tries: f.tries, last_try: f.last_try, next_try: f.next_try }
      : this.downSince
        ? { step: "check", error: registryError, since: this.downSince }
        : null;
    return {
      installed: cur,
      channel: this.o.channel,
      latest,
      update_available: Boolean(cur && latest && compareVersions(latest, cur) > 0),
      update_failed: Boolean(failed),
      failed_update: failed,
      aliases: m?.probe?.aliases ?? {},
      probed_at: m?.probe?.at ?? null,
      ...(m?.probe && !m.probe.ok ? { probe_error: m.probe.error } : {}),
      ...(this.o.noProbe ? { probe_skipped: this.o.noProbe } : {}),
      effort_levels: m?.effort_levels ?? [],
      installed_versions: this.installed(),
      state: this.phase,
      ...(this.error ? { error: this.error } : {}),
      ...(registryError ? { registry_error: registryError } : {}),
      release_notes: RELEASE_NOTES,
    };
  }
}
