# Slots and widgets

A plugin never ships HTML or JavaScript. It declares slots in its manifest and answers `RenderSlot` calls with a list of widgets. `trinetra-web` renders them with its own templates, so styling, escaping and theming stay consistent.

## Slots

| Slot | Renders in | Who fills it |
|---|---|---|
| `settings.form` | The plugin's card on the Integrations page. | Host, from `config_schema`. |
| `alert.rules` | An "Alert rules" section on the plugin's page or settings. | Host, from `config_schema` properties with `x-section: alert.rules`. Rules are plugin config, evaluated by the plugin. |
| `nav.page` | A sidebar entry and a page of widgets. With host_api 1.5 the entry sits under the heading its `section` names (`monitor`, `settings` or `plugins`, the default), with its `icon`, sorted by `order`. At most 8 plugin entries go under each heading; the rest form a Plugins group directly under Monitor. | Plugin. |
| `dashboard.panel` | An optional panel users can add to the dashboard. | Plugin. |
| `host.section` | A section on the host overview. | Plugin. |
| `container.section` | A section in the container drawer. `context.container` names the container. | Plugin. |
| `container.action` | A compact button on the Monitoring container rows and in the container drawer's Actions row. Needs an action. | Host, from the manifest. |
| `node.action` | A button on the Fleet nodes rows (host_api 1.5). | Host, from the manifest. |
| `alert.action` | A button on the Alerts firing rows and in alert detail (host_api 1.5). | Host, from the manifest. |
| `error.action` | A button on the Errors group rows and on the error detail page (host_api 1.5). | Host, from the manifest. |
| `container.column`, `service.column`, `process.column`, `node.column`, `alert.column`, `error.column` | One extra column in that core table: Monitoring containers, services and processes, the Fleet nodes table, Alerts, Errors (host_api 1.5). | Plugin, through `RenderRows`. See [Row columns](#row-columns). |
| `alert.section` | A section in alert detail. `context.params["alert"]` is the alert key (host_api 1.5). An alert key over 128 bytes, or one with control, bidi or C1 characters, is not a valid page parameter, so the host drops the section for that alert. | Plugin. |
| `dashboard.stat` | One tile in the dashboard's stat row, after the core tiles. Exactly one `stat` widget (host_api 1.5). | Plugin. |

A `*.action` slot is decided by the host from the manifest and is never rendered by the plugin: it gets no `RenderSlot` call and needs no handler. Services and processes have columns only, no actions. See [Row actions](#row-actions-host_api-15).

Host-rendered slots need no handler. The `prometheus` plugin only declares `settings.form`: its three settings become a form, and the plugin reports a status line (`serving on 127.0.0.1:9469`) that shows on the card.

Plugin-rendered slots register a handler:

```go
p.HandleSlot("main", func(ctx context.Context, req pluginsdk.SlotRequest) ([]pluginsdk.Widget, error) {
    return []pluginsdk.Widget{pluginsdk.Stat("Checks", "12", "")}, nil
})
```

`req` carries the slot id, the `SlotContext` (`node`, `container`, `params`) and the user (`name`, `role`). The call has a 2 second deadline.

## Widgets

A widget has a `kind`, an optional `title` and exactly one matching body. The SDK has a constructor for each kind in `pluginsdk`.

| Kind | Constructor | Body |
|---|---|---|
| `stat` | `Stat(title, value, unit)`, `StatTone(w, tone)` | `value`, `unit`, `hint`, `tone` (`ok`, `warn`, `crit`), `href` (an [internal link](#internal-links), host_api 1.5). The host paints the tone only when the value starts with a digit, so a word such as `None` is never green. A value that does not start with a digit is shown in the smaller word style. |
| `timeseries` | `Timeseries(title, unit, series...)`, `Series(metric, label)` | `series` list of `{metric, label}`, `range` (`1h`, `6h`, `24h`, `7d`; default `6h`), `unit`. The host draws it from the metric store; your plugin sends no points. A metric must be one of your own (`plugin.<your-id>.*`) or, for host metrics, needs `metrics.read`; another plugin's metric is refused. |
| `table` | `Table(title, columns, rows)`, `TypedTable(title, cols, cells)` | `columns` and `rows` of strings, or (host_api 1.5) `cols` and `cells` of typed cells (see [Typed tables](#typed-tables)); optional `row_actions` and `row_targets` (see [Table row actions](#table-row-actions)). |
| `kv` | `KV(title, items...)` | `items` of `{key, value}`. |
| `log` | `Log(title, lines)` | `lines` of text. |
| `text` | `Text(title, text)` | `text`, `format` (`plain`, `lite`, a sanitized subset, or `code`; see [Text formats](#text-formats)). |
| `status` | `Status(title, items...)` | `items` of `{name, state, detail}`; state is `up`, `down` or `unknown`. |
| `action` | `Action(actionID, params)` | `action` id declared in the manifest, `params`. Renders a button. |
| `form` | `Form(title, actionID, submit, fields...)` | `action`, `fields`, `submit` label. Field types: `string`, `integer`, `number`, `boolean`, `enum`, `secret`. A form for an action that needs a click ticket may not have a field named `target`. |
| `link` | `Link(title, text, links...)` | `text`, `links` of `{label, url}`, 1 to 4 (host_api 1.4). Each external link renders as a button that opens in a new tab and shows the destination host; with host_api 1.5 a URL may also be an [internal link](#internal-links). An external URL must be `https`, at most 8,192 bytes, with a DNS host name (no IP address, at most 253 bytes) and no user name or password; a label is 1 to 80 bytes. Bidi and C1 control characters in a label or the text, and a URL the host's secret redactor would change, refuse the widget. |

`Series` takes your plugin-local metric name. The SDK rewrites it to the stored name `plugin.<id>.<metric>` when the slot is rendered.

## Limits

| Limit | Value |
|---|---|
| Widgets per slot | 20 |
| Table rows / columns | 500 / 12 |
| Log lines | 1000 |
| Series per chart | 12 |
| Any widget string | 4096 bytes |
| Message size on the socket | 1 MiB |
| Row actions per table row | 4 |
| Table rows with actions | 200 |
| Links per link widget | 4 |
| Link URL | 8192 bytes |
| Link label | 80 bytes |
| Rows per `RenderRows` call (host_api 1.5) | 500 |
| Row key (host_api 1.5) | 200 bytes |
| Row cell text (host_api 1.5) | 120 bytes |
| `RenderRows` deadline (host_api 1.5) | 1 second |
| Plugin columns shown per core table (host_api 1.5) | 4, by `order`; the rest are dropped and logged |
| Plugin row actions per core row (host_api 1.5) | 2 inline, 8 in total; the rest go under a "More" menu |
| Plugin tiles in the dashboard stat row (host_api 1.5) | 4 |
| `dashboard.stat` value (host_api 1.5) | 12 characters |
| `dashboard.stat` unit and hint (host_api 1.5) | 64 characters each |
| `dashboard.stat` tile title (host_api 1.5) | 160 characters |
| Row-action slots per object, per plugin (host_api 1.5) | 8 |
| Column slots per object, per plugin (host_api 1.5) | 2 |
| `alert.section` and `dashboard.stat` slots per plugin (host_api 1.5) | 2 each |
| Plugin nav entries per core sidebar heading (host_api 1.5) | 4 |
| Widget `group` (host_api 1.5) | 1 to 32 bytes of `[a-z0-9-]` |
| Page parameter value (host_api 1.5) | 128 bytes |

## Actions

`InvokeAction` runs a declared action with a 10 second deadline:

```go
p.HandleAction("restart-probe", func(ctx context.Context, req pluginsdk.ActionRequest) (pluginsdk.ActionResult, error) {
    return pluginsdk.ActionResult{OK: true, Message: "restarted"}, nil
})
```

The web UI checks the user's role against the action's `min_role` and the plugin's grant against its `permission` before calling you. Mutating actions require confirmation and are written to the audit log. Never rely on parameters to carry authorization.

An action whose permission changes the host also needs a `verb` and an admin. The host shows its own confirmation and mints the click ticket your handler passes on; see [Permissions](permissions.md#tickets).

## Table row actions

A `table` can carry one set of buttons per row (host_api 1.3):

| Field | Meaning |
|---|---|
| `row_actions` | One list of action ids per row, each declared in the manifest; at most 4 per row. An empty list gives that row no buttons. |
| `row_targets` | One target per row: the name the row's buttons act on. |

Both lists have exactly one entry per row, or both are empty (no action column). A table with actions has at most 200 rows. Each target is 1 to 200 bytes of printable ASCII (0x20 to 0x7e) with no leading, trailing or doubled space; one bad target refuses the whole widget. The same rule applies to a `target` parameter on an `action` widget for an action that needs a click ticket.

A row button behaves like an `action` widget with `params: {"target": <row target>}`: the host shows its confirmation, binds the click's ticket to that target, and the handler receives it in `params["target"]` with an empty `context.container`. The host hides buttons from users below the action's `min_role`.

The target of a ticketed action always comes from the host-rendered widget, never from what a user types: that is why a ticketed form may not have a `target` field. An action that acts on the whole host, such as a prune, must not send a `target` at all.

## Row actions (host_api 1.5)

A row action puts a compact button on a core list. You declare it in the manifest; the plugin writes no code to show it. A `container.action` slot from a plugin below host_api 1.5 keeps the older path: the host asks the plugin, and the result shows in the drawer only.

```json
{"slot": "container.action", "id": "stop", "title": "Stop", "min_role": "admin", "order": 20, "states": ["running", "restarting", "paused"]}
```

| Field | Meaning |
|---|---|
| `action` | Id of a declared action. Defaults to the slot id. |
| `states` | Row states the button shows for, up to 8. Empty means every state. Container and node rows use the state core shows; alert rows use `firing` or `acked`; error rows have no state. |
| `order` | Sort key for buttons on a row: `order`, then plugin id, then slot id. |

The target of the click is the row's own name, taken from host data, never from the plugin: the container name, the node id, the alert key or the error group id. The host decides per row, with no call to the plugin, that all of these hold:

1. The plugin is enabled and the viewer's role meets both the slot's and the action's `min_role`.
2. For a ticketed action, the viewer is an admin, the verb is in the granted scope, and the row matches the targets the admin picked and is not on `plugins.control_deny`.
3. The placement was consented to (see [Permissions](permissions.md#placements)).
4. The row's state is in `states`.

A ticketed action may be attached only to `container.action`, and its permission must act on containers. On `node.action`, `alert.action` and `error.action` the action must not need a click ticket. A host-side check for protected containers runs when the confirmation dialog opens, not per row.

The action handler receives `params["target"]` set to the row key. A container row also sets `context.container`. An error action also gets `params["origin"]`, the origin host names joined with commas. The handler's `ActionResult` message and widgets show in the host dialog.

## Row columns

A column adds one cell per row to a core table. The plugin answers one batched call for the rows on screen:

```go
p.HandleRows("noise", func(ctx context.Context, req pluginsdk.RowsRequest) (map[string]protocol.Cell, error) {
    cells := map[string]protocol.Cell{}
    for _, r := range req.Rows {
        if flapping[r.Key] {
            cells[r.Key] = pluginsdk.BadgeCell("flapping", "warn")
        }
    }
    return cells, nil
})
```

`req` carries the slot, `SlotID`, `Node`, the `Role` and `Rows`: up to 500 `RowRef` values with `Key`, `State`, `Name` and `Origin`. It carries no user name. The call has a 1 second deadline.

Keys are the row's own identity in host data:

| Slot object | Key | `State` | Read permission the plugin must hold |
|---|---|---|---|
| `container` | container name | container state | `docker.read` |
| `service` | unit name | active state | `systemd.read` |
| `process` | `<pid>:<start>`, never the name | process state | `proc.read` |
| `node` | node id | node state | `fleet.read` |
| `alert` | alert key | `firing` or `acked` | `alerts.read` |
| `error` | error group id | none | `errors.read` |

- A process key is the PID and the process's start time in clock ticks since boot, so a reused PID never inherits another process's cell. `Name` carries the program name for per-program data.
- `Origin` is set for an error row: the origin host names joined with commas.
- A column slot is filled only when the plugin holds the read permission in the last column. Without it the column is not offered.
- Leave a key out of the map to show the empty cell. This is the answer for a row the plugin does not know (a container created after the plugin last listed, an alert with no history). Never return an error for the whole call because one key is unknown.
- A cell is `text`, `tone`, `badge`, `empty` and `href`. Keep text to 120 bytes: the fake host refuses more, and the real host cuts it with "…". A `meter`, an unknown tone or `empty` with other fields fails the column. More than 500 cells or a key the host did not ask for also fails the column. Text with control or bidi characters, or a refused link, shows the empty cell.
- The header is the slot `title`. The slot's `align` (`start`, `end` or `center`) aligns the column.

Answer from data the plugin already holds. A page never waits for your call: the host serves cells from a cache.

| Cache rule | Value |
|---|---|
| Key | plugin, slot id, node, role |
| Fresh | 15 seconds |
| Usable while stale | up to 5 minutes; a refresh starts in the background |
| Older, or never fetched | the empty cell everywhere, and a refresh starts |
| Refresh | one in flight per key, 1 second deadline |
| After 3 failures in a row | no refresh for 60 seconds; the column header shows a warning dot |
| Cleared by | plugin restart, disable, a settings or scope change, and any action the plugin ran |

A first view shows dashes and re-reads the plugin's cells once about a second later. A `dashboard.stat` tile uses the same cache; a tile with no cached value is absent.

On the Errors page the host always asks the master's own plugins, whichever node the page is scoped to. Services and processes get columns only.

## Typed tables

A typed table sends `cols` and `cells` in place of `columns` and `rows`. Sending both pairs is an invalid widget.

```go
pluginsdk.TypedTable("", []protocol.Column{
    {Label: "Check", Priority: "title"},
    {Label: "State"},
    {Label: "Latency", Align: "end"},
}, [][]protocol.Cell{{
    pluginsdk.TextCell("web"), pluginsdk.BadgeCell("up", "ok"), pluginsdk.TextCell("38 ms"),
}})
```

| Column field | Values |
|---|---|
| `label` | Header text. |
| `align` | `start` (default), `end` or `center`. Numbers, money, percentages and durations are end-aligned. |
| `width` | `auto`, `narrow`, `wide` or `fill`. |
| `wrap` | Let the cell wrap. |
| `mono` | Monospace text. |
| `priority` | `title` marks the card title at phone width (at most one column; the default is the first). `low` folds the column under a "More" disclosure in the card. |

| Cell field | Meaning |
|---|---|
| `text` | The text. |
| `tone` | `ok`, `warn`, `crit` or `muted`. Colours the text, the badge or the meter. |
| `badge` | Draw the text as a badge in the tone. |
| `empty` | The host's em-dash. Set no other field with it. A cell with empty `text` and no meter counts as empty. Use `pluginsdk.EmptyCell()`, never `"-"` or `""`. |
| `meter` | A bar filled to 0 to 1, with `text` as its label. NaN or a value outside 0 to 1 is invalid. Not allowed in a [row column](#row-columns) cell. |
| `href` | An https URL or an [internal link](#internal-links). An external one shows its host as the cell's title and an external-link glyph. |

Every row has one cell per column. Limits are the same as for legacy tables: 500 rows, 12 columns, 4096 bytes per string.

At 640 px and below a table is drawn as cards, one labelled line per cell, with the `priority: title` cell as the card title. This applies to legacy tables too, which are unchanged at desktop width. `layout: scroll` keeps the sideways scroll for a true grid, with a visible scroll hint. Typed tables may carry row actions as legacy tables do.

## Text formats

`text` widgets take three formats:

| Format | Result |
|---|---|
| `plain` | Text as written; long words wrap. |
| `lite` | A sanitized subset; long words wrap. |
| `code` | Monospace, line breaks kept, long lines wrap, with a host copy button that copies the exact text (host_api 1.5). Use `pluginsdk.Code(title, text)` for snippets, URLs and reports. |

## Variants and groups

Two optional fields on any widget (host_api 1.5):

- `variant`: `compact` is a card with tighter padding and a one-line title, for a status line or a note; `bare` has no card and sits directly in the slot. `pluginsdk.Compact` and `pluginsdk.Bare` set them.
- `group`: 1 to 32 bytes of `[a-z0-9-]`. Consecutive widgets with the same group share one card. The card's title is the first widget's title; later titles become sub-headings. `pluginsdk.Grouped(group, widgets...)` sets it.

The host drops a widget title that equals the slot title or the plugin name, ignoring case, so do not repeat them. `host.section` gets a host-written label from the slot title.

## Text the host refuses

The host checks plugin text for bidi and C1 control characters, which can reorder or hide what an operator reads. What happens depends on where the text sits.

| Where the text is | What the host does |
|---|---|
| A widget title, a legacy or typed column label, typed cell text, a `kv` key, a status item name, a form submit or field label, a link text or link label | Refuses the whole widget and shows the refusal card in its place. |
| A row-column cell (text with bidi, C1 or C0 control characters, or an `href` over 512 bytes or not allowed) | Shows the empty cell, a dash. The column still works. |
| A `dashboard.stat` value, unit or hint with bidi, C1 or control characters, or a tile title with them | Does not show the tile. |
| An action label, `confirm` text or plugin name with bidi or C1 characters, in the confirmation dialog | Shows host fallback text instead (the action id or plugin id). |

## Returning nothing

A render with zero widgets means "omit me" (host_api 1.5; hosts apply it to every plugin):

| Slot | Zero widgets |
|---|---|
| `dashboard.panel`, `host.section`, `container.section`, `alert.section` | The whole wrapper is removed, header and label included. |
| `dashboard.stat` | No tile. |
| `nav.page` | A host-written empty state. |

A plugin that is not set up returns zero widgets with the state `unconfigured` through `HandleSlotState`; the page then reads "<plugin name> is not set up yet", with an "Open settings" link for admins. A slot with nothing to show does not return a sentence saying so.

## Internal links

A link, a table cell or a stat tile may point inside Trinetra with a host reference. The plugin never writes a path; the host builds it from this table and refuses any other form with the "this link was refused" card (host_api 1.5).

| Reference | Resolves to |
|---|---|
| `trinetra:settings` | The plugin's own Integrations page. |
| `trinetra:page/<slot_id>` | The plugin's own `nav.page` with that id, which must be declared. |
| `trinetra:page/<slot_id>?<key>=<value>` | The same page with one parameter. It reaches the handler as `context.params[key]`; `key` is `[a-z][a-z0-9_]{0,31}` and the value is 1 to 128 bytes of UTF-8 with no control, bidi or C1 characters. |
| `trinetra:core/monitoring` | Monitoring. |
| `trinetra:core/container?name=<n>` | Monitoring with that container's drawer open. |
| `trinetra:core/alerts` | Alerts. |
| `trinetra:core/alert?key=<k>` | Alert detail. |
| `trinetra:core/errors` | Errors. |
| `trinetra:core/error?id=<id>` | One error group. |
| `trinetra:core/host`, `trinetra:core/fleet`, `trinetra:core/history`, `trinetra:core/notifications` | Those pages. |

`pluginsdk.RefSettings`, `RefPage`, `RefPageParam` and `RefCore` build them. The host escapes query values and applies the fleet node prefix. Internal links open in the same tab and show no destination host. All targets are GET pages, and none changes state. External `https` links keep their 1.4 behaviour.

## Confirmation

Every action button on every surface (core rows, the drawer, plugin table rows, `action` and `form` widgets) opens one host dialog. It is a direct child of the page body, so no plugin content sits over it. The dialog is written by the host and shows:

1. What runs and on which target and node: "This runs `docker.control stop` on **web** (node **host1**)", or "This runs **Send now**" for other mutating actions.
2. "Requested by the plugin **<name> <version>** (verified)."
3. The action's `confirm` sentence, if any, under "The plugin says".
4. For a critical permission, the typed host name and the passkey step.
5. Cancel, and a button named for the act, such as "Stop web".

There is no "run it" checkbox: the button that names the verb and the target is the confirmation. A non-mutating action skips the confirmation and shows its result directly. The result appears in the same dialog: a host-written outcome line, the plugin's message, and any result widgets. Closing it refreshes the list or section that opened it. When the host refuses a target (for example a protected container), the dialog says so and offers no button.

## Error cards

Each slot renders on its own. If your handler returns an error, times out, panics or returns an invalid spec (unknown kind, a body that does not match its kind, a limit exceeded), that slot shows an error card with the reason and the rest of the page renders normally. Return an error rather than a half-filled widget.
