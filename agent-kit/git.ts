// The repository of a step (agent-run/1's repo setting). The plugin's
// server clones it on a branch of the step's own, the agent edits the
// files, and the server commits what changed, pushes the branch and opens a
// pull request. The agent never holds the preset's credentials, and the
// server runs nothing of the repository's: the git folder lies outside the
// work tree, where the agent reads it (git log, git diff) and cannot write
// it, and every git command runs without hooks, without the system's or a
// user's configuration, without filters.
import fs from "node:fs";
import path from "node:path";
import { apiRefusal, refusal, RepoError, type Repo } from "./repos.ts";
import { exec } from "./exec.ts";
import { openPR } from "./pulls.ts";
import { knownHostsFile, sshCommand } from "./ssh.ts";

export { RepoError };

export interface RepoRequest {
  name: string;
  base?: string;
  branch?: string;
  // resume continues branch, which an earlier step pushed (a task's
  // attempt sent back): the work tree has its files, and the commit goes on
  // top. A branch that is not there starts from base, as without it.
  resume?: boolean;
  push?: boolean;
  pr?: boolean | { title?: string; body?: string };
}

export interface RepoOutput {
  name: string;
  base: string;
  branch: string;
  commit?: string;
  changed: number;
  // files are the paths in the repository of the files the commit changed,
  // sorted: added, modified, deleted, and a renamed one as its old path and
  // its new one (the diff runs with --no-renames). As many as changed, so
  // at most the preset's max_files.
  files: string[];
  insertions: number;
  deletions: number;
  pushed: boolean;
  // resumed: the step continued its branch (resume), which was there; its
  // files, insertions and deletions are then the branch's since base, the
  // earlier steps' with this one's.
  resumed?: boolean;
  pr_url?: string;
  note?: string;
}

// What every git command of the server runs with, whatever the repository
// or the agent wrote: no hooks, no fsmonitor, no ext:: transport, no
// credential helper, no signing.
const SAFE = [
  "-c", "core.hooksPath=/dev/null",
  "-c", "core.fsmonitor=false",
  "-c", "protocol.ext.allow=never",
  "-c", "credential.helper=",
  "-c", "commit.gpgSign=false",
  "-c", "core.autocrlf=false",
  "-c", "advice.detachedHead=false",
];

const GIT_TIMEOUT = 10 * 60_000;

// A list of git's (the files of a large repository) is read whole or not at
// all: the server never works on a part of it.
const GIT_OUTPUT = 128 << 20;

// repoSettingSchema is the JSON Schema of the node's repo setting, from the
// preset's repositories.
export function repoSettingSchema(repos: Repo[]): Record<string, unknown> {
  return {
    type: "object",
    additionalProperties: false,
    required: ["name"],
    description: "A repository of the preset to work on: the plugin clones it on a branch of the step's own and commits what the agent changed; the agent only edits",
    properties: {
      name: { enum: repos.map((r) => r.name) },
      base: { type: "string", description: "The branch to start from; default the preset's" },
      branch: { type: "string", description: "The branch to commit on, under the preset's prefix; default <prefix><run>-<step>" },
      resume: {
        type: "boolean",
        description: "Continue branch, which an earlier step pushed: the work tree has its files and the commit goes on top; the output's files are then the branch's since base. A branch that is not there starts from base (resumed false)",
      },
      push: { type: "boolean", default: true },
      pr: {
        description: "Open a pull request (a repository with pr in the preset)",
        anyOf: [{ type: "boolean" }, { type: "object", additionalProperties: false, properties: { title: { type: "string" }, body: { type: "string" } } }],
      },
    },
  };
}

export class Workspace {
  readonly repo: Repo;
  readonly req: RepoRequest;
  readonly base: string;
  readonly branch: string;
  readonly gitDir: string;
  readonly workTree: string;
  // readOnly: a checkout (checkout), whose changes are never committed.
  readonly readOnly: boolean;
  // resumed: open continued the branch, which was there (resume).
  resumed = false;
  private readonly env: NodeJS.ProcessEnv;
  private readonly signal?: AbortSignal;

