# Plugins

One directory per plugin, named after its manifest `id`. Each plugin is its own Go module (`module github.com/InfoDiveLabs/trinetra-plugins/plugins/<id>`) that requires the SDK at a tagged version. Scaffold a new one with `trinetra-plugin new <id>`; directories whose name starts with `_` are skipped by CI. The [plugin handbook](../docs/README.md) explains how to write, test and submit one.

Each plugin directory holds:

- `plugin.json`: the manifest, with `binaries` left empty.
- `go.mod`, `go.sum`: the plugin module.
- `meta.json`: origin (`first-party` or `community`), maintainers and security contact. Not shipped.
- `main.go` and tests.
- `files/`: optional downloadable files declared under `contributes.files`.
- `README.md`.

Before you give a plugin a page, check whether a row action, a column or a section on a core screen does the job; see [Hook into a core screen](../docs/authoring.md#hook-into-a-core-screen-before-adding-a-page). `containers` has no page: its buttons are on the Monitoring rows and its history is a section in the container drawer.

Test credentials are built at run time from two base64 pieces with `fakeToken("<prefix>") + fakeToken("<rest>")`, the recognisable prefix in the first, never written as one literal; CI runs `scripts/check-no-secret-literals.sh` over every file. See [Authoring](../docs/authoring.md#5-test-it).

The repository root holds `.go-version` (toolchain) and `.sdk-tool-version` (the `trinetra-plugin` version CI runs). On merge to `main`, CI builds each new plugin version, hashes it and signs it as a draft. A maintainer co-signs it before it is published.
