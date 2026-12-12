# Authoring a plugin

This guide takes you from an empty fork of the registry to a pull request. You need two things installed:

- Go, at the version in the registry's `.go-version`.
- For running the plugin live, a Trinetra daemon on the same machine with unverified plugins allowed (`plugins.allow_unverified`, on by default).

You do not need a Trinetra checkout or any other tool. Every step uses `trinetra-plugin`, the plugin developer CLI.

First-party plugins (publisher `InfoDiveLabs`) and community plugins follow exactly the same steps.

## 1. Install the CLI and fork the registry

```
go install github.com/InfoDiveLabs/trinetra/sdk/cmd/trinetra-plugin@latest
git clone https://github.com/<you>/trinetra-plugins && cd trinetra-plugins     # your fork
trinetra-plugin version
```

The registry pins the CLI version it runs in `.sdk-tool-version`. Inside the checkout, an installed `trinetra-plugin` of another version installs and runs the pinned one for you, so you always get the rules CI applies. This holds for `check`, `test`, `build`, `run`, `package`, `fmt` and `bump`.

The CLI must be on your `PATH`; `go install` puts it in `$(go env GOPATH)/bin`.

## 2. Create the plugin

```
trinetra-plugin new diskwatch --publisher "Jane Doe" --maintainer janedoe
cd plugins/diskwatch
```

`new` writes `plugins/<id>/` and refuses an id that exists or that does not match `^[a-z][a-z0-9-]{1,31}$`. The result builds and passes `check` as generated:

```
plugins/diskwatch/
  go.mod  go.sum     the plugin's own module; requires only the SDK
  plugin.json        the manifest, embedded into the binary
  meta.json          who maintains the plugin (registry bookkeeping, never shipped)
  main.go            a nav.page slot with one text widget
  main_test.go       a check test and one round trip through the fake host
  README.md          what the plugin does, with a generated permissions block
```

`--publisher` fills `publisher` in `plugin.json`, and `--maintainer` fills `maintainers` in `meta.json` and regenerates `.github/CODEOWNERS` with your plugin in it. Use your GitHub login: maintainers review later changes to the plugin. A CODEOWNERS line counts only for people with write access to this repository; until you have it, core maintainers review your changes.

Without `--maintainer`, `new` writes a placeholder login and leaves `.github/CODEOWNERS` alone. `check` fails while `meta.json` holds the placeholder. Set a real login in `meta.json`, then regenerate the file (this works from anywhere in the checkout):

```
trinetra-plugin codeowners
```

Run it again whenever you edit `maintainers`: the pull request check fails while `.github/CODEOWNERS` is stale.

Each plugin is its own Go module. Do not add a `go.work`, a `replace` or other dependencies: a plugin imports only the standard library, the SDK and its own packages (for example `internal/`).

A larger example to read is [`plugins/prometheus`](../plugins/prometheus). It serves `GET /metrics` in Prometheus text format and touches every part of the SDK you will normally need: config, status, host reads, a validator, tests.

```
plugins/prometheus/
  plugin.json                  manifest (embedded into the binary)
  meta.json                    origin and maintainers
  go.mod  go.sum
  README.md                    settings, series and a generated Permissions block
  main.go                      wiring: SDK, config, validator
  server.go                    the HTTP listener and /metrics handler
  exposition.go                Prometheus text writer
  files/grafana-dashboard.json downloadable file declared in the manifest
  *_test.go
```

## 3. The manifest

Declare what the plugin is, what it needs and what it shows. See the [manifest reference](manifest-reference.md) for every field. From `prometheus`:

```json
"permissions": ["metrics.read", "net.listen", "fleet.read"],
"config_schema": { "...": "listen, bearer_token, include_fleet" },
"contributes": { "slots": [{"slot": "settings.form", "id": "settings", "title": "Prometheus exporter", "min_role": "admin"}] }
```

Give each permission a one-sentence `permission_reasons` entry. A plugin that changes the host adds a `scope` with the verbs it needs and gives each button a `verb`. The admin picks the targets when enabling it. Ask for the fewest permissions; `check` flags a manifest with more than 8 permissions or 2 critical ones (`perm-count`). See [Permissions](permissions.md).

Because `settings.form` is rendered by the host from `config_schema`, the `prometheus` plugin needs no UI code at all. The three settings become a form, the bearer token is a write-only `secret`, and `listen` carries a `pattern` so bad values are rejected before they reach you.