  private constructor(repo: Repo, req: RepoRequest, base: string, branch: string, root: string, workTree: string, signal?: AbortSignal, readOnly = false) {
    const refused = refusal(repo) ?? (req.pr ? apiRefusal(repo) : undefined);
    if (refused) throw new RepoError(refused);
    this.repo = repo;
    this.req = req;
    this.base = base;
    this.branch = branch;
    this.gitDir = path.join(root, "git");
    this.workTree = workTree;
    this.signal = signal;
    this.readOnly = readOnly;
    // The server's own home for git and ssh: only it reads it.
    const home = path.join(root, "git-home");
    fs.mkdirSync(home, { mode: 0o700 });
    this.env = {
      PATH: process.env.PATH ?? "/usr/local/bin:/usr/bin:/bin",
      HOME: home,
      LANG: "C",
      GIT_CONFIG_NOSYSTEM: "1",
      GIT_CONFIG_GLOBAL: "/dev/null",
      GIT_TERMINAL_PROMPT: "0",
    };
    if (repo.key_file) this.env.GIT_SSH_COMMAND = sshCommand(repo.key_file, knownHostsFile(home, repo.known_hosts ?? ""));
  }

  // open clones repo into workTree (which must not exist) on base and
  // starts the step's branch; the git folder goes in root, a folder only
  // the server writes. The slot's user may then edit every file.
  static async open(repo: Repo, req: RepoRequest, o: { root: string; workTree: string; defaultBranch: string; signal?: AbortSignal }): Promise<Workspace> {
    const base = req.base ?? repo.base;
    const branch = req.branch ?? o.defaultBranch;
    const w = new Workspace(repo, req, base, branch, o.root, o.workTree, o.signal);
    await w.checkRef(base, "base");
    await w.checkRef(branch, "branch");
    if (!branch.startsWith(repo.branch_prefix)) throw new RepoError(`branch ${branch}: a step commits under ${repo.branch_prefix}`);
    if (repo.protected.includes(branch)) throw new RepoError(`branch ${branch} is protected: a step never commits on it`);
    if (req.resume && !req.branch) throw new RepoError("resume continues a branch: the request names none (branch)");
    const depth = repo.depth > 0 ? [`--depth=${repo.depth}`] : [];
    await w.git(["clone", "--quiet", "--no-checkout", "--single-branch", `--branch=${base}`, `--separate-git-dir=${w.gitDir}`, ...depth, "--", repo.url, w.workTree], { bare: true });
    const remote = `refs/remotes/origin/${branch}`;
    if (req.resume && (await w.git(["ls-remote", "--heads", "origin", `refs/heads/${branch}`])).trim()) {
      await w.git(["fetch", "--quiet", ...depth, "origin", `+refs/heads/${branch}:${remote}`]);
      await w.git(["checkout", "--quiet", "-b", branch, remote]);
      w.resumed = true;
    } else {
      await w.git(["checkout", "--quiet", "-b", branch]);
    }
    openUp(w.workTree);
    return w;
  }

  // checkout clones repo into workTree (which must not exist) at ref, a
  // branch, a tag or a commit (default the repository's base), detached:
  // a step that runs on the files, whose changes are never committed. The
  // git folder goes in root, as with open.
  static async checkout(repo: Repo, ref: string | undefined, o: { root: string; workTree: string; signal?: AbortSignal }): Promise<Workspace> {
    const want = ref ?? repo.base;
    if (want.startsWith("-") || !/^[\x21-\x7e]{1,255}$/.test(want)) throw new RepoError(`ref ${JSON.stringify(want)} is not a branch, a tag or a commit`);
    const w = new Workspace(repo, { name: repo.name, push: false }, want, "", o.root, o.workTree, o.signal, true);
    const depth = repo.depth > 0 ? [`--depth=${repo.depth}`] : [];
    // A depth alone would fetch the remote's default branch and no other.
    await w.git(["clone", "--quiet", "--no-checkout", "--no-single-branch", `--separate-git-dir=${w.gitDir}`, ...depth, "--", repo.url, w.workTree], { bare: true });
    await w.git(["checkout", "--quiet", "--detach", await w.resolve(want)]);
    openUp(w.workTree);
    return w;
  }

  // head is the commit the work tree is at.
  async head(): Promise<string> {
    return (await this.git(["rev-parse", "HEAD"])).trim();
  }

