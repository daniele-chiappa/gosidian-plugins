// A fake npm registry for the tests of the install: the dist-tags, the
// metadata and the tarballs of Claude Code as npm has them, the wrapper and
// the platform's package it brings as an optional dependency, whose
// "native binary" is a tiny ELF that prints a version. It fails as a
// registry or a network does: a status, a wrong integrity, a tarball cut
// halfway, a binary that does not start.
import http from "node:http";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import crypto from "node:crypto";
import zlib from "node:zlib";
import type { AddressInfo } from "node:net";
import { PACKAGE } from "../src/versions.ts";

const PLATFORM = `${PACKAGE}-linux-x64-musl`;

// Fault is what the registry does wrong: down drops every connection;
// status answers every request with it; integrity and cut are about the platform's tarball (the wrapper's with
// wrapper).
export interface Fault {
  down?: boolean;
  status?: number;
  integrity?: boolean;
  cut?: boolean;
  wrapper?: boolean;
}

export interface FakeNpm {
  url: string;
  tags: Record<string, string>;
  // versions by number: the exit code of their binary, 0 for one that works.
  versions: Record<string, number>;
  fault: Fault;
  // pad is how many bytes more the platform's binary has.
  pad: number;
  // seen are the requests, as "<method> <path>".
  seen: string[];
  close(): Promise<void>;
}

export async function fakeNpm(tags: Record<string, string>, versions: Record<string, number>): Promise<FakeNpm> {
  const server = http.createServer((req, res) => {
    const p = decodeURIComponent(new URL(req.url ?? "/", "http://x").pathname);
    npm.seen.push(`${req.method} ${p}`);
    if (npm.fault.down) return void res.destroy();
    if (npm.fault.status) return void res.writeHead(npm.fault.status, { "content-type": "application/json" }).end('{"error":"no"}');
    const json = (v: unknown) => void res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify(v));
    if (p === `/-/package/${PACKAGE}/dist-tags`) return json(npm.tags);
    const tgz = /^\/tgz\/(wrapper|platform)-(.+)\.tgz$/.exec(p);
    if (tgz && tgz[2] in npm.versions) {
      const data = tarball(tgz[1], tgz[2], npm.versions[tgz[2]], npm.pad);
      res.writeHead(200, { "content-type": "application/octet-stream", "content-length": data.length });
      if (npm.fault.cut && (tgz[1] === "wrapper") === Boolean(npm.fault.wrapper)) return void res.write(data.subarray(0, data.length >> 1), () => res.destroy());
      return void res.end(data);
    }
    const kind = p === `/${PACKAGE}` ? "wrapper" : p === `/${PLATFORM}` ? "platform" : "";
    if (!kind) return void res.writeHead(404, { "content-type": "application/json" }).end('{"error":"not found"}');
    json({
      name: p.slice(1),
      "dist-tags": npm.tags,
      versions: Object.fromEntries(Object.keys(npm.versions).map((v) => {
        const wrong = npm.fault.integrity && (kind === "wrapper") === Boolean(npm.fault.wrapper);
        const sum = crypto.createHash("sha512").update(wrong ? "another file" : tarball(kind, v, npm.versions[v], npm.pad)).digest("base64");
        return [v, { ...manifest(kind, v), dist: { tarball: `${npm.url}/tgz/${kind}-${v}.tgz`, integrity: `sha512-${sum}` } }];
      })),
    });
  });
  const npm: FakeNpm = { url: "", tags, versions, fault: {}, pad: 0, seen: [], close: () => new Promise((ok) => (server.closeAllConnections(), server.close(() => ok()))) };
  await new Promise<void>((ok) => server.listen(0, "127.0.0.1", ok));
  npm.url = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  return npm;
}

// quickNpm is npm without the pauses between its tries of a download (10
// seconds and more), for NpmInstaller's npm option.
export function quickNpm(): { npm: string; done(): void } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "quick-npm-"));
  const npm = path.join(dir, "npm");
  fs.writeFileSync(npm, '#!/bin/sh\nnpm_config_fetch_retries=0 exec npm "$@"\n', { mode: 0o755 });
  return { npm, done: () => fs.rmSync(dir, { recursive: true, force: true }) };
}

