# Publishing to the registry

Once your plugin works locally (see the [authoring guide](authoring.md)), you offer it to every Trinetra user by adding it to this registry. Plugins in the registry show up as **verified** in `trinetra plugin catalog` and the Integrations page.

First-party plugins (publisher `InfoDiveLabs`) and community plugins take the same path: a pull request here, the same checks, the same review and the same signatures.

You do not have to publish. Anyone can hand out a package built with `trinetra-plugin package`, but hosts then treat it as **unverified** and show operators a risk warning (see [Verified and unverified](https://github.com/InfoDiveLabs/trinetra/blob/develop/docs/handbook/15-plugins.md#verified-and-unverified) in the Trinetra handbook).

## The flow

1. **Prepare.** In a fork of the registry, create the plugin with `trinetra-plugin new <id> --maintainer <github-login>`, which also regenerates `.github/CODEOWNERS`, and implement it. If you change `maintainers` in `meta.json` later, run `trinetra-plugin codeowners` from the registry root. Keep to the [checklist](../CONTRIBUTING.md#checklist).
2. **Check.** Run `trinetra-plugin check --base origin/main` in the plugin directory. It is the plugin check the pull request runs.
3. **Open a pull request.** CI (`pr.yml`) lists the changed plugins with `trinetra-plugin check --changed --list --base <base>` and runs `trinetra-plugin check --base <base> <id>` for each in its own job, at the version pinned in `.sdk-tool-version`. `check` fails while `meta.json` holds the placeholder maintainer login. CI also checks that `.github/CODEOWNERS` is current (`codeowners --check`) and runs the handbook check. Pull request builds have no secrets.
4. **Review.** The plugin's maintainers review the change (for a new plugin, a core maintainer). A CODEOWNERS line counts only for people with write access to this repository; until you have it, core maintainers review your changes. Expect questions about anything broader than your features need, undeclared network use, missing timeouts and unclear publisher identity.
5. **Merge.** On merge to `main`, the registry's `release.yml` builds each new plugin version, writes the binary hashes into `plugin.json`, signs it with the CI key and prepares a draft release `<id>-v<version>`. Nothing is public yet.
6. **Maintainer co-signature.** A core maintainer checks the draft's id, version, publisher, permissions and hashes against what was reviewed, reads the merged diff if someone else reviewed it, and signs it with the offline maintainer key. You do nothing in this step, and it can take a while, since it is a deliberate human action.
7. **Index.** `release.yml` then packages each platform, refuses anything whose two signatures do not verify against the Trinetra release keys, publishes the release and signs a new catalog index. Hosts pick it up on their next refresh (about daily), or at once with `trinetra plugin catalog --refresh`.

Nothing reaches the verified catalog without a maintainer signature.

## Updating and withdrawing

- **New version:** change the code, run `trinetra-plugin bump` and `trinetra-plugin check --base origin/main`, and open another pull request. A published version is immutable. If the new version asks for more permissions, operators have to consent again before it takes effect, so explain why in the pull request and the README.
- **Withdrawing a bad version:** maintainers revoke it in `revoked.json`. Hosts stop a revoked plugin on their next catalog refresh. Report a problem with your own plugin to the maintainers promptly.

## Capabilities

A plugin that provides a capability ships its contract in `contracts/`. `check` compares it with the catalog in `capabilities/`: an existing contract must equal the catalog entry, a new minor only adds to the previous one, and a mandatory requirement needs a verified default provider. A new capability is added to `capabilities/` in the same pull request and reviewed like a new plugin. See [Proposing a capability](capabilities.md#proposing-a-capability).

See also: the [manifest reference](manifest-reference.md) for every `plugin.json` rule and [permissions](permissions.md) for what each permission grants.