  // resolve gives the commit of ref: a branch of the remote, a tag, or a
  // commit.
  private async resolve(ref: string): Promise<string> {
    for (const name of [`refs/remotes/origin/${ref}`, `refs/tags/${ref}`, ref]) {
      try {
        const sha = (await this.git(["rev-parse", "--verify", "--quiet", "--end-of-options", `${name}^{commit}`])).trim();
        if (sha) return sha;
      } catch {
        // not this kind of ref
      }
    }
    throw new RepoError(`repository ${this.repo.name} has no branch, tag or commit ${ref}`);
  }

  // agentConfig is a git configuration for the agent's home: it may read
  // the repository (log, diff, status), which belongs to the server.
  agentConfig(): string {
    return `[safe]\n\tdirectory = ${this.workTree}\n[core]\n\thooksPath = /dev/null\n`;
  }

  // finish commits what the agent changed, within the preset's limits,
  // pushes the branch and opens the pull request, as the request says.
  async finish(message: string): Promise<RepoOutput> {
    if (this.readOnly) throw new RepoError(`repository ${this.repo.name} is a checkout: nothing is committed`);
    const out: RepoOutput = { name: this.repo.name, base: this.base, branch: this.branch, changed: 0, files: [], insertions: 0, deletions: 0, pushed: false, ...(this.resumed ? { resumed: true } : {}) };
    const nested = await this.nested();
    if (nested.length) out.note = `submodules changed by the agent are left as they were: ${nested.slice(0, 5).join(", ")}${nested.length > 5 ? "…" : ""}`;
    const { files, bytes } = await this.scan();
    if (files > this.repo.max_files) throw new RepoError(`${files} files changed, at most ${this.repo.max_files}: nothing committed`);
    if (bytes > this.repo.max_bytes) throw new RepoError(`${bytes} bytes changed, at most ${this.repo.max_bytes}: nothing committed`);
    await this.git(["add", "--all", "--", ".", ...nested.map((p) => `:(exclude,top,literal)${p}`)]);
    Object.assign(out, numstat(await this.git(["diff", "--cached", "--numstat", "--no-renames", "-z", "HEAD"])));
    const noted = (note: string) => (out.note ? `${note}; ${out.note}` : note);
    if (out.changed === 0) return { ...out, note: noted(this.resumed ? "nothing changed since the branch's last commit: no commit" : "nothing changed: no commit") };
    const { name, email } = this.repo.author;
    await this.git(["-c", `user.name=${name}`, "-c", `user.email=${email}`, "commit", "--quiet", "--no-verify", "--file=-"], { input: message });
    out.commit = (await this.git(["rev-parse", "HEAD"])).trim();
    if (this.resumed) {
      // The branch's files since base, which a pull request shows: the
      // earlier steps' too. A shallow clone may not reach where it left
      // base: then this commit's alone.
      let since = "";
      try {
        since = (await this.git(["merge-base", `refs/remotes/origin/${this.base}`, "HEAD"])).trim();
      } catch {
        out.note = noted("the branch's start is beyond the clone's depth: the files are this commit's");
      }
      if (since) Object.assign(out, numstat(await this.git(["diff", "--numstat", "--no-renames", "-z", since, "HEAD"])));
    }
    if (this.req.push === false) return out;
    await this.git(["push", "--porcelain", "origin", `HEAD:refs/heads/${this.branch}`]);
    out.pushed = true;
    if (!this.req.pr) return out;
    if (!this.repo.pr) return { ...out, note: noted(`repository ${this.repo.name} has no pull requests in the preset: the branch is pushed`) };
    const ask = typeof this.req.pr === "object" ? this.req.pr : {};
    const first = message.split("\n")[0].trim();
    out.pr_url = await openPR(this.repo, this.branch, this.base, ask.title ?? first, ask.body ?? message, this.signal);
    return out;
  }

