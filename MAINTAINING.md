# Maintaining the registry

This guide is for registry maintainers: the people who review plugin pull requests, co-sign plugin versions and keep the catalog fresh. Authors should read [CONTRIBUTING.md](CONTRIBUTING.md) instead.

## How a version reaches users

```
PR ──> pr.yml (vet, test, build, hash; no secrets)
  └─ review + merge to main
        └─ publish.yml ──> draft release <id>-v<version>, plugin.json CI-signed
              └─ maintainer: trinetra-release cosign <id>-v<version>   (offline maintainer key)
                    └─ release.yml ──> packages, publishes, signs a new index
                          └─ hosts fetch index.json on their next refresh
```

Hosts only show a plugin as **verified** when its `plugin.json` carries both the CI signature and the maintainer signature, and the index that lists it verifies against the pointer key. CI alone can never publish a verified plugin.

## One-time setup

Repository settings, done once:

- Environment `registry`, deployments limited to the `main` branch, with two secrets:
  - `TRINETRA_CI_SIGNING_KEY`: the release CI key's seed (the same value as the Trinetra repo's `release` environment).
  - `TRINETRA_POINTER_SIGNING_KEY`: the release pointer key's seed (the same value as the Trinetra repo's `channels` environment).
- Branch protection on `main`: pull requests required, `pr` checks required.

Maintainer machine:

- `gh`, authenticated with write access to this repo.
- `trinetra-release` built from a Trinetra checkout you trust, at the commit the workflows pin (`TRINETRA_REF`):
  ```
  git -C ~/src/trinetra checkout <TRINETRA_REF>
  go install ./cmd/trinetra-release      # run inside ~/src/trinetra
  ```
- The passphrase-encrypted maintainer key. Pass it with `--key FILE` to `trinetra-release cosign`.

## Reviewing a plugin pull request

`pr.yml` proves the code builds, its tests pass and the manifest is valid. The review is about what CI cannot judge:

- **Permissions match the code.** Every permission in `plugin.json` has a one-line reason in the plugin README, and the code uses it. Ask for anything broader than the features need to be dropped.
- **Network use is declared.** No outbound connection without `net.outbound`, and the README says where data goes.
- **Failure behaviour.** Timeouts on every outbound call, sane handling of bad config and dead targets. A broken target must degrade the plugin, not the host.
- **No surprises in the code.** No obfuscation, no code fetched or executed at runtime, no writes outside the plugin's data directory, standard library and the plugin SDK only.
- **Identity.** A named publisher who will answer security reports. A new version of an existing plugin comes from the same publisher, or the change is explained.
- **Version bump.** A published version is immutable. Changes to an existing plugin need a new `version`.

## Publishing a version

1. Merge the pull request. `publish.yml` builds every plugin, signs each new version's `plugin.json` with the CI key and uploads a **draft** release `<id>-v<version>`. Versions that already have a release are left alone.
2. Co-sign it (`trinetra-release cosign` with no target lists every pending draft, here and in the Trinetra repo, and signs the ones you pick):
   ```
   trinetra-release cosign <id>-v<version> --key ~/path/to/maint.key
   ```
   `trinetra-release cosign` downloads the draft build and shows the id, version, publisher, permissions and every binary's sha256, verifies the CI signature, asks you to retype `<id>@<version>` and for the key's passphrase, and signs `plugin.json`. It then uploads `plugin.json.maint.sig` and starts `release.yml`; it refuses a release that is not a draft or already carries a maintainer signature. Check what is shown against the pull request you reviewed. If anything differs, stop: do not sign.
3. `release.yml` packages each architecture, refuses to continue unless both signatures verify against the release keys, publishes the release and signs a new `index.json` with the pointer key.
4. Check it: `gh release view index` shows a fresh `index.json`, and a host running a release build lists the version as verified with `trinetra plugin catalog`.

## First-party plugins

`uptime`, `slo` and `prometheus` are developed in the Trinetra repository (`plugins/<id>`), where they are tested against the daemon. To publish a new version, copy the directory here unchanged in a pull request, with the version bumped in `plugin.json`.

## Capabilities catalog

`capabilities/<name>@<major>/<minor>.json` holds each capability contract and `capabilities/<name>@<major>/meta.json` names its `default_provider`. `release.yml` and `resign.yml` build `capabilities.json` from them with the same serial as the index, sign it with the pointer key and publish `capabilities.json` and `capabilities.json.sig` on the `index` release beside `index.json`.

- A new catalog entry or a new minor needs maintainer review: it defines an interface other plugins will depend on.
- Minors are append-only. Never edit a published `<minor>.json`; add the next minor instead.
- The catalog source is read when `release.yml` or `resign.yml` runs. After merging a catalog change, run `gh workflow run resign.yml` to publish it.

## Revoking a version

Add an entry to `revoked.json` and merge it:

```json
[
  {"id": "uptime", "versions": ["0.1.0"], "reason": "leaks check URLs in logs; fixed in 0.1.1"}
]
```

An empty or missing `versions` revokes every version of that plugin. `publish.yml` runs on changes to `revoked.json`, but the index is only rebuilt by `release.yml` or `resign.yml`: run `gh workflow run resign.yml` to ship the revocation now. Hosts disable a revoked plugin on their next index refresh.

## Keeping the catalog fresh

The index expires 21 days after it is signed, and `resign.yml` re-signs it every Monday with a new serial. If the weekly run stops (for example Actions disabled, or the secret removed), hosts show a stale-catalog warning after expiry: installed plugins keep running, but new registry installs are refused. To re-sign by hand: `gh workflow run resign.yml`.

`resign.yml` needs an existing `index` release, so it fails until the first `release.yml` run has created one.

## Updating the Trinetra version the workflows use

All four workflows build `trinetra-registry` from the Trinetra repository at `TRINETRA_REF`, pinned to a commit or tag. Move it forward in one pull request that changes all four files, after checking that the new Trinetra version's `host_api` still serves the published plugins (`trinetra-registry check` runs in `pr.yml`). Pin release tags (currently `v0.7.0-beta.2`), not branches.

## Key rotation and compromise

The registry uses the Trinetra release keys, so it rotates with them: when the release keys rotate, update the two `registry` secrets to the new seeds at the same time as the Trinetra repo's environments, and re-sign live plugin versions with the new keys before a Trinetra release drops the old ones.

If a key may be compromised:

- **CI or pointer key:** rotate it with the release keys, replace the secret here, and run `resign.yml`. Either key alone cannot make a plugin verified, because packages also need the maintainer signature.
- **Maintainer key:** rotate it with the release keys, then revoke in `revoked.json` every version signed after the suspected compromise, and re-publish clean versions.

## Troubleshooting

- **`publish.yml` says the version already exists.** Releases are immutable: bump the version, or delete the draft release if it was never co-signed.
- **`release.yml` fails at the index step with a signature error.** The draft's `plugin.json.maint.sig` was made with a key the pinned Trinetra build does not trust, or `plugin.json` changed after the CI signature. Re-run `publish.yml` for a fresh draft and co-sign again.
- **Hosts still show the old catalog.** They refresh on their own schedule. `trinetra plugin catalog --refresh` on a host forces it.
