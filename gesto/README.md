# gesto

A gosidian plugin for **Gesto**: exercises written as text in a note, a
` ```gesto ` block of YAML (poses by joint angles, phases, tempo, reps,
contacts, muscles), which gosidian's agents check and look at, and a page
that plays them on a 3D body whose muscles light up as they work.

The work is done by the `gesto` command of the image it builds on, from
gesto's own repository: the plugin runs it once a call, keeps no data and
reads no vault (the exercise comes in the call).

## The tools

Seen by the agents as `gesto_<tool>`; `preview` is `write`, the others
`read`:

| Tool | |
|---|---|
| `catalog` | how to write an exercise (a short guide) and everything it can name: joints with their degrees of freedom and limits, muscles and groups (Italian and English names), contact sites, equipment, phase kinds |
| `validate` | `exercise` (the YAML, or the whole note), `body` (`male`, `female`), `build` (`height` in m, `weight` in kg, `muscle` 0..1: one person's body on the preset): errors with their place (`poses.bottom.hip_l.flexion`), and what the body does — each pose's pelvis pitch, contacts and IK, balance, the lowest part, the phases' timing, the muscles at work |
| `render` | the same, plus `views` (`front`, `threequarter`, `side`, `back`, `top`, at most 4) and `at` (poses or seconds, at most 12): one PNG, a column a moment and a row a view, with the summary as text |
| `preview` | the same as `render`, plus `name` (the note's, without `.png`), one row (`threequarter`) by default: the note's picture, given back as the file `<name>.png`, which gosidian keeps among the project's attachments (v2.189.0 or later; an older gosidian hands its bytes to the agent). The result's `line` (`![Gesto: <name>](<name>.png)`, which gosidian rewrites as the attachment's address) goes at the top of the note, in place of an earlier preview's line, which starts the same way; the catalogue's guide says so |

A render takes about a second on four CPUs: Mesa's software Vulkan
(lavapipe), no GPU. `GESTO_RENDERS` of them run at once.

## The viewer

`/app/` plays an exercise: its text, the report, the muscles at work, the
body from any side. It loads the WebGPU package where the browser has
WebGPU, the WebGL2 one elsewhere. Its CSP lets only its own files in, and
only `GESTO_FRAME_ANCESTORS` frame it. `/app/about` lists its references:
the bodies, the muscle map's attribution, the Rust crates in the wasm and
in the command, whose texts are under `/licenses/crates/`.

With `GESTO_PUBLIC_URL` the manifest offers it as gosidian's app for the
notes `type: gesto`, with the bridge `block/1` (gosidian's
`docs/plugins.md`): the window opens the note in the viewer, which plays
its ```` ```gesto ```` block and saves the text you edit back into that
block, on the note's etag and with the rights of whoever is logged in. A
note changed meanwhile is a conflict: reload it, or save over it.

## Running it

```bash
docker run -d --name gosidian-gesto --read-only --tmpfs /tmp \
  -e GOSIDIAN_PLUGIN_TOKEN=… gosidian-gesto:0.1.2
```

| Variable | Default | |
|---|---|---|
| `GOSIDIAN_PLUGIN_TOKEN` | | the bearer gosidian sends to `/mcp` |
| `PORT` | 8000 | |
| `GESTO_RENDERS` | 2 | renders at once (each takes every CPU while it runs) |
| `GESTO_TIMEOUT` | 60 | seconds a call of the command may take |
| `GESTO_MAX_PIXELS` | 1300000 | a sheet's size: its cells shrink to fit |
| `GESTO_FRAME_ANCESTORS` | | the origins that may frame the viewer (gosidian's), separated by spaces or commas; none by default |
| `GESTO_PUBLIC_URL` | | the address the browsers reach the plugin at: with it the manifest offers the app; it needs `GESTO_FRAME_ANCESTORS` |
| `GESTO_ALT_URLS` | | other addresses of it, for browsers that reach gosidian another way (at most 4) |
| `GESTO_APP_TITLE` | Gesto | the app's name in gosidian's windows |

Then register it in gosidian (`[[pipelines.plugins]]`, its token in a
secret), accept its manifest and expose it in the projects whose agents
write exercises (gosidian's `docs/plugins.md`).

## Building

```bash
# in gesto's repository: the CLI, the web package, the image gesto:<version>
tools/image-build.sh
# here
docker build --build-arg GESTO_IMAGE=gesto:0.1.0 --build-arg VERSION=0.1.2 -t gosidian-gesto:0.1.2 .
```

## Tests

`scripts/test.sh`: vet, gofmt and the tests with `-race`, on a stand-in for
the `gesto` command (`testdata/fake-gesto`).
