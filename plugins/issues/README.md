# Issue drafts

Drafts a pre-filled GitHub issue for an error in Trinetra's error journal, or for an alert. Needs Trinetra 0.8.0-beta.3 or later (`host_api ^1.5`).

The plugin has no page of its own. It adds two buttons, for admins only, and builds the draft for the one row you click:

- **Draft bug report**, on each row of the **Errors** page. The result has up to three links:
  - **Draft Trinetra bug**: a redacted bug report for `InfoDiveLabs/trinetra`.
  - **Draft in owner/repo**: a full report for your own repository, when `own_repo` is set.
  - **Search existing**: Trinetra's issues searched for the error's `err_id`, so you can add to a report that is already open.
- **Draft issue**, on each alert. It needs `own_repo`: the result is one link that drafts the alert in your repository. Without `own_repo`, it says so and links to this plugin's settings. Alerts never get a Trinetra bug draft.

The Errors page runs the plugin on the master, with the error's origin hosts passed along, so those host names are redacted in the Trinetra draft.

Nothing is sent by Trinetra. Each link opens GitHub's new-issue form in your browser with the title, body and labels filled in; you read it and submit it there, signed in as yourself. The plugin makes no network connection and stores no token. Drafts are built when you click and are not kept.

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `own_repo` | empty | `owner/repo` on GitHub for your own issues. Empty: Trinetra bug drafts only, and the alert button points to this setting. |
| `labels_trinetra` | `bug,from-trinetra` | Labels suggested on a Trinetra bug draft. GitHub applies them only if you may label issues there. |
| `labels_own` | empty | Labels added to drafts for your own repository. |

For example:

```
own_repo:        acme/infra
labels_trinetra: bug,from-trinetra
labels_own:      ops,trinetra
```

`own_repo` takes `owner/repo` only, for example `acme/infra`. A full URL, a trailing slash or anything else is refused and the old value is kept. It cannot name any `InfoDiveLabs` repository: those are public and only get the redacted draft. Labels: up to 10, separated by commas; letters, digits, spaces and `. _ : / -` only.

## What a Trinetra bug draft contains

The body starts with `Redacted by the Trinetra issues plugin. Check before submitting.` and a link to search for an existing report. Then:

- Trinetra version and the OS/architecture of the master, worded "Reported from the master".
- The component, `err_id`, count, and first and last seen times (UTC). For a plugin, its id and version.
- The message.
- The stack, rebuilt from Trinetra's own frames only: functions under `github.com/InfoDiveLabs/trinetra/` or `github.com/InfoDiveLabs/trinetra-plugins/`, with the file path from `internal/`, `sdk/`, `cmd/` or `plugins/` on, and the line number. No other stack text is copied.
- Fields of the newest occurrence. Values are shown only for `kind`, `verb`, `exit_code`, `signal`, `elapsed_ms`, `timeout_ms`, `restarts`, `plugin_version` and `call`, and only when they are short and plain; every other field is listed by key with `[removed]`.

Everything is redacted before it goes into the link:

| Removed | Replaced with |
|---|---|
| Host and node names, including the short form of a dotted name | `host-1`, `host-2`, … |
| Container, project, unit and image names the error names | `name-1`, `name-2`, … |
| IPv4 and IPv6 addresses | `[ip]` |
| MAC addresses | `[mac]` |
| User names (`user=`, `sudo:`, `uid=(…)` and the like) | `[user]` |
| Email addresses | `[email]` |
| Passwords, tokens, keys, webhook secrets, long hex or base64 runs | `[token]` |
| URL hosts other than `github.com` | `[host]` |
| Image references other than `ghcr.io/infodivelabs/*` | `[image]` |
| Field values outside the list above | `[removed]` |
| Home paths (`/home/<user>`, `/Users/<user>`, `/root`) | `~/` |

Names Trinetra knows (the error's hosts, this node and the names in its fields) are always replaced, even when they are short or common words.

Redaction is best effort. It cannot know every name on your host: read the whole draft before you submit it, and edit out anything you would not publish.

The draft for your own repository is not redacted: it has the host names, the full stack and every field as Trinetra recorded them, except that a run of 32 or more hex characters, such as a container ID, is shortened to its first 12 followed by `…`. An alert draft has the key, severity, kind, source, time, acknowledgement, where it was delivered and the host.

## Limits

- Every link is under 8,000 bytes. A long draft is cut stack first, then fields (largest first), then the message, and says `(truncated)` where it cut. Read the full record on the host with `sudo trinetra errors show <err_id>`.
- The journal and alert reads must finish within the action's time budget; otherwise the result says the error or alert could not be read in time.
- An error or alert that is no longer in the journal or the last 30 days of alert history gets a plain message and no links. An alert older than that, or beyond the 1,000 newest records the host returns, reads the same. A journal or alert read that fails says so and gives the reason; it is never reported as gone.
- If Trinetra refuses one link, only that link is dropped, and the result says which one is not available and how to read the error on the host.

## What it cannot do

- File an issue automatically. You always submit it yourself on GitHub.
- Read command output or the tail of a crashed plugin's output. Trinetra does not give them to plugins; read them on the host with `sudo trinetra errors show <err_id>`.
- Draft a Trinetra bug from an alert. Alerts only get a draft for your own repository.

## Permissions

<!-- trinetra:permissions -->
- `errors.read` (medium): Reads the stack and details of the one error you pick to fill an issue draft.
- `alerts.read` (low): Reads the one alert you pick, from the active and recent alerts, to fill an issue draft for your own repository.
<!-- /trinetra:permissions -->
