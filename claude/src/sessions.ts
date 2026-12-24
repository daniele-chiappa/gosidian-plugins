// The sessions a step asks to keep (with.session): Claude Code's transcript
// of the step, kept in a folder of the volume only root reads, so that a
// later step resumes it (--resume) with what the agent read, did and
// answered before. A session is tied to the project of gosidian and the
// endpoint of the step that made it: a step of another project, or on
// another endpoint, starts a new one. A session no step used for
// keep_days is removed.
//
// Claude Code keeps a session in $HOME/.claude/projects/<the working
// folder, each character but a letter or a digit made a dash>/<id>.jsonl,
// and --resume finds it under any project's folder of the same home
// (checked on 2.1.352). The step's home is the step's own and goes with
// it: the transcript is put there before Claude Code starts, and read
// back when it ends, as the slot's user, who owns the files it makes.
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";

// UUID is a session's id as Claude Code takes it (--session-id).
export const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export interface SessionMeta {
  id: string;
  // project is gosidian's project of the step that made the session, ""
  // when the call named none.
  project: string;
  endpoint: string;
  created: string;
  used: string;
  bytes: number;
  steps: number;
  // cost is what Claude Code said the session had cost at its last step
  // kept: on a resumed session it says the session's cost so far, not the
  // step's (checked on 2.1.353), and the step's is the difference.
  cost: number;
}

export interface SessionsOptions {
  dir: string;
  keepDays: number;
  maxBytes: number;
  log(msg: string, fields?: Record<string, unknown>): void;
}

export class Sessions {
  readonly keepDays: number;
  readonly maxBytes: number;
  private o: SessionsOptions;
  private locks = new Map<string, Promise<unknown>>();

  constructor(o: SessionsOptions) {
    this.o = o;
    this.keepDays = o.keepDays;
    this.maxBytes = o.maxBytes;
    fs.mkdirSync(o.dir, { recursive: true });
    fs.chmodSync(o.dir, 0o700);
  }

  private file(id: string, ext: "jsonl" | "json"): string {
    if (!UUID.test(id)) throw new Error(`${JSON.stringify(id.slice(0, 64))} is not a session's id`);
    return path.join(this.o.dir, `${id}.${ext}`);
  }

  meta(id: string): SessionMeta | undefined {
    try {
      return JSON.parse(fs.readFileSync(this.file(id, "json"), "utf8"));
    } catch {
      return undefined;
    }
  }

  // take gives the transcript of the session id for a step of project on
  // endpoint, or why the step starts a new session instead.
  take(id: string, project: string, endpoint: string, now = Date.now()): { data: Buffer; meta: SessionMeta } | { reason: string } {
    if (!UUID.test(id)) return { reason: `${JSON.stringify(id.slice(0, 64))} is not a session's id` };
    const m = this.meta(id);
    // Another project's session is no session of this one.
    if (!m || m.project !== project || this.expired(m, now)) return { reason: `no session ${id} of this project: it ended (kept ${this.keepDays} days from its last step), or never was` };
    if (m.endpoint !== endpoint) return { reason: `the session ${id} was on the endpoint ${m.endpoint}, not ${endpoint}` };
    try {
      return { data: fs.readFileSync(this.file(id, "jsonl")), meta: m };
    } catch {
      return { reason: `no session ${id} of this project: its transcript is gone` };
    }
  }

  // save keeps the transcript of a step that succeeded.
  save(id: string, data: Buffer, project: string, endpoint: string, cost = 0, now = Date.now()): SessionMeta {
    const old = this.meta(id);
    const at = new Date(now).toISOString();
    const m: SessionMeta = { id, project, endpoint, created: old?.created ?? at, used: at, bytes: data.length, steps: (old?.steps ?? 0) + 1, cost };
    for (const [ext, body] of [["jsonl", data], ["json", JSON.stringify(m) + "\n"]] as const) {
      const f = this.file(id, ext);
      fs.writeFileSync(`${f}.tmp`, body, { mode: 0o600 });
      fs.renameSync(`${f}.tmp`, f);
    }
    return m;
  }

  private expired(m: SessionMeta, now: number): boolean {
    const used = Date.parse(m.used);
    return !Number.isFinite(used) || now - used > this.keepDays * 86_400_000;
  }

  // prune removes the sessions no step used for keep_days, and what a
  // save left half done; it gives how many sessions it removed.
  prune(now = Date.now()): number {
    let n = 0;
    for (const name of fs.readdirSync(this.o.dir)) {
      const f = path.join(this.o.dir, name);
      if (name.endsWith(".tmp")) {
        fs.rmSync(f, { force: true });
        continue;
      }
      const id = name.replace(/\.(jsonl|json)$/, "");
      if (!UUID.test(id) || !name.endsWith(".json")) continue;
      const m = this.meta(id);
      if (m && !this.expired(m, now)) continue;
      fs.rmSync(this.file(id, "jsonl"), { force: true });
      fs.rmSync(f, { force: true });
      n++;
    }
    // A transcript whose meta is gone is no session.
    for (const name of fs.readdirSync(this.o.dir)) {
      const id = name.replace(/\.jsonl$/, "");
      if (name.endsWith(".jsonl") && UUID.test(id) && !fs.existsSync(this.file(id, "json"))) fs.rmSync(path.join(this.o.dir, name), { force: true });
    }
    if (n) this.o.log("sessions removed", { count: n, keep_days: this.keepDays });
    return n;
  }