After you change `permissions` or `permission_reasons`, rewrite the README's permissions block:

```
trinetra-plugin fmt
```

## 4. The program

A plugin is a `main` package. `pluginsdk.New` returns a `Plugin`; you register handlers, then `Run` connects to the daemon and blocks until the context ends.

```go
//go:embed plugin.json
var manifestJSON []byte

func newPlugin() (*pluginsdk.Plugin, *exporter) {
    p := pluginsdk.New(pluginsdk.Options{Manifest: manifestJSON})
    exp := newExporter(p, func(state, msg string) { _ = p.ReportStatus(state, msg) })
    p.HandleValidateConfig(validateListen)
    p.OnConfig(func(c pluginsdk.Config) { exp.apply(settingsFrom(c)) })
    return p, exp
}

func main() {
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()
    p, exp := newPlugin()
    defer exp.close()
    if err := p.Run(ctx); err != nil {
        log.Fatal(err)
    }
}
```

The import path is `github.com/InfoDiveLabs/trinetra/sdk/pluginsdk`. Returning the plugin from a constructor instead of building it inside `main` is what makes it testable.

### The embedded manifest

The plugin embeds its own `plugin.json`, and the SDK takes the id, version and `host_api` from it, so they are declared once. There are no `Version` or `HostAPI` options. At Hello the host compares them with the installed manifest and refuses the plugin on a mismatch, naming the field. Every other call is refused until Hello has succeeded. A plugin built with an older SDK sends no identity and is refused with "rebuild with pluginsdk from this release or newer".

`<binary> manifest` prints the embedded manifest (its identity form: no `binaries`, no signatures) and exits. `check` builds your binary and compares that output with `plugin.json` (`embedded`), so a mismatch is caught before review.

### What the SDK gives you

