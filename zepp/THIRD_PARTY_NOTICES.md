# Third-party notices: gosidian-zepp

The plugin's own code (the Go server, its tests, the Dockerfile) is
MIT-licensed (the `LICENSE` at the root of this repository). Its image
holds the works of others, unmodified, under their own licenses; the texts
this folder adds are in the image under `/licenses`.

## ZeppBridge

`zeppbridge-cli` and `zeppbridge-mcp` (`/usr/local/bin`) are
[ZeppBridge](https://github.com/lingcang728/ZeppBridge) 3.2.1, MIT
(`ZeppBridge-LICENSE.txt`), from the release's
`zeppbridge-tools-3.2.1-Linux-x64.zip`, unmodified. Its `NOTICE`
(`ZeppBridge-NOTICE.txt`) credits the workout-detail decoding derived
from zepp-fit-extractor, Apache-2.0 (`Apache-2.0.txt`). The programs link
the Rust crates that ZeppBridge's `src-tauri/Cargo.lock` lists at the tag
`v3.2.1`, under their own licenses.

ZeppBridge is an independent project, not a product of Zepp; Zepp and
Amazfit are marks of their owners.

## The page

The app's page is the plugin's own TypeScript, built with Vite: it
bundles no library.

## Go

The server is compiled with Go (BSD-3-Clause) and the modules it links,
whose licenses are under `/licenses/go-modules`, listed in its `INDEX`:
mcp-go (MIT) and those it needs.

## Debian

The base is `debian:trixie-slim`, Debian 13, with `ca-certificates`
(MPL-2.0 and GPL-2.0+), `libdbus-1-3` (AFL-2.1 or GPL-2.0+) and `tzdata`
(public domain), each package's copyright in
`/usr/share/doc/<package>/copyright`.