  // lock runs the steps of one session one at a time: a step resumes the
  // transcript the one before it kept.
  async lock<T>(id: string, fn: () => Promise<T>): Promise<T> {
    const before = this.locks.get(id) ?? Promise.resolve();
    const p = before.then(fn, fn);
    const tail = p.catch(() => undefined);
    this.locks.set(id, tail);
    try {
      return await p;
    } finally {
      if (this.locks.get(id) === tail) this.locks.delete(id);
    }
  }
}

// projectDir is the folder of Claude Code's sessions for the working
// folder cwd: each character but a letter or a digit made a dash.
export function projectDir(home: string, cwd: string): string {
  return path.join(home, ".claude", "projects", cwd.replace(/[^A-Za-z0-9]/g, "-"));
}

type User = { uid: number; gid: number } | undefined;

// putTranscript writes a session's transcript where Claude Code looks for
// it, as the step's user: Claude Code makes ~/.claude with mode 0700, and
// appends to the file.
export function putTranscript(home: string, cwd: string, id: string, data: Buffer, user: User): void {
  const dir = projectDir(home, cwd);
  const file = path.join(dir, `${id}.jsonl`);
  if (!user) {
    fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
    fs.writeFileSync(file, data, { mode: 0o600 });
    return;
  }
  const r = spawnSync("/bin/sh", ["-c", 'umask 077 && mkdir -p -- "$0" && cat > "$1"', dir, file], {
    input: data,
    env: { PATH: "/usr/bin:/bin" },
    cwd: "/",
    stdio: ["pipe", "ignore", "pipe"],
    timeout: 60_000,
    ...user,
  });
  if (r.status !== 0) throw new Error(`the session's transcript could not be put in the step's home: ${(r.stderr?.toString() || r.error?.message || `exit ${r.status}`).trim().slice(0, 300)}`);
}

// openRegular opens a regular file to read, or nothing: a link is refused by
// the open itself and the kind is the open file's, so what is read is what
// was checked. A named pipe opens without waiting for its writer.
function openRegular(file: string): number | undefined {
  let fd: number;
  try {
    fd = fs.openSync(file, fs.constants.O_RDONLY | fs.constants.O_NOFOLLOW | fs.constants.O_NONBLOCK);
  } catch {
    return undefined;
  }
  if (fs.fstatSync(fd).isFile()) return fd;
  fs.closeSync(fd);
  return undefined;
}

// readUpTo reads an open file to its end, too_large past max bytes: the
// bytes read are counted, not the size a file still growing had before.
function readUpTo(fd: number, max: number): Buffer | "too_large" {
  const chunks: Buffer[] = [];
  let total = 0;
  for (;;) {
    const b = Buffer.allocUnsafe(Math.min(1 << 20, max + 1 - total));
    const n = fs.readSync(fd, b, 0, b.length, null);
    if (n === 0) return Buffer.concat(chunks, total);
    total += n;
    if (total > max) return "too_large";
    chunks.push(b.subarray(0, n));
  }
}

// getTranscript reads the transcript of the session id from the step's
// home, as the step's user: a regular file under ~/.claude/projects (a
// link is not followed). undefined when there is none; too_large when it
// is over max bytes.
export function getTranscript(home: string, id: string, max: number, user: User): Buffer | "too_large" | undefined {
  const root = path.join(home, ".claude", "projects");
  if (!user) {
    let fd: number | undefined;
    try {
      for (const d of fs.readdirSync(root, { withFileTypes: true })) {
        // A link to a folder is no folder here, as for find below.
        if (d.isDirectory()) fd = openRegular(path.join(root, d.name, `${id}.jsonl`));
        if (fd !== undefined) break;
      }
    } catch {
      return undefined;
    }
    if (fd === undefined) return undefined;
    try {
      return readUpTo(fd, max);
    } finally {
      fs.closeSync(fd);
    }
  }
  const r = spawnSync("/bin/sh", ["-c", 'f=$(find "$0" -mindepth 2 -maxdepth 2 -type f -name "$1" 2>/dev/null | head -n 1); [ -n "$f" ] || exit 3; exec cat -- "$f"', root, `${id}.jsonl`], {
    env: { PATH: "/usr/bin:/bin" },
    cwd: "/",
    stdio: ["ignore", "pipe", "ignore"],
    maxBuffer: max,
    timeout: 60_000,
    ...user,
  });
  if ((r.error as NodeJS.ErrnoException | undefined)?.code === "ENOBUFS") return "too_large";
  if (r.status !== 0 || !r.stdout) return undefined;
  return r.stdout;
}
