// The folder of a step and its slot's user. As root (as in CI's container)
// with a slot's user of its own; else with the test's.
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { makeRoot, openToServer, removeStep } from "../slot.ts";

const root = process.getuid?.() === 0;
const user = root ? { uid: 19997, gid: 19998 } : undefined;
const as = (script: string, cwd: string) => {
  const r = spawnSync("/bin/sh", ["-c", script], { cwd, encoding: "utf8", ...(user ?? {}) });
  assert.equal(r.status, 0, r.stderr);
};

function step(): { dir: string; work: string } {
  const runs = fs.mkdtempSync(path.join(os.tmpdir(), "slot-"));
  fs.chmodSync(runs, 0o711);
  const dir = path.join(runs, "step");
  makeRoot(dir, user);
  const work = path.join(dir, "work");
  fs.mkdirSync(work);
  fs.chmodSync(work, 0o1777);
  return { dir, work };
}

test("a step's folder is the server's, and only its slot's group enters it", () => {
  const st = fs.statSync(step().dir);
  assert.equal(st.mode & 0o7777, root ? 0o750 : 0o711);
  assert.equal(st.uid, process.getuid?.());
  if (user) assert.equal(st.gid, user.gid);
});

test("what the slot's user made for itself alone: the server reads it, then removes it", async () => {
  const { dir, work } = step();
  as("umask 077; mkdir a a/b && echo x > a/b/f && mkdir ro && echo y > ro/f && chmod 400 ro/f && chmod 500 ro && mkdir shut && chmod 000 shut && mkdir .dot && ln -s /etc l", work);
  await openToServer([work], user);
  assert.equal(fs.statSync(path.join(work, "a", "b")).mode & 0o755, 0o755);
  assert.equal(fs.statSync(path.join(work, "a", "b", "f")).mode & 0o444, 0o444);
  assert.equal(fs.statSync(path.join(work, "ro", "f")).mode & 0o777, 0o444, "no more than reading");
  as("chmod 500 ro a/b", work);
  const logs: string[] = [];
  await removeStep(dir, [work, path.join(dir, "gone")], user, (m) => logs.push(m));
  assert.equal(fs.existsSync(dir), false);
  assert.deepEqual(logs, []);
  assert.ok(fs.existsSync("/etc"));
});

test("what a step leaves in the folders every step shares goes with it, and nothing of another's", { skip: !root && "not root" }, async () => {
  const { dir, work } = step();
  const mine = path.join("/tmp", `slot-left-${process.pid}`);
  const other = path.join("/tmp", `slot-other-${process.pid}`);
  fs.writeFileSync(other, "x");
  as(`umask 077; mkdir ${mine} && echo x > ${mine}/f && chmod 500 ${mine}; echo x > /dev/shm/${path.basename(mine)}`, work);
  await removeStep(dir, [work], user, () => {});
  assert.equal(fs.existsSync(mine), false);
  assert.equal(fs.existsSync(`/dev/shm/${path.basename(mine)}`), false);
  assert.ok(fs.existsSync(other));
  fs.rmSync(other);
});
