# Plugins

This directory holds community plugins and `_template`. First-party plugins are built from the Trinetra repository, not from here, and a plugin here cannot use a first-party id.

One directory per plugin, named after its manifest `id`. Start from `_template` (directories whose name starts with `_` are skipped by CI).

Each plugin directory holds:

- `plugin.json`: the manifest, with `binaries` left empty.
- `main.go` and tests.
- `files/`: optional downloadable files declared under `contributes.files`.
- `README.md`.

On merge to `main`, CI builds each new plugin version, hashes it and signs it as a draft. A maintainer co-signs it before it is published.
