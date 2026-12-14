# gosidian-plugins

Plugins for the pipelines of [gosidian](https://github.com/daniele-chiappa/gosidian):
MCP servers whose nodes a pipeline uses as `<plugin>.<node>`, or whose
sources the owner binds to a project's IN folder. Each folder
is one plugin with its own image. The contract (the manifest, how a node
is called, the files it gives back) is gosidian's
[`docs/plugins.md`](https://github.com/daniele-chiappa/gosidian/blob/main/docs/plugins.md).

| Plugin | What it does | Image |
|---|---|---|
| [chat](chat/) | no nodes: the bots of gosidian's notes `type: chat` (gosidian 2.91), a chat on the documents of a project as a widget for any page and a page of its own, answered by a pipeline; the tools `chat_configure` and `chat_remove`, which gosidian calls | `ghcr.io/daniele-chiappa/gosidian-chat` (amd64) |
| [claude](claude/) | `<agent>.run`: [Claude Code](https://code.claude.com) headless on a task and its files, answering with text or JSON (a JSON Schema's structured output), the model and effort chosen by the node; `version`, `update` and `usage`: the version in use and the newest, an update installed aside and probed before it is put in use, the subscription's session and week left. Claude Code is not in the image: the plugin installs it from npm into its volume | `ghcr.io/daniele-chiappa/gosidian-claude` (amd64) |
| [database](database/) | `<archive>.upsert`, `search`, `get`, `list`, `update`, `delete`, `collections`, `drop`, `copy`, `query`: chunks and their embeddings in PostgreSQL with pgvector, Qdrant or SQLite with sqlite-vec, the embeddings from a preset (Ollama, llama.cpp, OpenRouter…); nodes for the pipelines, tools for the agents (gosidian 2.86) and graphs of its chunks for the graph views (2.87); one container per archive | `ghcr.io/daniele-chiappa/gosidian-database` (amd64) |
| [docling](docling/) | `docling.convert`: PDF, DOCX, XLSX, PPTX, HTML, images and the older office formats to markdown, the pictures as files | `ghcr.io/daniele-chiappa/gosidian-docling` (amd64) |
| [docling-rs](docling-rs/) | `docling-rs.convert`: the same node as docling's with another engine, [docling.rs](https://github.com/docling-project/docling.rs), the Rust port of docling: documents (PDF, DOCX, DOC, XLSX, PPTX, RTF, OpenDocument, HTML, images) to markdown with their pictures as files, in an image a quarter the size, without torch or LibreOffice; a second converter to choose in a pipeline | `ghcr.io/daniele-chiappa/gosidian-docling-rs` (amd64) |
| [exec](exec/) | `<executor>.run`: a script or a command, with `command-run/1`, in the plugin's sandbox (git, Node, Go, Python, a C compiler; a user per slot, a folder thrown away, limits) or on a host of its preset over SSH, on the files a pipeline hands it and a repository of the preset at a ref: the exit code, the end of the output and the files it wrote; the gate of a team of agents, and the operations on a server | `ghcr.io/daniele-chiappa/gosidian-exec` (amd64) |
| [gesto](gesto/) | no nodes: [Gesto](https://github.com/daniele-chiappa/gesto)'s exercises for the agents, `catalog`, `validate`, `render`, `preview` and `exercise` (an exercise written as a block of YAML in a note: poses, phases, contacts, equipment; its report, a PNG of its moments on a body whose muscles show their effort, rendered without a GPU), and its 3D viewer and editor as the app for the notes `type: gesto` (gosidian 2.188) | `ghcr.io/daniele-chiappa/gosidian-gesto` (amd64) |
| [images](images/) | `images.convert`, and the tool `images_convert` for the agents (gosidian 2.89): images converted without loss, a PNG optimized with oxipng (the default) or WebP, TIFF to PNG, scaled down on request with libvips | `ghcr.io/daniele-chiappa/gosidian-images` (amd64) |
| [notify](notify/) | `<plugin>.send`: notifications to the people, groups and rooms of the preset (a Telegram chat or a topic of a group, an ntfy topic, an email address), never to an address a node gives; plain text, cut; quiet hours with one digest, a key grouped in a window, caps an hour; `ask`: a choice of 2 to 4 answered with Telegram's buttons (only the people allowed) or on the plugin's reply page (a token of the person's own, POST only), the first answer POSTed to the run's `resume_url` for a `wait.call`; `cancel` | `ghcr.io/daniele-chiappa/gosidian-notify` (amd64) |
| [ocr](ocr/) | `ocr.convert`: scans and hard PDFs (PDF, PNG, JPG, TIFF, WEBP) to markdown with an OCR vision model, MinerU2.5, served apart (llama.cpp's llama-server or vLLM on a GPU), the pictures as files; `ocr.inspect`: a PDF's pages without text, and whether the model's server answers, for a pipeline to choose between it and docling | `ghcr.io/daniele-chiappa/gosidian-ocr` (amd64) |
| [pi](pi/) | `<agent>.run`: a pi agent (pi.dev) on a task and its files, in several turns with tools, answering with text or JSON; one container per agent and preset (a local GPU, OpenRouter…) | `ghcr.io/daniele-chiappa/gosidian-pi` (amd64) |
| [preview](preview/) | `<plugin>.publish`: the static build of a branch (a zip, as exec makes it) served at an address no one guesses, until it expires, each page in an opaque origin of its own (a CSP sandbox), the zip checked (no links, no paths out, no bombs, only the preset's types); `check`: the preview in a browser of a Playwright server, steps a person takes, the console's errors, the failed requests and screenshots; `unpublish`, `list`, of the call's project | `ghcr.io/daniele-chiappa/gosidian-preview` (amd64) |
| [storage](storage/) | no nodes: sources for the IN folders (gosidian 2.82), a WebDAV folder (Nextcloud), an S3 bucket, a Google Drive folder or a local one, read with rclone | `ghcr.io/daniele-chiappa/gosidian-storage` (amd64, arm64) |
| [zepp](zepp/) | `zepp.sync`, `zepp.day`, `zepp.read`: the health and training data of a Zepp or Amazfit watch (sleep, readiness, resting heart rate, HRV, stress, steps, workouts, food) in a library of [ZeppBridge](https://github.com/lingcang728/ZeppBridge), synced from Zepp's cloud with the account's App Token; its reads as tools of the agents, a day's note for a diary, and an app for the notes `type: zepp` | `ghcr.io/daniele-chiappa/gosidian-zepp` (amd64) |

## Using a plugin

1. Run its container beside gosidian, on a network gosidian reaches.
2. Register it in gosidian's `config.toml` and keep its token in a
   sealed secret:

   ```toml
   [[pipelines.plugins]]
   name = "docling"
   url = "http://gosidian-docling:8000/mcp"
   token_secret = "docling-token"
   ```

   ```bash
   openssl rand -hex 32 | docker exec -i gosidian gosidian secret set docling-token
   ```

   The same token goes to the plugin as `GOSIDIAN_PLUGIN_TOKEN`.
3. Read and accept its manifest:

   ```bash
   docker exec gosidian gosidian plugin show docling
   docker exec gosidian gosidian plugin accept docling <sha>
   ```

## Releases

Each plugin has its own versions and its own `CHANGELOG.md`. A tag
`<plugin>/vX.Y.Z` builds that plugin's image, tries it, pushes it to GHCR
as `:X.Y.Z` and `:latest`, and makes a release whose notes are the
version's section of the changelog.

## Licenses and security

The code is MIT ([LICENSE](LICENSE)). The images hold the works of others
under their own licenses: each plugin's `THIRD_PARTY_NOTICES.md` says
which, and the image carries the texts under `/licenses`.

A security issue goes to a private advisory, not an issue: see
[SECURITY.md](SECURITY.md).
