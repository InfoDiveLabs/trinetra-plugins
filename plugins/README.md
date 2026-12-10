# Plugins

One directory per plugin, named after its manifest `id`. Each plugin is its own Go module (`module github.com/InfoDiveLabs/trinetra-plugins/plugins/<id>`) that requires the SDK at a tagged version. Scaffold a new one with `trinetra-plugin new <id>`; directories whose name starts with `_` are skipped by CI. The [plugin handbook](../docs/README.md) explains how to write, test and submit one.

Each plugin directory holds:

- `plugin.json`: the manifest, with `binaries` left empty.
- `go.mod`, `go.sum`: the plugin module.
- `meta.json`: origin (`first-party` or `community`), maintainers and security contact. Not shipped.
- `main.go` and tests.
- `files/`: optional downloadable files declared under `contributes.files`.
- `README.md`.

The repository root holds `.go-version` (toolchain) and `.sdk-tool-version` (the `trinetra-plugin` version CI runs). On merge to `main`, CI builds each new plugin version, hashes it and signs it as a draft. A maintainer co-signs it before it is published.
