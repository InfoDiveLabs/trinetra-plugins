# Plugin handbook

A plugin is a separate, signed program that extends Trinetra without touching the core. It runs as its own process under a sandbox, talks to the daemon over a local socket, and describes its UI as data that `trinetra-web` renders.

You write it in Go with the SDK (`github.com/InfoDiveLabs/trinetra/sdk`) and work on it with one tool, `trinetra-plugin`. You need Go and a checkout of this registry, nothing else.

## Quick start

```
go install github.com/InfoDiveLabs/trinetra/sdk/cmd/trinetra-plugin@latest
git clone https://github.com/<you>/trinetra-plugins && cd trinetra-plugins     # your fork
trinetra-plugin new diskwatch --publisher "Jane Doe" --maintainer janedoe
trinetra-plugin codeowners             # add the plugin to .github/CODEOWNERS
cd plugins/diskwatch
trinetra-plugin test                   # vet and unit tests against the fake host
sudo env "PATH=$PATH" trinetra-plugin run --watch     # live on a local daemon, in dev mode
trinetra-plugin check --base origin/main              # the plugin check the pull request runs
```

Then push and open a pull request.

## Pages

| Page | What it covers |
|---|---|
| [Authoring guide](authoring.md) | The walkthrough above in detail, the SDK calls, testing, the check, building and packaging. |
| [Manifest reference](manifest-reference.md) | Every `plugin.json` field, `meta.json`, and the rules that are enforced. |
| [Slots and widgets](slots-and-widgets.md) | Every slot a plugin can fill, every widget kind, limits and error cards. |
| [Permissions](permissions.md) | The permission vocabulary, consent flows, host log files, ping and resource limits, and the isolation tiers. |
| [Capabilities](capabilities.md) | Plugins that provide data and services to other plugins: contracts, bindings, install plans, limits and check rules. |
| [Publishing](publishing.md) | Getting a plugin into the verified catalog: pull request, CI, maintainer co-sign, index. |

The `trinetra-plugin` commands:

| Command | Does |
|---|---|
| `new <id>` | Writes `plugins/<id>/` from the built-in template. |
| `test` | `go vet` and `go test` in the plugin module. |
| `run [--watch]` | Builds the plugin and runs it on the local daemon with `trinetra plugin dev`. |
| `check` | The pull request check: module, manifest, lint, capabilities, ownership, imports, tests, build, version bump. |
| `fmt` | Rewrites the README's generated permissions block. |
| `bump` | Raises `version` in `plugin.json`. |
| `build`, `package` | Builds into `dist/<id>/` and writes an unsigned package. |
| `version` | Prints the CLI version and the `host_api` it speaks. |

Running plugins as an operator (installing, granting permissions, fleet push) is covered in the [Trinetra handbook](https://github.com/InfoDiveLabs/trinetra/blob/develop/docs/handbook/15-plugins.md).

## How it fits together

```
trinetra (daemon)  <--control socket, per-plugin token-->  plugin process
       |                                                       ^
       +-- core calls: RenderSlot, InvokeAction, ValidateConfig, OnEvent
trinetra-web renders the widgets the plugin returns; the browser never talks to the plugin.
```

- Plugin to core calls (`Plugin.*`) are limited by the permissions you approved when enabling the plugin.
- Core to plugin calls always have a deadline, so a hung plugin shows an error card in its own slot and nothing else.
- Install does not enable. Enabling shows the plugin's permissions and records your consent.
