# Trinetra plugin registry

This repository is the public registry of Trinetra plugins. Every plugin listed here is built, signed and indexed by CI. Trinetra hosts fetch only the signed index and the packages it points to.

## Trust model

Plugins are signed with the same keys as Trinetra releases, so there is no separate registry key to manage.

- `plugin.json` is the plugin's code identity: it pins the sha256 of every per-platform binary. It carries two signatures, and hosts require both:
  - `plugin.json.ci.sig`, made by CI with the release CI key (`TRINETRA_CI_SIGNING_KEY`);
  - `plugin.json.maint.sig`, made by a maintainer on their own machine with the release maintainer key (`trinetra-release cosign <id>-v<version>`).
- `index.json` (the catalog: versions, package URLs pinned by sha256 and size, revocations) is signed by CI with the release pointer key (`TRINETRA_POINTER_SIGNING_KEY`), like the release channel pointer. That lets the re-sign run unattended. The pointer key alone cannot add code: every listed package still needs the maintainer signature.
- Each signature has its own domain prefix, so a plugin signature can never stand in for a release or channel signature, or the reverse.
- The public keys are the release keys compiled into every Trinetra build (`internal/update/keys.go`).
- The index carries a serial and an expiry. Hosts refuse a lower serial, refuse an index valid for more than 30 days, and treat an expired index as stale: installed plugins keep running, new registry installs are refused until a fresh index is fetched.
- Revocations live in `revoked.json` and ship inside the signed index. Hosts disable a revoked plugin on the next refresh.

## Layout

```
plugins/<id>/            one Go module per plugin: plugin.json, meta.json, go.mod, code, tests, optional files/
capabilities/            the capability contracts catalog
docs/                    the plugin handbook
revoked.json             list of revoked plugin versions
.go-version              the Go version every plugin is built with
.sdk-tool-version        the trinetra-plugin version CI runs
scripts/                 release and CI helpers; plugin work uses trinetra-plugin
.github/                 CODEOWNERS (generated), pr.yml, release.yml, go-latest.yml
```

Packages are release assets named `<id>-v<version>`. The index is the `index` release (`index.json` and `index.json.sig`).

## Installing plugins

On a Trinetra host:

```
trinetra plugin catalog            # what the registry offers, verified or not
sudo trinetra plugin install uptime
```

Or use **Integrations** in the web UI. The [Trinetra handbook](https://github.com/InfoDiveLabs/trinetra/blob/develop/docs/handbook/15-plugins.md) covers permissions, settings and fleet push for operators.

## Writing a plugin

The [plugin handbook](docs/README.md) is for plugin authors: the [authoring guide](docs/authoring.md), the manifest reference, slots and widgets, permissions, capabilities and publishing. You need Go and a fork of this repository, nothing else.

## Submitting a plugin

First-party and community plugins take the same steps.

1. Run `trinetra-plugin new <id>` to scaffold `plugins/<id>` and implement it. Read [CONTRIBUTING.md](CONTRIBUTING.md) first.
2. Open a pull request. CI runs `trinetra-plugin check --changed --base <base>`: module and manifest rules, lint, capabilities, ownership, imports, `go vet`, `go test`, a build for linux on amd64, arm64 and arm, and the version bump rule. PR builds have no secrets.
3. The plugin's maintainers (for a new plugin, a core maintainer) review the code and the requested permissions.
4. On merge to `main`, `release.yml` builds every new plugin version, writes the binary hashes into the manifest, signs it with the CI key and uploads the build to a draft release `<id>-v<version>`.
5. A maintainer runs `trinetra-release cosign <id>-v<version> --key FILE` (or `trinetra-release cosign --key FILE` to pick from the pending drafts). It shows the id, version, publisher, permissions and binary hashes, asks `Co-sign <id>@<version>? [y/N]`, signs with the maintainer key and starts `release.yml`.
6. That `release.yml` run packages each platform, refuses anything whose two signatures do not verify against the release keys, publishes the release and signs a new index with the pointer key.

Nothing reaches the verified catalog without a maintainer signature.

## Re-signing

The index expires after 21 days. `release.yml` re-signs the index on every push or dispatch, and the daily run does so when the index is more than 6 days old, issuing the same content with a new serial and expiry, so hosts never see an expired catalog while the registry is healthy. If it stops running, hosts show a stale catalog warning after the expiry.

## Key rotation

The keys are the release keys, so they rotate with Trinetra's release key rotation (see the release handbook): each build trusts a current and a next key per role. Plugins signed with the old key keep verifying until a Trinetra release drops it; re-sign live plugin versions with the new keys before that release ships.

If a key is compromised, rotate it with the release keys and revoke affected plugin versions in `revoked.json`.

## Maintainers

[MAINTAINING.md](MAINTAINING.md) covers review, co-signing, revocation, the re-sign and key rotation.

## License

Apache-2.0, see [LICENSE](LICENSE). Each plugin is contributed under the same license.
