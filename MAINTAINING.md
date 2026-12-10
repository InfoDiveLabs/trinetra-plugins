# Maintaining the registry

This guide is for registry maintainers: the people who review plugin pull requests, co-sign plugin versions and keep the catalog fresh. Authors should read [CONTRIBUTING.md](CONTRIBUTING.md) instead.

## How a version reaches users

```
                 pull request merged to main
                           |
                           v
        release.yml: one reconcile run (on push to main, daily, or on dispatch)
          plan    read plugins/*/plugin.json; compare wanted versions with existing releases
          build   trinetra-plugin check: vet, test and build what the plan needs (no secrets)
          apply   CI-sign and upload drafts <id>-v<version>;
                  publish every co-signed draft; re-sign the index
                           |
        maintainer: trinetra-release cosign   (offline maintainer key, one prompt per draft)
                           |
        release.yml runs again: all co-signed drafts go live in that one run
                           |
        hosts fetch index.json on their next refresh
```

Hosts only show a plugin as **verified** when its `plugin.json` carries both the CI signature and the maintainer signature, and the index that lists it verifies against the pointer key. CI alone can never publish a verified plugin.

## One-time setup

Repository settings, done once:

- Environment `registry`, deployments limited to the `main` branch, with two secrets:
  - `TRINETRA_CI_SIGNING_KEY`: the release CI key's seed (the same value as the Trinetra repo's `release` environment).
  - `TRINETRA_POINTER_SIGNING_KEY`: the release pointer key's seed (the same value as the Trinetra repo's `channels` environment).
- Branch protection on `main`: pull requests required; the required status checks are exactly `plugins` and `scaffold`, with "Require branches to be up to date" on. Never add a `check (<id>)` leg: the set of legs changes with every pull request.
- CODEOWNERS enforcement on `main` ("Require review from Code Owners") is not on yet: with a single maintainer it would block every merge. Turn it on when a second maintainer joins, so each plugin's maintainers review its changes.
- Private vulnerability reporting on, so the `security_contact` URL in `meta.json` works.
- Recommended, in the Trinetra repository: a tag ruleset that restricts creating, moving and deleting `v*` tags to maintainers. The `apply` job builds its signing tool from the latest published Trinetra release, so this closes the gap at its source.

Maintainer machine:

- `gh`, authenticated with write access to this repo.
- `trinetra-release` built from a Trinetra checkout you trust, at the latest published Trinetra release tag (the one CI uses, see "Which Trinetra version the signing tool uses"):
  ```
  git -C ~/src/trinetra checkout <tag>
  go install ./cmd/trinetra-release      # run inside ~/src/trinetra
  ```
  The co-sign display described in step 3 of "Publishing a version" needs a `trinetra-release` built at or after the Trinetra release that contains it. An older build shows less: until you have one, download `build-info.json` from the draft and check it against the `trinetra-build:` trailer by hand (`sha256sum build-info.json`).
- The passphrase-encrypted maintainer key. Pass it with `--key FILE` to `trinetra-release cosign`.

## Reviewing a plugin pull request

`pr.yml` runs `list` → `check (<id>)` → `plugins`. `list` runs `trinetra-plugin check --changed --list --base <base>` to name the changed plugins (every plugin when a shared input such as `.go-version` or `.sdk-tool-version` changed). One `check (<id>)` job per name runs `trinetra-plugin check --base <base> <id>` (module, manifest, lint, capabilities, ownership including the placeholder maintainer, imports, tests, build and the version bump rule). `plugins` passes only when `list` passed and every leg passed, or there were no legs because nothing changed. `scaffold` checks that `.github/CODEOWNERS` is current, that the handbook in `docs/` still names every permission and that a freshly scaffolded plugin passes `check`. The review is about what CI cannot judge:

