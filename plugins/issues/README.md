# Issue drafts

Opens a pre-filled GitHub issue for an error in Trinetra's error journal, or for an alert. Needs Trinetra 0.8.0-beta.2 or later (`host_api ^1.4`).

The **Issue drafts** page (admins only) lists the newest error groups. Each row has up to three buttons:

- **Draft Trinetra bug**: a redacted bug report for `InfoDiveLabs/trinetra`.
- **Draft issue in owner/repo**: a full report for your own repository, when `own_repo` is set.
- **Search existing**: Trinetra's issues searched for the error's `err_id`, so you can add to a report that is already open.

When `own_repo` is set, the page also lists active alerts and those of the last 24 hours, each with a draft for your repository. Alerts never get a Trinetra bug draft.

Nothing is sent by Trinetra. Each button opens GitHub's new-issue form in your browser with the title, body and labels filled in; you read it and submit it there, signed in as yourself. The plugin makes no network connection and stores no token. Drafts are built when the page is shown and are not kept.

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `own_repo` | empty | `owner/repo` on GitHub for your own issues. Empty: Trinetra bug drafts only, and no alert rows. |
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

- Trinetra version, OS/architecture and isolation mode.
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
- The page shows at most 19 error groups, or 12 when alert rows are shown, plus up to 7 alerts. Only the newest groups are shown; the summary at the top counts the rest, and `sudo trinetra errors` lists them all.
- The page stops drafting after 1.5 seconds and shows the rows it has; the summary says how many groups were not drafted in time.
- If Trinetra refuses one button's link, only that button is dropped, and the row says which one is not available and how to read the error on the host.

## What it cannot do

- File an issue automatically. You always submit it yourself on GitHub.
- Read command output or the tail of a crashed plugin's output. Trinetra does not give them to plugins; read them on the host with `sudo trinetra errors show <err_id>`.
- Draft a Trinetra bug from an alert. Alerts only get a draft for your own repository.

## Permissions

<!-- trinetra:permissions -->
- `errors.read` (medium): Lists recorded errors and reads one error's stack to fill an issue draft.
- `alerts.read` (low): Lists active and recent alerts to fill an issue draft for your own repository.
<!-- /trinetra:permissions -->
