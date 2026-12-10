# Container control

Start, stop and restart Docker containers from Trinetra. An admin picks which containers the plugin may touch; the buttons appear in the container drawer and on a Containers page, only for those containers.

What it adds:

- **Container drawer.** `Start` on a container that is not running, `Stop` and `Restart` on one that is, each only when the container is among the ones you picked and the verb was granted.
- **Containers page.** A line with how many containers are running and stopped, then one table: name, state, health, image, Compose project, restarts and when it started. Running containers come first, then by name. Admins get the same buttons on each row. The table shows at most 200 containers and says so when there are more.
- **Recent actions.** The last 10 container actions this plugin has seen since it started: its own stops and restarts with their result, and every successful start, stop or restart reported by the host, including those of other plugins. Other container events (pause, unpause, kill, Compose updates) are not listed. They are kept in memory only, so a restart of the plugin clears them.

Stop and restart run as jobs on the host: the button answers `Stopping web…` at once and the result appears under recent actions. Start finishes before the button answers. When the host refuses an action (the container is protected, outside your choice, busy, or Docker refused), the button shows the host's own message unchanged.

## Choosing containers

Nothing is selected when you enable the plugin, so it can act on no container until you choose. Choose on the plugin's page under Integrations, or with the CLI:

```
sudo trinetra plugin scope containers --containers web,api-*
sudo trinetra plugin scope containers --containers label
sudo trinetra plugin scope containers --containers none
```

- **Names and patterns.** Up to 64 container names, or prefixes with a trailing `*` (`api-*`). A name may not exist yet; it is checked on every click.
- **`label`.** Every container that carries the label `trinetra.control=true`. Add it in your Compose file or `docker run --label trinetra.control=true`.
- **`all`.** Every container on the host. It must stand alone.

When an admin changes the targets, Trinetra restarts the plugin, so `p.Scope()` always holds the current grant and the buttons follow it at once.

The label is a selector, not a permission. It only counts when you chose `label` as a target: a container that carries it is not controllable under a grant of names, and the plugin never treats the label as permission on its own. The host checks the same choice again on every click, against the container that has the name at that moment.

Whatever you choose, the host never acts on Trinetra's own container or on a container that shares its network namespace, nor on anything in `plugins.control_deny`. If Trinetra runs in a container it cannot identify, container control is off.

If Trinetra reaches Docker through `sudo`, the daemon's user needs the `docker.read` and `docker.control` sudoers lines in [Docker through sudo](../../docs/permissions.md#docker-through-sudo). Give those rules, or Docker socket access, to the daemon's user only when no plugin runs unisolated: an unisolated plugin runs as that user and could use them as root, past every check Trinetra makes.

## What it cannot do

- Remove, create, rename or update a container, or exec into one.
- Pause, unpause or kill: it asks for start, stop and restart only.
- Act without an admin's click. It has no unattended use, no schedule and no auto-heal.
- Read container environment variables or logs, raise alerts, publish metrics or open a network connection.

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `stop_timeout` | `10s` | How long Docker waits for a container to exit before killing it, on stop and restart. 0 to 300 seconds; `0s` uses the host default of 10 seconds. |

## Permissions

<!-- trinetra:permissions -->
- `docker.read` (low): Lists the containers with their state, health, image and Compose project, and sees container actions to show them as recent actions.
- `docker.control` (high): Starts, stops and restarts the containers you pick when an admin clicks a button.
  - `verbs: start, stop, restart`
<!-- /trinetra:permissions -->