function manifest(kind: string, version: string): Record<string, unknown> {
  return kind === "wrapper"
    ? { name: PACKAGE, version, bin: { claude: "bin/claude.exe" }, optionalDependencies: { [PLATFORM]: version } }
    : { name: PLATFORM, version, os: ["linux"], cpu: ["x64"] };
}

const made = new Map<string, Buffer>();

function tarball(kind: string, version: string, exit: number, pad: number): Buffer {
  const key = [kind, version, exit, pad].join();
  const had = made.get(key);
  if (had) return had;
  const files: [string, Buffer, number][] = [["package.json", Buffer.from(JSON.stringify(manifest(kind, version))), 0o644]];
  files.push(kind === "wrapper" ? ["bin/claude.exe", Buffer.from("echo a placeholder\n"), 0o755] : ["claude", Buffer.concat([elf(`${version} (Claude Code)\n`, exit), noise(pad)]), 0o755]);
  const data = zlib.gzipSync(Buffer.concat([...files.flatMap(([name, body, mode]) => entry(`package/${name}`, body, mode)), Buffer.alloc(1024)]));
  made.set(key, data);
  return data;
}

// noise is n bytes that do not compress, the same each time.
function noise(n: number): Buffer {
  return crypto.createCipheriv("aes-128-ctr", Buffer.alloc(16), Buffer.alloc(16)).update(Buffer.alloc(n));
}

// entry is a file of a tar archive (ustar): its header and its data.
function entry(name: string, data: Buffer, mode: number): Buffer[] {
  const h = Buffer.alloc(512);
  const octal = (n: number, at: number, len: number) => h.write(n.toString(8).padStart(len - 1, "0") + "\0", at, "latin1");
  h.write(name, 0, "latin1");
  octal(mode, 100, 8);
  octal(0, 108, 8);
  octal(0, 116, 8);
  octal(data.length, 124, 12);
  octal(0, 136, 12);
  h.write("        0", 148, "latin1"); // the checksum's blanks, and a file
  h.write("ustar\x0000", 257, "latin1");
  h.write(h.reduce((a, b) => a + b, 0).toString(8).padStart(6, "0") + "\0 ", 148, "latin1");
  return [h, data, Buffer.alloc((512 - (data.length % 512)) % 512)];
}

// elf is a static x86-64 program that prints text and exits with code.
function elf(text: string, code: number): Buffer {
  const u32 = (n: number) => [n & 255, (n >> 8) & 255, (n >> 16) & 255, (n >> 24) & 255];
  const out = Buffer.from(text);
  const prog = Buffer.from([
    0xb8, ...u32(1), 0xbf, ...u32(1), // write to 1
    0x48, 0x8d, 0x35, ...u32(5 + 2 + 5 + 5 + 2), // the text, after the code
    0xba, ...u32(out.length), 0x0f, 0x05,
    0xb8, ...u32(60), 0xbf, ...u32(code), 0x0f, 0x05, // exit
  ]);
  const size = 64 + 56 + prog.length + out.length;
  const h = Buffer.alloc(64 + 56);
  h.set([0x7f, 0x45, 0x4c, 0x46, 2, 1, 1]);
  h.writeUInt16LE(2, 16); // an executable
  h.writeUInt16LE(62, 18); // x86-64
  h.writeUInt32LE(1, 20);
  h.writeBigUInt64LE(0x400000n + 120n, 24); // the entry point
  h.writeBigUInt64LE(64n, 32); // the program header
  h.writeUInt16LE(64, 52);
  h.writeUInt16LE(56, 54);
  h.writeUInt16LE(1, 56);
  h.writeUInt32LE(1, 64); // a segment to load, read and run
  h.writeUInt32LE(5, 68);
  h.writeBigUInt64LE(0x400000n, 80);
  h.writeBigUInt64LE(0x400000n, 88);
  h.writeBigUInt64LE(BigInt(size), 96);
  h.writeBigUInt64LE(BigInt(size), 104);
  h.writeBigUInt64LE(0x1000n, 112);
  return Buffer.concat([h, prog, out]);
}
