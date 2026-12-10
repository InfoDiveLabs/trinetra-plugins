# Contributing a plugin

First-party plugins (publisher `InfoDiveLabs`) and community plugins follow the same steps here: the same commands, checks, review and signatures. The only difference is `origin` in `meta.json`, and the `InfoDiveLabs` publisher is reserved for first-party plugins.

The [plugin handbook](docs/README.md) explains every step. Start with the [authoring guide](docs/authoring.md). In short:

```
go install github.com/InfoDiveLabs/trinetra/sdk/cmd/trinetra-plugin@latest
trinetra-plugin new <id> --publisher "Your Name" --maintainer <github-login>
cd plugins/<id>
trinetra-plugin test
trinetra-plugin check --base origin/main
```

## Checklist

Manifest (`plugin.json`, see the [manifest reference](docs/manifest-reference.md)):

- [ ] `id` matches the directory name: 2-32 characters, lowercase letters, digits and `-`, starting with a letter.
- [ ] `name`, `publisher`, `description` (1 to 160 characters), an SPDX `license` and a `homepage` that links to the plugin source.
- [ ] `version` is semver (`1.2.3`). A published version is immutable: change it with `trinetra-plugin bump`.
- [ ] `host_api` is the range you built against, for example `^1.0`.
- [ ] `permissions` lists only what the plugin uses, each with a one-sentence `permission_reasons` entry.
- [ ] `binaries` is `[]` in source; the build fills it in.
- [ ] `config_schema` describes every setting with a title and a description. Secrets use `"format": "secret"`.
- [ ] `contributes` declares every slot, action and downloadable file. An action carries its own `min_role` and `permission`.

Ownership:

- [ ] `meta.json` names you (a GitHub login) in `maintainers`, and a `security_contact`. `check` fails while it holds the placeholder login.
- [ ] `.github/CODEOWNERS` is current. `new --maintainer <login>` regenerates it; after you edit `meta.json`, run `trinetra-plugin codeowners`.

Code:

- [ ] Go standard library and the SDK only. Tests use the SDK's fake host (`pluginsdktest`).
- [ ] The plugin never blocks the host: every outbound call has a timeout, and the plugin keeps working when its target is down.
- [ ] No data leaves the machine unless the plugin declares `net.outbound`, and the README says where it goes.

Pull request:

- [ ] A short README in the plugin directory: what it does, why it needs each permission (the generated block, written by `trinetra-plugin fmt`), and a configuration reference.
- [ ] No binaries, `dist/`, generated files or vendored dependencies are committed.
- [ ] `trinetra-plugin check --base origin/main` passes.

## Review criteria

- Manifest honesty: permissions, config and slots match the code. Requests broader than the features need are sent back.
- Failure behavior: bad config, unreachable targets and slow responses degrade the plugin, not the host.
- Size and scope: one plugin does one job.
- Maintenance: a named publisher and maintainer who will answer security reports.
