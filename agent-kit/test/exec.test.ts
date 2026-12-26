// The commands of the server: their output whole, their time limit and the
// call's cancellation, which stop what they started too.
import { test } from "node:test";
import assert from "node:assert/strict";
import { exec, run } from "../exec.ts";

const env = { PATH: process.env.PATH };

test("a command past its time ends with the processes it started", async () => {
  // git starts ssh, which holds its stderr: killing git alone left the step
  // waiting for a server that says nothing.
  const t0 = Date.now();
  const r = await run("sh", ["-c", "sleep 20 & wait"], { env, timeoutMs: 200 });
  assert.notEqual(r.code, 0);
  assert.ok(Date.now() - t0 < 5000, `${Date.now() - t0} ms`);
});

test("a call canceled between two commands does not start the second", async () => {
  const ac = new AbortController();
  ac.abort();
  await assert.rejects(exec("sh", ["-c", "echo ran"], { env, signal: ac.signal }), /canceled/);
});

test("a character cut between two reads of a pipe stays whole", async () => {
  // An odd byte first, so that a two-byte character lies across the reads.
  const r = await run(process.execPath, ["-e", "process.stdout.write('a' + 'è'.repeat(200000))"], { env });
  assert.equal(r.stdout, "a" + "è".repeat(200000));
});