  // nested gives the submodules' folders the agent made a repository in. To
  // tell whether one changed, git would run in it, as the server, with the
  // configuration the agent wrote there: they are left out of the commit.
  private async nested(): Promise<string[]> {
    const out: string[] = [];
    for (const entry of (await this.git(["ls-files", "--stage", "-z"])).split("\0")) {
      if (!entry.startsWith("160000 ")) continue;
      const p = entry.slice(entry.indexOf("\t") + 1);
      try {
        fs.lstatSync(path.join(this.workTree, p, ".git"));
      } catch (err) {
        if (["ENOENT", "ENOTDIR"].includes((err as NodeJS.ErrnoException).code ?? "")) continue;
      }
      out.push(p);
    }
    return out;
  }

  // scan checks the files the agent changed before git reads them: plain
  // files of one link, folders and symbolic links only (a hard link could
  // bring in a file only the server reads), within the limits.
  private async scan(): Promise<{ files: number; bytes: number }> {
    const list = await this.git(["ls-files", "-z", "--modified", "--deleted", "--others", "--exclude-standard"]);
    const paths = [...new Set(list.split("\0").filter(Boolean))];
    let bytes = 0;
    for (const p of paths) {
      let st: fs.Stats;
      try {
        st = fs.lstatSync(path.join(this.workTree, p));
      } catch {
        continue; // deleted
      }
      if (st.isSymbolicLink()) continue;
      if (!st.isFile()) throw new RepoError(`${p} is not a file: nothing committed`);
      if (st.nlink > 1) throw new RepoError(`${p} is a hard link: nothing committed`);
      bytes += st.size;
    }
    return { files: paths.length, bytes };
  }

  private async checkRef(name: string, what: string): Promise<void> {
    if (name.startsWith("-")) throw new RepoError(`${what} ${name} is not a branch's name`);
    try {
      await this.git(["check-ref-format", "--branch", name], { bare: true });
    } catch {
      throw new RepoError(`${what} ${name} is not a branch's name`);
    }
  }

  private async git(args: string[], o: { bare?: boolean; input?: string } = {}): Promise<string> {
    const where = o.bare ? [] : [`--git-dir=${this.gitDir}`, `--work-tree=${this.workTree}`];
    try {
      // A command of no repository runs in the step's folder, never in a
      // repository the server's own folder may be in.
      const r = await exec("git", [...SAFE, ...where, ...args], {
        cwd: o.bare ? path.dirname(this.gitDir) : this.workTree,
        env: this.env,
        timeoutMs: GIT_TIMEOUT,
        signal: this.signal,
        input: o.input,
        maxOutput: GIT_OUTPUT,
      });
      if (r.cut) throw new Error(`git ${args[0]} said more than ${GIT_OUTPUT >> 20} MiB`);
      return r.stdout;
    } catch (err) {
      throw new RepoError(`repository ${this.repo.name}: ${redact((err as Error).message)}`);
    }
  }
}

// numstat reads git diff --numstat -z: the files, sorted, and the lines
// added and deleted (none for a binary file).
function numstat(stat: string): Pick<RepoOutput, "changed" | "files" | "insertions" | "deletions"> {
  const out = { changed: 0, files: [] as string[], insertions: 0, deletions: 0 };
  for (const entry of stat.split("\0")) {
    const m = /^(\d+|-)\t(\d+|-)\t(.+)$/s.exec(entry);
    if (!m) continue;
    out.changed++;
    out.files.push(m[3]);
    out.insertions += m[1] === "-" ? 0 : Number(m[1]);
    out.deletions += m[2] === "-" ? 0 : Number(m[2]);
  }
  out.files.sort();
  return out;
}

// redact hides the credentials a URL may carry (https://user:token@host)
// in what git says, which goes into the node's error.
export function redact(s: string): string {
  return s.replace(/([a-z][a-z0-9+.-]*:\/\/)[^/@\s]+@/gi, "$1***@");
}

// openUp lets the slot's user edit the checked-out files: folders 0777,
// files 0666 (0777 when executable). Links stay as they are; .git, the
// pointer to the git folder, stays the server's.
function openUp(dir: string, top = true): void {
  fs.chmodSync(dir, 0o777);
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isSymbolicLink() || (top && e.name === ".git")) continue;
    if (e.isDirectory()) openUp(p, false);
    else if (e.isFile()) fs.chmodSync(p, fs.statSync(p).mode & 0o111 ? 0o777 : 0o666);
  }
}