- **Permissions match the code.** Every permission in `plugin.json` has a one-line reason in the plugin README, and the code uses it. Ask for anything broader than the features need to be dropped.
- **Network use is declared.** No outbound connection without `net.outbound`, and the README says where data goes.
- **Failure behaviour.** Timeouts on every outbound call, sane handling of bad config and dead targets. A broken target must degrade the plugin, not the host.
- **No surprises in the code.** No obfuscation, no code fetched or executed at runtime, no writes outside the plugin's data directory, standard library and the plugin SDK only.
- **Identity.** A named publisher who will answer security reports. A new version of an existing plugin comes from the same publisher, or the change is explained.
- **Ownership.** `meta.json` and `.github/CODEOWNERS` are yours to approve (see [`meta.json` and the reserved publisher](#metajson-and-the-reserved-publisher)). A pull request that adds a maintainer or marks a plugin first-party needs a core maintainer.
- **Paths.** `check` catches a path literal that leaves the plugin directory, not a computed one (see [Limits of the check](#limits-of-the-check)).
- **Version bump.** A published version is immutable. Changes to an existing plugin need a new `version`.

## Publishing a version

One `release.yml` run does everything that is due. A run starts on every merge to `main`, once a day on a schedule, and on dispatch (co-signing dispatches one). A Trinetra release no longer starts a run; the next daily or dispatched run picks it up.

1. Merge the pull request that raises the version. The push to `main` starts `release.yml`. First-party and community plugins are the same here.
2. `release.yml` builds each plugin version that has no release yet, signs its `plugin.json` with the CI key and uploads a **draft** release `<id>-v<version>`. See "Draft states" for what it does with existing releases.
3. Run `trinetra-release cosign`. With no target it lists every pending draft, here and in the Trinetra repo. Pick `a` for all, or choose items. For each one it downloads the draft build and shows the id, version, publisher, permissions and every binary's sha256. It then shows the build-info that CI reports (unsigned): the SDK version, the Go version and the origin (first-party or community), plus the Trinetra tag and commit of the signing tool, not of the plugin source. It checks the release's `build-info.json` against the `trinetra-build:` trailer in the release notes and prints the result. It verifies the CI signature, asks `Co-sign <target>? [y/N]`, then asks for the key's passphrase and signs `plugin.json`. If `build-info.json` is missing or unreadable, its id or version differs from the draft, or the trailer is missing, appears more than once or does not match, a `y` is not enough: you must type `<id>@<version>`, and in passphrase-file mode (`TRINETRA_MAINT_PASSPHRASE_FILE` set) the co-sign is refused. Check what is shown against what you reviewed. The prompt shows no code: for a version you did not review yourself, read its merged diff first (see [What a code owner may approve](#what-a-code-owner-may-approve)). If anything differs, answer `n`: do not sign.
   - It uploads `plugin.json.maint.sig` for each confirmed item, then starts `release.yml` once, after the last item. It refuses a release that is not a draft or already carries a maintainer signature.
   - Ctrl-C abandons the current item and still starts the workflow, so signatures already uploaded are published.
   - A single target works too: `trinetra-release cosign <id>-v<version> --key ~/path/to/maint.key`.
4. That run packages each architecture of every co-signed draft, refuses any whose two signatures do not verify against the release keys, publishes the releases, and signs a new `index.json` and `capabilities.json` with the pointer key.
5. Check it: `gh release view index` shows a fresh `index.json`, and a host running a release build lists the version as verified with `trinetra plugin catalog`.

Every run is safe to repeat, cancel or run twice. If a run is lost or fails, start another. Never use "Re-run all jobs" or "Re-run failed jobs" on a `release` run. A re-run opens new `build` windows, and a runtime token that plugin code took in the first attempt's `test` jobs may still be valid then, so it could plant a build. `apply` therefore drafts only from a run's first attempt: on a re-run it skips unpacking and drafting and prints a notice to start a new run.

```
gh workflow run release.yml -R InfoDiveLabs/trinetra-plugins
```

To see what a run would do without writing anything, run it with `dry_run` set: `gh workflow run release.yml -R InfoDiveLabs/trinetra-plugins -f dry_run=true`. It runs `plan`, `build` and `test` and prints the plan in the job summary. It never reaches `apply`, so it needs no keys.

### What the run does

- `plan` has no signing keys. It reads every `plugins/*/plugin.json` in the pushed commit, lists all registry releases, and prints the draft plan and the sweep plan to the job summary. It also resolves the Trinetra release the signing tool comes from (see below).
- `build` has a read-only token and no environment. It runs no plugin code: `trinetra-plugin check --build-only --out` for each plugin the plan names, at the version in `.sdk-tool-version`, builds the binaries from a pristine copy and runs no tests, no vet and no embedded-manifest run. Each plugin is built in its own job and uploads one artifact.
- `test` starts after every `build` job has finished. It is the only job that runs plugin code: the full `trinetra-plugin check <id>`, with a read-only token, and it uploads nothing.
- `apply` takes a build only when its `build (<id>)` job succeeded, the artifact was created inside that job's run window, and `test (<id>)` succeeded and started after the build finished. If any `test` job did not succeed, it drafts nothing in that run. If a plugin's tests fail only on `main`, revert that plugin's change in a pull request so the other plugins draft again.
- `apply` runs in the `registry` environment. The drafts step holds the CI key, and the sweep step holds the pointer key. It still builds `trinetra-registry` (sign, package, index, catalog) from the latest co-signed Trinetra release, so the code that holds the keys keeps the provenance of a Trinetra release.
- The sweep re-signs the index when there are new packages, when the run did not come from the daily schedule (push or dispatch, so revocations and catalog changes ship at once), or when the current index is more than 6 days old. `FORCE_INDEX` is set to `1` on every non-scheduled run. The index lifetime stays 21 days.

### Draft states

For each wanted `<id>-v<version>`, the drafts step looks at the existing release:

| Existing release | Action |
|---|---|
| none | create a draft with `<id>-<version>-build.tgz` and `build-info.json` |
| draft, no maintainer signature, built from the same inputs | keep |
| draft, no maintainer signature, built from other inputs | replace its assets |
| draft with a maintainer signature | never touched here |
| published, same source digest | nothing to do |
| published, different source digest | error: "changed without a version bump" |
| published before digest schema 2 (no `trinetra-source-v2` trailer) | notice only |

An unsigned draft whose tag no longer matches any wanted plugin version is deleted. "Same inputs" means the same `build-info.json`: plugin id and version, origin, SDK version, Go version, source digest and the signing tool's Trinetra tag and commit.

## `meta.json` and the reserved publisher

Every plugin directory has a `meta.json`:

```json
{"origin": "first-party", "maintainers": ["Suraj-Tiwari"], "security_contact": "https://github.com/InfoDiveLabs/trinetra-plugins/security/advisories/new"}
```

- `origin` is `first-party` or `community`. `check` requires `origin: first-party` if and only if `publisher` in `plugin.json` is `InfoDiveLabs`. The publisher is inside the signed manifest and is what an operator sees at install, so the two marks cannot disagree. Nobody else may publish as `InfoDiveLabs`.
- `maintainers` are the GitHub logins that review changes to the plugin. `.github/CODEOWNERS` is generated from all `meta.json` files with `trinetra-plugin codeowners`, and `pr.yml` fails when it is stale.
- Core maintainers own `plugins/*/meta.json`, `capabilities/`, `.github/`, `scripts/`, `revoked.json`, `.go-version` and `.sdk-tool-version`, so nobody can make themselves an owner or mark a plugin first-party without them.
- `meta.json` is not packaged, not part of the source digest and not signed. It decides who reviews, nothing a host trusts. `build-info.json` records `origin`.

Everything else is the same for both origins: layout, commands, checks, build, draft, co-sign and publish. First-party plugins are developed here, by pull request, like any other.

## What a code owner may approve

- A plugin's maintainers (its CODEOWNERS line) may approve changes inside `plugins/<id>/`, except `meta.json`.
- `meta.json`, `capabilities/`, `.github/`, `scripts/`, `revoked.json`, `.go-version` and `.sdk-tool-version` need a core maintainer's approval.
- A CODEOWNERS line counts only for people with write access to the repository. Until an outside author has it, core maintainers review their changes.
- The co-sign is the core gate. The co-sign prompt shows the id, version, publisher, permissions and hashes, not code. Before co-signing a version you did not review, read its merged diff.

## Limits of the check

`check` refuses a string literal path that leaves the plugin directory (`..`, starting with `../` or containing `/../`) when it is passed straight to `os.Open`, `os.OpenFile`, `os.ReadFile`, `os.ReadDir`, `os.Stat`, `os.DirFS`, `os.Chdir`, `filepath.Join`, `filepath.Glob`, `filepath.Abs` or `filepath.WalkDir` (rule `outside-dir`). A path built at run time, or passed through a variable or another function, is not caught. Look for one in review, especially in tests that read fixtures.

## Moving `.go-version`

`.go-version` is the Go version every plugin is built with, and it is part of every plugin's source digest. A Go bump therefore changes every plugin, and each needs a new version. `go-latest.yml` reports weekly when `.go-version` is behind the newest stable Go.

A maintainer opens the pull request:

```
echo 1.27.6 > .go-version
# set the same go line in every plugins/*/go.mod
trinetra-plugin bump --all --base origin/main
trinetra-plugin check --changed --base origin/main
```

`bump --all` raises the version of every plugin whose source changed since the base. The merge produces one draft per plugin to co-sign.

## Moving `.sdk-tool-version`

`.sdk-tool-version` pins the `trinetra-plugin` version CI runs, which is the policy version: the lint rules that apply. It is one line, `vX.Y.Z`, and may never go down. A plugin's own `go.mod` decides which SDK it compiles against; the two may differ.

A pull request that changes `.sdk-tool-version` makes `check --changed` check every plugin, so the whole registry passes under the new rules before it merges. The same pull request documents any new permission in `docs/` (`pr.yml` runs `trinetra-plugin docs-check docs`). A new rule that old plugins fail arrives as a warning in one tool version and an error in the next.

## Which Trinetra version the signing tool uses

Plugins are checked and built without Trinetra. Only `apply` uses a Trinetra release, to build `trinetra-registry`. Nothing is pinned. At the start of each run, `plan` picks the highest Trinetra release that is published (not a draft), has a strict tag (`vX.Y.Z` or `vX.Y.Z-word.N`) and carries `manifest.json`, `manifest.ci.sig` and `manifest.maint.sig`. Betas count. `apply` uses that exact commit, so one run never mixes two Trinetra versions.

If a signed Trinetra release carries a tag that looks like a version but is not strict, the run fails with an error naming it: `release <tag> is signed but its tag is not in the form vX.Y.Z or vX.Y.Z-word.N; set TRINETRA_REF_OVERRIDE or fix the tag`.

Emergency pin: if a new Trinetra release breaks the registry scripts, set the repository variable `TRINETRA_REF_OVERRIDE` (Settings, Secrets and variables, Actions, Variables) to the last good tag. It must be a strict tag, or the run fails with `TRINETRA_REF_OVERRIDE is not a valid Trinetra tag`. Every run prints the warning `TRINETRA_REF_OVERRIDE is set to <tag>` while it is set. Clear it once the fix is released.

## Capabilities catalog

`capabilities/<name>@<major>/<minor>.json` holds each capability contract and `capabilities/<name>@<major>/meta.json` names its `default_provider`. `release.yml` builds `capabilities.json` from them with the same serial as the index, signs it with the pointer key and publishes `capabilities.json` and `capabilities.json.sig` on the `index` release beside `index.json`.

- A new catalog entry or a new minor needs maintainer review: it defines an interface other plugins will depend on. `check` compares every provider's contract with the catalog.
- Minors are append-only. Never edit a published `<minor>.json`; add the next minor instead.
- The catalog source is read when `release.yml` runs. A merge to `main` starts it, and the sweep re-signs the index on every push, so a catalog change ships with the merge.

## Revoking a version

Add an entry to `revoked.json` and merge it:

```json
[
  {"id": "uptime", "versions": ["0.1.0"], "reason": "leaks check URLs in logs; fixed in 0.1.1"}
]
```

An empty or missing `versions` revokes every version of that plugin. The merge starts `release.yml`, which re-signs the index because the run came from a push. To ship it again by hand, run `gh workflow run release.yml -R InfoDiveLabs/trinetra-plugins`. Hosts disable a revoked plugin on their next index refresh.

## Keeping the catalog fresh

The index expires 21 days after it is signed. `release.yml` runs daily and re-signs the index when it is more than 6 days old, with a new serial. If the daily run stops, hosts show a stale-catalog warning after expiry: installed plugins keep running, but new registry installs are refused. To re-sign by hand: `gh workflow run release.yml -R InfoDiveLabs/trinetra-plugins`.

GitHub disables scheduled workflows on a public repository after 60 days without repository activity. The registry sees commits less often now, so check the Actions tab now and then. If the schedule was disabled, re-enable it and run the workflow by hand.

The first run that publishes something on a new registry finds no `index` release and bootstraps one.

## Key rotation and compromise

The registry uses the Trinetra release keys, so it rotates with them: when the release keys rotate, update the two `registry` secrets to the new seeds at the same time as the Trinetra repo's environments, and re-sign live plugin versions with the new keys before a Trinetra release drops the old ones.

If a key may be compromised:

- **CI or pointer key:** rotate it with the release keys, replace the secret here, and run `release.yml`. Either key alone cannot make a plugin verified, because packages also need the maintainer signature.
- **Maintainer key:** rotate it with the release keys, then revoke in `revoked.json` every version signed after the suspected compromise, and re-publish clean versions.

## Troubleshooting

Messages appear as annotations on the run and in the `apply` job log.

- **`<id> <version> is published with different source; run trinetra-plugin bump plugins/<id>`** (a plugin "changed without a version bump"). The plugin's shipped files, its `go.mod` or `go.sum`, or `.go-version` changed, but the version did not. A published version is immutable, so it is never rebuilt. Run the command shown in a pull request and merge it. `check --base` in `pr.yml` should have caught this earlier. The rest of the run still happens.
- **`<tag>: not published: <reason>. If the draft was rebuilt after signing: trinetra-release cosign <tag> --force-resign`** (signature does not verify after a rebuild). The draft was replaced after you signed it, so the uploaded `plugin.json.maint.sig` no longer matches. The sweep skips that draft and publishes the rest. Run the command shown and confirm again. The reason is one of "download failed", "the build or the maintainer signature is missing", "the build archive is not a plain set of files", "the manifest id or version does not match the tag", "packaging <arch> failed", "the packages do not verify", "uploading the packages failed" or "publishing the draft failed". For "uploading the packages failed" and "publishing the draft failed", just run `release.yml` again.
- **`<tag>: published but its packages do not verify; delete this release`** (or `published but a package manifest does not match the tag`). A published plugin release is not valid, for example one made by hand. It is reported on every run and never indexed. Delete the release with `gh release delete <tag>`. The next run builds a fresh draft if the version is still wanted.
- **`<tag>: published but not staged for the index; the next run will index it`.** The run published the release but could not hand its packages to the index step. Run `release.yml` again.
- **`cannot download the current index; leaving it in place. re-upload the previous index.json and index.json.sig to release index, or delete release index so the next run bootstraps`.** The sweep refuses to replace an index it cannot read. Follow the message.
- **`release <tag> is signed but its tag is not in the form vX.Y.Z or vX.Y.Z-word.N`.** See "Which Trinetra version the signing tool uses": fix the tag or set `TRINETRA_REF_OVERRIDE`.
- **`TRINETRA_REF_OVERRIDE is not a valid Trinetra tag`.** The variable is not a strict tag. Fix or clear it.
- **A co-signed draft did not go live.** Start a run: `gh workflow run release.yml -R InfoDiveLabs/trinetra-plugins`. One run publishes every co-signed draft. If `trinetra-release cosign` could not start the workflow, it prints this command.
- **Hosts still show the old catalog.** They refresh on their own schedule. `trinetra plugin catalog --refresh` on a host forces it.
