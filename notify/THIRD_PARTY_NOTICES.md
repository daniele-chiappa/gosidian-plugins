# Third-party notices: gosidian-notify

gosidian-notify is MIT-licensed (the `LICENSE` at the root of this
repository). Its image holds one binary, compiled from this folder with
the Go modules it links, and an Alpine Linux base.

## In the binary

- **Go**, its standard library (HTTP, TLS, SMTP's MIME and encodings):
  BSD-3-Clause.
- **[mcp-go](https://github.com/mark3labs/mcp-go)**: MIT; and the few
  modules it brings (`google/uuid`: BSD-3-Clause; `spf13/cast`: MIT;
  `yosida95/uritemplate`: BSD-3-Clause; the JSON Schema libraries
  `google/jsonschema-go`: MIT, `santhosh-tekuri/jsonschema`: Apache-2.0).
- **[go.yaml.in/yaml/v3](https://github.com/yaml/go-yaml)**, the preset's
  YAML: MIT and Apache-2.0 (its `LICENSE` and `NOTICE` say which parts).
- **[golang.org/x/text](https://pkg.go.dev/golang.org/x/text)**, Unicode
  normalization: BSD-3-Clause (and its `PATENTS` grant).

The image carries the license file of each module, as the build found it,
under `/licenses/go-modules/<module path>/`, and
`/licenses/go-modules/INDEX` lists them with their versions.
`scripts/licenses.sh` makes them at each build, and stops the build if a
module has no license file. The Telegram Bot API, ntfy and SMTP are spoken
by the plugin's own code: no SDK of theirs is in the image.

## The base

The Alpine base: musl (MIT), busybox (GPL-2.0-only), apk-tools
(GPL-2.0-only), OpenSSL (Apache-2.0), the CA certificates (MPL-2.0 and
MIT), zlib (Zlib), at the versions `/licenses/PROGRAMS` names; their
sources are in Alpine's [aports](https://gitlab.alpinelinux.org/alpine/aports).

## What it sends

The messages are the texts a pipeline hands the plugin, sent on behalf of
whoever runs the pipeline, to the people and rooms of its preset.