| Call | Purpose | Permission |
|---|---|---|
| `OnConfig(f)` | Runs with the initial config and after every change. | none |
| `Config` accessors | `String`, `Int`, `Float`, `Bool`, `Duration`, `Strings`. Schema defaults are already applied. | none |
| `HandleValidateConfig(f)` | Extra validation before the host saves settings. | none |
| `ReportStatus(state, msg)` | `ok`, `degraded` or `error`, shown on the plugin's card. | none |
| `Logf(level, ...)` | Rate-limited log line to the host. | none |
| `ReportError(err, fields)` | Record an error the plugin handled itself in the host's error journal (host_api 1.4). | none |
| `HandleSlot`, `HandleAction`, `HandleEvent` | Answer UI, action and event calls. | none |
| `HandleSlotState(id, f)` | Like `HandleSlot`, and `f` also returns a state: `unconfigured` shows "not set up yet" with a settings link (host_api 1.5). | none |
| `HandleRows(id, f)` | Answer a `*.column` slot with one cell per core row key (host_api 1.5). See [Row columns](slots-and-widgets.md#row-columns). | none; the slot needs the object's read permission |
| `Snapshot()` | Live host metrics. | `metrics.read` |
| `Series(metric, from, to, res)` | Stored history for a metric. | `metrics.read` |
| `NodeSeries(node, metric, from, to, res)` | Stored history of a metric on another fleet node, from the master's replica. Fails on a non-master or an unknown node. | `metrics.read`, `fleet.read` |
| `AlertHistory(from, to, limit)` | Past alerts (the records the web history page shows), newest first, at most 1000. | `alerts.read` |
| `ActiveAlerts()` | Alerts active on this node. | `alerts.read` |
| `Containers()` | Docker containers with CPU and memory use, image, health, restarts, start time, Compose project and allow-listed labels. | `docker.read` |
| `ContainerLogs(name, lines)` | The last lines of a container's log. | `docker.read`, `logs.read` |
| `FleetNodes()` | Fleet roster on a master. | `fleet.read` |
| `Ping(PingRequest)` | Ping an address or name through the daemon; one round-trip time per echo in microseconds, -1 for a lost one. Limits in [permissions](permissions.md#neticmp). | `net.icmp` |
| `LogFiles()` | The host log files that match your granted `log_files` patterns. | `logs.files` |
| `ReadLogFile(ReadLogFileRequest)` | Read a window of a granted log file. | `logs.files` |
| `FollowLogFile(ctx, path, fn)` | Call `fn` with each new chunk of a log file, across rotation. | `logs.files` |
| `CapSeries(cap, pattern, from, to, res)` | Read a provider's series through a [capability](capabilities.md). | the contract's read permissions |
| `Call(ctx, cap, method, req, &resp)` | Call a service of a bound provider. | none (the bound requirement) |
| `Serve(cap, method, handler)` | Answer a capability method you provide. The handler gets the caller's plugin id. | none |
| `Publish(ts, metrics)` | Add metrics to the store as `plugin.<id>.<name>`. | `metrics.publish` |
| `RaiseAlert`, `ResolveAlert` | Alerts through the core's routing. | `alerts.raise` |
| `Notify(title, body, severity)` | Send a one-off report through the notification channels. Severity is `info`, `warning` or `critical`; title at most 200 characters, body at most 16 KiB; 6 per hour. | `notify.send` |
| `Scope()` | The scope the admin granted: verbs, flags, names, unattended and targets per permission. | none |
| `ContainerAction(ContainerActionRequest)` | Start, stop, restart, pause, unpause or kill a container, with the click's ticket. Stop and restart return a job id. | `docker.control` |
| `DockerPrune(what, ticket)` | Prune dangling images, the build cache or unused images; returns a job id. | `docker.prune` |
| `ComposeUpdate(project, ticket)` | Pull and recreate a Compose project; returns a job id. | `docker.update` |
| `JobStatus(id)` | State, exit code, output tail and result of a job this plugin started. | none |
| `Probe(name, instance)` | Raw output of a compiled-in read-only probe, such as `docker.df`. | the probe's permission |
| `HandleDeliver(kind, f)` | Deliver an alert to a channel kind declared in `contributes.channels`. Return an error to report a failed delivery. | `alerts.deliver` |
| `JournalErrors(query)`, `JournalError(errID)` | Error groups from the host's error journal, and one group with its stack and recent occurrences (host_api 1.4). See [The error journal](permissions.md#the-error-journal). | `errors.read` |

`Publish` takes plugin-local names matching `^[a-z0-9][a-z0-9_.-]{0,95}$` that do not start with `<id>.` (your own plugin id; the host refuses it and the `series-prefix` lint flags it), at most 1000 per call, and the host keeps at most 200 distinct names per plugin. Names it refuses come back in the response's `Rejected` list; report them (status line, UI) rather than dropping data silently. A name stays counted once published, so prefer one series per thing you track.

`HandleDeliver` is called by the core with the channel's settings and the alert (`Key`, `Title`, `Body`, `Severity`, `Kind` of `fire`, `recover` or `test`, `Source`, `Node`, `Time`). It has 10 seconds and the body is at most 16 KiB. A returned error is shown on the channel and the core retries with backoff, like any other channel. A hung plugin is cut off at the deadline, and the other channels for the same alert are sent in parallel. In tests, `FakeHost.Deliver(kind, settings, alert)` makes the same call.

`Notify` sends the message as an alert of kind `report` with the key `plugin.<id>.report` and the source `plugin:<id>`. It goes through each channel's routing (minimum severity, include and exclude kinds, quiet hours) and is written to the alert history, but it is never an active alert. Past the limit it returns `notify rate limit: 6 per hour`. In tests, `FakeHost.Notified()` returns what the plugin sent.

With SDK v0.3.0 a panic in any handler is recovered by the SDK, returned to the host as an error (that panel shows an error card) and reported to the host's error journal with its stack and the handler's name in the field `call`. The plugin keeps running. `ReportError(err, fields)` records an error the plugin handled itself; it needs no permission and returns at once, and a report the host refuses or does not take within 2 seconds is dropped. Log lines at `warn` and `error` are journal records too. Reports and those log lines share one budget of 60 records a minute per plugin. Read them with `sudo trinetra errors --component plugin:<id>`.

### Host log files

`logs.files` plugins read host logs through the daemon. Declare the patterns in `log_files`, then list and read:

```go
files, err := p.LogFiles() // pluginsdk.LogFilesResponse: Files ([]pluginsdk.LogFileInfo: Path, Size, ModTime, ID) and Truncated
```

`ReadLogFile` takes a `pluginsdk.ReadLogFileRequest` with `Path`, `Offset` and `Max` (default 64 KiB, at most 256 KiB; a negative offset counts from the end) and returns a `pluginsdk.ReadLogFileResponse` with `Data`, the `Offset` it starts at, the file's `Size` and `ID`, and `EOF`. To tail a file, use the follower instead of writing the rotation logic yourself:

```go
err := p.FollowLogFile(ctx, "/var/log/nginx/access.log", func(chunk []byte) error {
    return feed(chunk) // chunks arrive in order; return an error to stop
})
```

`FollowLogFile` starts at the current end of the file (`FollowLogFileWith` with `LogFollowOptions{FromStart: true}` starts at 0) and polls once a second. The rotation rules it applies, which you rely on when you read by hand:

- Every call is by path, and each file has an opaque `id`. If the id behind the path changes, the file was rotated by rename: the follower drains the old file under its rotated name when that name matches one of your patterns (`access.log*` covers `access.log.1`), then starts the new file at 0. A rotated file it cannot find or finish reading is reported to `OnGap` and the follow goes on.
- If the size falls below your offset and the id is the same, the file was truncated (`copytruncate`) and the follower restarts at 0. A truncated file that regrows past the old offset between two polls is not noticed.
- A missing file is waited for, not an error.
- Host rate limits are waited out with an exponential backoff (up to 30 seconds) instead of ending the follow.

Paths and patterns are fixed in the manifest so the consent screen can show them; they cannot come from settings at runtime. A path no pattern covers, or one the host denies (see [permissions](permissions.md#logsfiles)), fails the same way. Do not open `/var/log` directly: it is not visible in the sandbox, and `check` reports it (`logfiles-direct`).

### Ping

`p.Ping` takes a `pluginsdk.PingRequest` with `Host`, `Network` (`""`, `"ip4"` or `"ip6"`), `Count` and `TimeoutMS` and returns a `pluginsdk.PingResponse` with `Addr`, `Sent`, `Received` and `RTTMicros`.

A plugin that needs only ping asks for `net.icmp` alone. Raw ICMP sockets do not work in the sandbox (`icmp-direct` warns).

Widget constructors (`Stat`, `Table`, `Timeseries`, ...) are covered in [Slots and widgets](slots-and-widgets.md). Every type a handler needs (`SlotRequest`, `Widget`, `ActionResult`, `DashboardView`, `Permission`, ...) is exported by `pluginsdk`, so a plugin imports only `pluginsdk`, and `pluginsdktest` in tests.

### Actions that change the host

An action permission such as `docker.control` works only through a click: the host shows its own confirmation, mints a one-time ticket bound to the plugin, the permission, the verb, the target and the user, and passes it to your action handler in `req.Ticket`. Your handler forwards it, unchanged, in the broker call. It cannot make one, and a ticket is spent by the first call that uses it. From `plugins/containers`:

```go
p.HandleAction("restart", func(ctx context.Context, req pluginsdk.ActionRequest) (pluginsdk.ActionResult, error) {
    name := req.Context.Container // set in the container drawer
    if name == "" {
        name = req.Params["target"] // a table row click: no container context
    }
    resp, err := p.ContainerAction(protocol.ContainerActionRequest{
        Name: name, Verb: "restart", Ticket: req.Ticket,
        TimeoutS: int(p.Config().Duration("stop_timeout") / time.Second),
    })
    if err != nil {
        return pluginsdk.ActionResult{Message: err.Error()}, nil // the host's refusal, shown as is
    }
    return pluginsdk.ActionResult{OK: true, Message: "Restarting " + name + "…"}, nil
})
```

- **Declare the verb.** The action needs `permission`, a `verb` from the plugin's `scope`, `min_role: admin` and `mutating: true` (see the [manifest reference](manifest-reference.md#actions)). The ticket is bound to that verb, so call the broker with the same verb; any other is refused.
- **Use the same target.** The ticket's target is the drawer's container, else the action's `target` parameter, else `host`. Call the broker with exactly that name. An action on the host (a prune) must not send a `target` parameter at all.
- **Show refusals as they come.** The host's error already says why (outside the grant, protected, busy, Docker's own message); do not reword it.
- **Jobs.** A broker call that can outlast an action (container stop and restart, prune, Compose update) returns a job id at once. Poll it with `p.JobStatus(id)`, which returns the state (`running`, `ok`, `failed`, `timeout`), exit code, output tail and result, or wait for the `job.done` event (`HandleEvent`, payload `id` and `state`). A plugin has at most 4 jobs running and sees only its own.
- **What was granted.** `p.Scope()` returns what the admin granted, after Hello: `p.Scope().Perms[manifest.PermDockerControl]` has the granted `Verbs` and the admin's `Targets`. Offer a button only when `AllowsVerb(verb)` holds and `manifest.TargetMatch(targets, name, labelled)` matches the object, where `labelled` is the object's own `trinetra.control=true` label. When an admin changes the targets, Trinetra restarts the plugin, so `p.Scope()` always holds the current grant. Hiding a button is a courtesy: the host checks the grant again on every call.

### Row actions

A table can give each row its own buttons. Set `RowActions` (the action ids per row) and `RowTargets` (the name each row's buttons act on) on the `TableWidget`:

```go
t := &protocol.TableWidget{Columns: cols, Rows: rows,
    RowActions: [][]string{{"stop", "restart"}, {"start"}},
    RowTargets: []string{"web", "db"}}
```

A click sends the row's target as `params["target"]`, with no container context, and the ticket is bound to it. Limits: at most 4 actions per row and 200 rows with actions; both lists must have one entry per row. Each target must be 1 to 200 bytes of printable ASCII with no leading, trailing or doubled space, or the whole widget is refused, so give a row whose name fails that check no actions and a placeholder target. Leave both lists empty to have no action column. See [Slots and widgets](slots-and-widgets.md#table-row-actions).

### Hook into a core screen before adding a page

Before you add a `nav.page`, ask whether the thing belongs on a screen Trinetra already has. A plugin page that repeats a core list with one extra link or button is the main defect of the 1.4 plugins. With host_api 1.5 a plugin can instead:

- add a button to a row (`container.action`, `node.action`, `alert.action`, `error.action`);
- add a column to a core table (`container.column`, `service.column`, `process.column`, `node.column`, `alert.column`, `error.column`);
- add a section to a detail view (`container.section`, `alert.section`, `host.section`) or a tile to the dashboard (`dashboard.stat`).

Give the plugin a page only for what no core screen shows.

The `containers` plugin is the worked example. Its 0.1.0 had a Containers page that repeated the Monitoring table, with the same buttons on each row. Its 0.2.0 has no page:

- **Buttons.** Three `container.action` slots (`start`, `stop`, `restart`), each naming the action it runs, with `order` and `states` (`start` for `exited`, `created` and `dead`; `stop` and `restart` for `running`, `restarting` and `paused`). The actions carry `permission: docker.control`, a `verb` and `mutating: true`, so Trinetra shows the buttons on the Monitoring rows and in the drawer for the containers the admin picked, and asks for confirmation in its own dialog. The plugin has no code to render a button, and no list of its own.
- **A section.** One `container.section`, "Recent actions", that returns the last actions for the container in `context.container`, and returns no widgets when there are none, so the section is omitted.
- **Settings.** A `settings.form` for the stop timeout.
- **Handlers.** One `HandleAction` per verb, which checks the container is still there and still allows the verb, then calls `p.ContainerAction` with the click's ticket. It shows the host's refusal text as it comes.

Rules for a hook:

- A row action's target is the row's own name from the host. Never build one from user input.
- A column reads from data the plugin already holds. It is called with up to 500 keys and 1 second to answer. Leave out a key you know nothing about; do not return an error for it.
- A slot with nothing to show returns zero widgets. An unconfigured plugin returns zero widgets with state `unconfigured`.
- Do not repeat the slot title or the plugin name as a widget title.
- Use the typed table cells for state, numbers and empty values: a badge with a tone, end-aligned numbers, and `pluginsdk.EmptyCell()` in place of `"-"`.
- Each hook is a placement the admin consents to. An update that adds one waits for consent, so the old version must keep working without the new hooks.

Test a column with `h.RenderRows(slotID, rows, role)` on the fake host. See [Slots and widgets](slots-and-widgets.md#row-actions-host_api-15) and [Permissions](permissions.md#placements).

### Config changes

`OnConfig` is how the Prometheus plugin applies settings. `exporter.apply` keeps the listener when only the token or fleet flag changes and rebinds when `listen` changes, then reports `ok` with `serving on <addr>` or `error` with the reason. Settings arrive over a change stream, so no restart is needed.

### Reading from the host

The `/metrics` handler calls `p.Snapshot()` per scrape and turns the view into gauges. The exposition writer is a few dozen lines: `# HELP` and `# TYPE` per family, escaped label values (`\\`, `\"`, `\n`), `NaN` and `+Inf` spelled the way Prometheus expects. With `include_fleet` on, it also calls `p.FleetNodes()` and adds `trinetra_node_up{node,id}`.

A host call without the permission fails; handle the error. The exporter answers `503` if the snapshot is unavailable and serves host metrics alone if the fleet call fails.

### Serving your own port

A plugin that listens must hold `net.listen`, and must authenticate its own clients because the daemon does not sit in front of it. The exporter compares the bearer token in constant time (it hashes both sides first so the comparison length does not leak the secret's length).

### Files outside the plugin

A plugin must build and test when its own directory is all you have (apart from the registry's `capabilities/`). Read test fixtures from `testdata/` in your plugin, and contracts from your own `contracts/` or through `pluginsdktest.Catalog(t)`. `check` refuses a path literal that climbs out of the plugin (`..`, `../x`, `a/../b`) when it is passed straight to `os.Open`, `os.ReadFile`, `filepath.Join` and similar calls (`outside-dir`). It cannot see a path you compute at run time, so do not build one.

## 5. Test it

```
trinetra-plugin test
```

`test` runs `go vet` and `go test -count=1` in the plugin module. Arguments after `--` go to `go test`, for example `trinetra-plugin test -- -run TestSlot -v`.

Write the test first. `pluginsdktest` (`github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest`) is an in-memory fake of the host: it serves `Plugin.*`, enforces the permission allowlist you pass it, records what the plugin sends, and can call your slots and actions.

```go
h := pluginsdktest.New(t, "prometheus", m.Permissions, map[string]any{"listen": "127.0.0.1:0", "bearer_token": "tok"})
h.SetSnapshot(view)
p, exp := newPlugin()
t.Cleanup(exp.close)
h.Start(p)
// scrape exp.addr(), then assert on h.Status(), h.Published(), h.Alerts(), h.Render(...)
```

Useful pieces of the fake host: `SetScope` and `SetManifest` (the granted scope, and the actions `Invoke` mints tickets for; `Invoke` then passes `pluginsdktest.FakeTicket` to your handler and checks every broker call against the grant), `SetContainers`, `SetContainerAction`, `SetDockerPrune`, `SetComposeUpdate`, `ContainerActions`, `SetJob`, `SetProbe`, `SetConfig` (pushes a change), `ValidateConfig` (runs your validator the way the host does), `SetSnapshot`, `SetFleetNodes`, `SetPing`, `SetLogFile`, `RotateLogFile`, `ThrottleLogFile`, `SetCapSeries`, `SetCapReply`, `CallServe`, `Status`, `Logs`, `Published`, `Alerts`, `Resolved`, `Render`, `Invoke` and `Call` for raw core-to-plugin calls.

Two helpers tie tests to the registry:

- `pluginsdktest.Check(t)` runs the static part of `check` (manifest, source lint, imports) on the plugin and fails the test with every finding. The generated `main_test.go` already calls it.
- `pluginsdktest.Catalog(t)` returns the registry's `capabilities/` catalog, and skips the test outside a registry checkout.

Test the pure parts directly. The `prometheus` exposition writer has a golden-output test, an escaping test and a NaN test, and none of them need a host.

Tests import only the standard library and the SDK packages, normally `pluginsdk` and `pluginsdktest`.

**Test credentials.** No source or fixture file may hold a secret-shaped literal (a `ghp_` token, an `xoxb-` token, a Slack webhook URL, a `PVEAPIToken=` header and the like). CI runs `scripts/check-no-secret-literals.sh`, which also decodes base64 values, because GitHub push protection decodes base64 too. Build the value at run time from two base64 pieces, with the recognisable prefix in the first, using a helper in the plugin's own test file:

```go
func fakeToken(enc string) string {
    b, err := base64.StdEncoding.DecodeString(enc)
    if err != nil {
        panic(err)
    }
    return string(b)
}

tok := fakeToken("<base64 of the prefix>") + fakeToken("<base64 of the rest>")
```

A token in one piece is still caught. Each plugin keeps its own copy of the helper, because a plugin must build and test from its own directory.

## 6. Run it locally

```
sudo env "PATH=$PATH" trinetra-plugin run --watch
```

`run` builds the plugin for your machine into `dist/<id>/` and hands it to `trinetra plugin dev`, so the `trinetra` command must be on your `PATH`. The daemon's control socket needs root, which is why the command uses `sudo`; `env "PATH=$PATH"` keeps your Go and the CLI visible under `sudo`.

Dev mode runs the plugin against your daemon without a signature or sandbox and prints a `DEV MODE` warning. It asks you to allow each permission in `plugin.json` (answering no to any aborts) and needs an interactive terminal; the plugin gets only what you allowed. It is refused when a plugin with the same id is already installed or `plugins.allow_unverified` is off.

With `--watch`, a change to a source file rebuilds and restarts the plugin inside the same session. A change to `plugin.json` ends the session ("plugin.json changed: permissions may have changed; run again"), because the permissions you allowed may no longer match. Without `--watch`, stop it and run it again after each edit.

While it runs, check state with `sudo trinetra plugin status <id>` and set values with `sudo trinetra plugin set <id> key=value`. For `prometheus`:

```
sudo trinetra plugin set prometheus listen=0.0.0.0:9469
curl -s localhost:9469/metrics | head
```

The environment a plugin process receives is `TRINETRA_PLUGIN_ID`, `TRINETRA_PLUGIN_HOST_SOCKET`, `TRINETRA_PLUGIN_SOCKET`, `TRINETRA_PLUGIN_TOKEN_FILE` and `TRINETRA_PLUGIN_DATA_DIR`. The SDK reads them for you. `DATA_DIR` is the only place the sandbox lets you write.

## 7. Check it

```
trinetra-plugin check --base origin/main
```

This is the plugin check the pull request runs. The pull request also checks that `.github/CODEOWNERS` is current (`codeowners --check`) and runs the handbook check. Fetch first (`git fetch origin`) so `origin/main` is current. Without `--base` it runs everything except the version bump rule. Output is one line per finding, `<id>: <rule>: <message>`, and the exit code is 1 when there is any. Warnings count as errors.

`check` runs, in order:

1. **Module.** `go.mod` has the module path `github.com/InfoDiveLabs/trinetra-plugins/plugins/<id>`, `go` equal to `.go-version`, and one `require`: the SDK at a tagged `vX.Y.Z`. No `replace`, `exclude`, `tool` or `toolchain` lines, no vendor directory, no nested module, and `go.sum` is tidy. (`module-*`, `sdk-version`)
2. **Manifest.** Strict decode, id equal to the directory name, `host_api` rules. (`manifest`, `id`, `semver`, `host-api`)
3. **Registry lint.** The source lint and the registry rules in the table below.
4. **Capabilities.** Provided and required contracts against the registry's `capabilities/`. (`cap-*`, see [Capabilities](capabilities.md#lint))
5. **Ownership.** `meta.json` is valid, and `publisher` `InfoDiveLabs` goes with `origin` `first-party` and nothing else. (`meta`, `publisher-origin`)
6. **Imports.** The standard library, the SDK and the plugin's own packages only; no cgo. (`imports`)
7. **Build** for linux `amd64`, `arm64` and `arm`, and hash the binaries. (`build`, `hashes`)
8. **Embedded manifest.** The built binary's `manifest` output equals `plugin.json`. (`embedded`)
9. **Vet and test**, as `test` does.
10. **Bump rule**, with `--base`: if the plugin's source changed since the base, its version must be higher. (`bump`)

Steps 7 to 10 are skipped when an earlier step has a finding, so fix those first and run `check` again.

The lint rules:

| Rule | Meaning |
|---|---|
| `config-title` | Every `config_schema` property needs a title and a description. |
| `perm-undeclared` | The source uses a host call whose permission is not declared. `net/http` and `net` dialling count as `net.outbound`, listening as `net.listen`, `nvidia-smi` or `/dev/nvidia*` as `hw.gpu`. |
| `perm-unused` | A permission is declared but no code uses it. `permission_reasons` explains a permission to the operator; it does not waive this. |
| `perm-count` | More than 8 permissions, or 2 or more critical ones. Split the plugin. |
| `perm-reason` | A declared permission has no `permission_reasons` entry. |
| `perm-api`, `method-api`, `channels-api` | A permission, host call or feature newer than your declared `host_api`. |
| `probe-unknown`, `probe-dynamic` | A `Probe` name the host does not list, or one that is not a string literal. |
| `series-prefix` | A published name starts with `<id>.` (your plugin id); the host adds the `plugin.<id>.` namespace and refuses such a name. |
| `logfiles-direct`, `icmp-direct` | Source opens `/var/log/...` or raw ICMP directly, neither of which works in the sandbox. |
| `logfiles-root`, `resources-ceiling` | A `log_files` pattern outside `/var/log`, or a `resources` request above the default ceilings. |
| `readme-perms` | The README's generated permissions block is missing or stale. `trinetra-plugin fmt` rewrites it. |
| `outside-dir` | A path literal that leaves the plugin directory (see [Files outside the plugin](#files-outside-the-plugin)). |
| `provider-unattended` | Warning: the plugin provides a capability and holds unattended use of an action permission, so any plugin that uses the capability can make it act without a click. |
| `publisher`, `description`, `license`, `source` | `publisher` is set, `description` is 1 to 160 characters, `license` is an SPDX identifier, and `homepage` links to the plugin source. |

The host applies the manifest rules again when a package is installed.

## 8. Build and package

`check` and `run` build for you. To build or package by hand:

```
trinetra-plugin build                  # dist/<id>/ for this machine
trinetra-plugin build --matrix         # dist/<id>/ for linux amd64, arm64 and arm
trinetra-plugin package --os linux --arch amd64
```

`build` writes `dist/<id>/` with `bin/<os>-<arch>/trinetra-plugin-<id>`, `plugin.json` with its hashes filled in, and `files/` and `contracts/` when the plugin has them. `package` turns one platform of that build into an unsigned `dist/<id>-<version>-<os>-<arch>.tgz`, so build that platform first (`--matrix` for the linux ones). `dist/` is ignored by git.

Copy the file to a test host and install it there:

```
sudo trinetra plugin install ./diskwatch-0.1.0-linux-amd64.tgz
sudo trinetra plugin enable diskwatch
```

Hosts install it as unverified: the operator sees a risk warning and confirms each permission, and nothing installs if `plugins.allow_unverified` is off. Only the registry makes a plugin verified: CI and a maintainer sign `plugin.json` with Trinetra's release keys. See [Publishing](publishing.md).

## 9. Change an existing plugin

Edit, then:

```
trinetra-plugin bump                   # patch: 0.4.1 -> 0.4.2; --minor or --major for the others
trinetra-plugin check --base origin/main
```

A published version is immutable. If `check` reports `bump` (the source changed without a version change), `bump` fixes it. The source that counts is every shipped file of the plugin, including `go.mod` and `go.sum`, plus `.go-version`; tests, `*.md`, `testdata/` and `meta.json` do not count.

## 10. When the SDK lacks something

New host calls, permissions and widgets are Trinetra pull requests against `sdk/` (and the daemon, in the same change). Develop the plugin against your SDK checkout:

```
trinetra-plugin test --sdk-dir ~/src/trinetra/sdk
trinetra-plugin check --sdk-dir ~/src/trinetra/sdk
```

`--sdk-dir` works on `test`, `build`, `run` and `check`. It uses a temporary workspace outside the plugin directory and writes nothing into the plugin, and `check` says its result is not what the registry will run. The plugin's pull request merges after the SDK change is tagged and the plugin's `go.mod` requires that tag.

## Checklist

- `plugin.json` embedded with `go:embed` and passed as `Options.Manifest`.
- Smallest permission set that works, each with a `permission_reasons` entry.
- README permissions block written by `trinetra-plugin fmt`.
- A real login in `meta.json` (`check` fails on the placeholder) and `.github/CODEOWNERS` current (`new --maintainer <login>` regenerates it, or run `trinetra-plugin codeowners`).
- Every host call and goroutine honors the context passed to `Run` or the handler, so shutdown is prompt.
- Secrets use `format: secret`; never log them.
- Defaults for every optional setting, so a fresh install runs.
- A status report on startup and whenever the plugin's health changes.
- Tests for the manifest, the config handling and one round trip through `pluginsdktest`.
- `trinetra-plugin check --base origin/main` passes.
