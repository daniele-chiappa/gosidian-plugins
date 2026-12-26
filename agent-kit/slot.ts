// The folder of a step and the user of its slot. The server runs as root
// with CAP_SETUID and CAP_SETGID only: without CAP_DAC_OVERRIDE it neither
// reads nor empties what the slot's user made for itself (mktemp -d makes
// 0700, Go's module cache 0555), and without CAP_CHOWN it gives nothing
// away. What it may not do itself is done by a shell it starts as that user.
import fs from "node:fs";
import { spawn, spawnSync } from "node:child_process";
import { signalGroup, type SlotUser } from "./signal.ts";

export type Log = (msg: string, fields?: Record<string, unknown>) => void;

const ENV = { PATH: "/usr/bin:/bin" };

// asUser runs a script of sh as the slot's user (as the server's without
// one), with the uid as $0, and waits for its end; it never throws. It does
// not hold up the server, whose other steps go on.
function asUser(script: string, args: string[], user: SlotUser | undefined, timeoutMs: number): Promise<void> {
  return new Promise((ok) => {
    const uid = String(user?.uid ?? process.getuid?.() ?? 0);
    const child = spawn("/bin/sh", ["-c", script, uid, ...args], { env: ENV, cwd: "/", stdio: "ignore", detached: true, ...(user ?? {}) });
    const timer = setTimeout(() => signalGroup(child.pid, "SIGKILL", user), timeoutMs);
    const end = () => {
      clearTimeout(timer);
      ok();
    };
    child.on("error", end);
    child.on("exit", end);
  });
}

// makeRoot makes a step's folder. As root it is the server's with the slot's
// group, mode 0750: its user enters it, the other slots' users do not,
// whatever they learn of its name.
export function makeRoot(root: string, user: SlotUser | undefined): void {
  if (!user) {
    fs.mkdirSync(root);
    fs.chmodSync(root, 0o711);
    return;
  }
  // A process of root's with the slot's group makes it: root without
  // CAP_CHOWN cannot give it that group afterwards.
  const r = spawnSync("mkdir", ["-m", "750", "--", root], { gid: user.gid, env: ENV, encoding: "utf8" });
  if (r.status !== 0) throw new Error(`the step's folder: ${r.stderr || r.error?.message}`);
}

// openToServer lets the server read what the slot's user left in dirs (the
// step's out/, its repository), whatever the modes it gave its files.
export async function openToServer(dirs: string[], user: SlotUser | undefined): Promise<void> {
  await asUser(
    'find "$@" -xdev -user "$0" -type d ! -perm -755 -exec chmod u+rwx,go+rx {} \\; 2>/dev/null; find "$@" -xdev -user "$0" -type f ! -perm -444 -exec chmod a+r {} + 2>/dev/null; true',
    dirs, user, 120_000,
  );
}

// removeStep removes a step's folder, once its processes are gone: the
// slot's user empties its own folders in it (own), the server removes the
// rest. Then the user removes what it left in the folders every step shares
// (/tmp, /var/tmp, /dev/shm), where a later step, of another project, would
// find it. A folder left behind is logged: it never fails the step, whose
// result is made.
export async function removeStep(root: string, own: string[], user: SlotUser | undefined, log: Log): Promise<void> {
  const dirs = own.filter((d) => {
    try {
      return fs.lstatSync(d).isDirectory();
    } catch {
      return false;
    }
  });
  if (dirs.length) {
    await asUser(
      'find "$@" -xdev -user "$0" -type d ! -perm -700 -exec chmod u+rwx {} \\; 2>/dev/null; for d in "$@"; do find "$d" -xdev -mindepth 1 -maxdepth 1 -exec rm -rf -- {} + 2>/dev/null; done; true',
      dirs, user, 120_000,
    );
  }
  try {
    await fs.promises.rm(root, { recursive: true, force: true });
  } catch (e) {
    log("a step's folder was left behind", { dir: root, error: (e as Error).message });
  }
  if (user) await sweep(user);
}

// SHARED are the folders every user of the image may write.
const SHARED = ["/tmp", "/var/tmp", "/dev/shm"];

function sweep(user: SlotUser): Promise<void> {
  return asUser(
    'for d in "$@"; do find "$d" -xdev -mindepth 1 -user "$0" -type d ! -perm -700 -exec chmod u+rwx {} \\; 2>/dev/null; find "$d" -xdev -mindepth 1 -user "$0" -prune -exec rm -rf -- {} + 2>/dev/null; done; true',
    SHARED, user, 120_000,
  );
}
