# Issue drafts

Opens a pre-filled GitHub issue for a recorded Trinetra error or an alert. Trinetra bug reports are redacted; drafts for your own repository are not. The plugin makes no network connection: your browser opens the link and you submit the issue yourself.

Work in progress: the page and the drafts come in later changes.

## Configuration

| Setting | Default | Meaning |
|---|---|---|
| `own_repo` | empty | `owner/repo` on GitHub for your own issues. Empty: Trinetra bug reports only. |
| `labels_trinetra` | `bug,from-trinetra` | Labels suggested on a Trinetra bug draft. |
| `labels_own` | empty | Labels added to drafts for your own repository. |

Labels: up to 10, separated by commas; letters, digits, spaces and `. _ : / -` only.

## Permissions

<!-- trinetra:permissions -->
- `errors.read` (medium): Lists recorded errors and reads one error's stack to fill an issue draft.
- `alerts.read` (low): Lists active and recent alerts to fill an issue draft for your own repository.
<!-- /trinetra:permissions -->
