// A command of the plugin's server (git, ssh): its arguments as a list,
// never through a shell, an environment of its own, a time limit, and its
// output kept within a cap.
import { spawn } from "node:child_process";

export interface ExecOptions {
  cwd?: string;
  env: NodeJS.ProcessEnv;
  timeoutMs?: number;
  signal?: AbortSignal;
  input?: string;
  // maxOutput caps what is kept of stdout and of stderr, in bytes; default
  // 4 MiB.
  maxOutput?: number;
}

export interface ExecResult {
  code: number;
  stdout: string;
  stderr: string;
  // cut: the command said more than maxOutput, and the rest is lost.
  cut: boolean;
}

const MAX_OUTPUT = 4 << 20;

export class ExecError extends Error {}

// exec runs cmd and gives its output; a code other than 0 is an ExecError
// with the end of what it said on stderr.
export async function exec(cmd: string, args: string[], o: ExecOptions): Promise<ExecResult> {
  const r = await run(cmd, args, o);
  if (r.code !== 0) {
    const said = (r.stderr || r.stdout).trim().split("\n").slice(-6).join("\n");
    throw new ExecError(`${cmd} ${args.find((a) => !a.startsWith("-") && !a.includes("=")) ?? ""}: exit ${r.code}${said ? `: ${said}` : ""}`);
  }
  return r;
}

// run runs cmd and gives its code and output, whatever the code. Past its
// time, or when the call is canceled, cmd ends with every process it started
// (git's ssh), which would else hold its output open; a call canceled already
// starts nothing.
export function run(cmd: string, args: string[], o: ExecOptions): Promise<ExecResult> {
  if (o.signal?.aborted) return Promise.resolve({ code: 128, stdout: "", stderr: "canceled", cut: false });
  return new Promise((resolve, reject) => {
    // detached: a process group of its own, which stop ends whole.
    const child = spawn(cmd, args, { cwd: o.cwd, env: o.env, detached: true, stdio: [o.input === undefined ? "ignore" : "pipe", "pipe", "pipe"] });
    const max = o.maxOutput ?? MAX_OUTPUT;
    let done = false;
    let cut = false;
    // The bytes, decoded once whole: a read may end inside a character.
    const keep = (from: NodeJS.ReadableStream) => {
      const parts: Buffer[] = [];
      let size = 0;
      from.on("data", (b: Buffer) => {
        if (size + b.length > max) {
          cut = true;
          b = b.subarray(0, max - size);
        }
        if (b.length) parts.push(b);
        size += b.length;
      });
      return () => Buffer.concat(parts).toString("utf8");
    };
    const stdout = keep(child.stdout!);
    const stderr = keep(child.stderr!);
    const stop = () => {
      try {
        if (child.pid) process.kill(-child.pid, "SIGKILL");
      } catch {
        // ended meanwhile
      }
    };
    const timer = o.timeoutMs ? setTimeout(stop, o.timeoutMs) : undefined;
    o.signal?.addEventListener("abort", stop, { once: true });
    const end = (f: () => void) => {
      if (done) return;
      done = true;
      if (timer) clearTimeout(timer);
      o.signal?.removeEventListener("abort", stop);
      f();
    };
    child.on("error", (err) => end(() => reject(err)));
    child.on("close", (code, sig) => end(() => resolve({ code: code ?? (sig ? 128 : 1), stdout: stdout(), stderr: stderr(), cut })));
    if (child.stdin) {
      // A command that stops reading early closes the pipe: what it did
      // not read is its business, its code says the rest.
      child.stdin.on("error", () => {});
      child.stdin.end(o.input);
    }
  });
}
