# Slots and widgets

A plugin never ships HTML or JavaScript. It declares slots in its manifest and answers `RenderSlot` calls with a list of widgets. `trinetra-web` renders them with its own templates, so styling, escaping and theming stay consistent.

## Slots

| Slot | Renders in | Who fills it |
|---|---|---|
| `settings.form` | The plugin's card on the Integrations page. | Host, from `config_schema`. |
| `alert.rules` | An "Alert rules" section on the plugin's page or settings. | Host, from `config_schema` properties with `x-section: alert.rules`. Rules are plugin config, evaluated by the plugin. |
| `nav.page` | A sidebar entry and a page of widgets. | Plugin. |
| `dashboard.panel` | An optional panel users can add to the dashboard. | Plugin. |
| `host.section` | A section on the host overview. | Plugin. |
| `container.section` | A section in the container drawer. `context.container` names the container. | Plugin. |
| `container.action` | A button in the container drawer header. Needs an action with the same id. | Plugin. |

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
| `stat` | `Stat(title, value, unit)`, `StatTone(w, tone)` | `value`, `unit`, `hint`, `tone` (`ok`, `warn`, `crit`). |
| `timeseries` | `Timeseries(title, unit, series...)`, `Series(metric, label)` | `series` list of `{metric, label}`, `range` (`1h`, `6h`, `24h`, `7d`; default `6h`), `unit`. The host draws it from the metric store; your plugin sends no points. A metric must be one of your own (`plugin.<your-id>.*`) or, for host metrics, needs `metrics.read`; another plugin's metric is refused. |
| `table` | `Table(title, columns, rows)` | `columns`, `rows` of strings; optional `row_actions` and `row_targets` (see [Table row actions](#table-row-actions)). |
| `kv` | `KV(title, items...)` | `items` of `{key, value}`. |
| `log` | `Log(title, lines)` | `lines` of text. |
| `text` | `Text(title, text)` | `text`, `format` (`plain` or `lite`, a sanitized subset). |
| `status` | `Status(title, items...)` | `items` of `{name, state, detail}`; state is `up`, `down` or `unknown`. |
| `action` | `Action(actionID, params)` | `action` id declared in the manifest, `params`. Renders a button. |
| `form` | `Form(title, actionID, submit, fields...)` | `action`, `fields`, `submit` label. Field types: `string`, `integer`, `number`, `boolean`, `enum`, `secret`. A form for an action that needs a click ticket may not have a field named `target`. |
| `link` | `Link(title, text, links...)` | `text`, `links` of `{label, url}`, 1 to 4 (host_api 1.4). Each renders as a button that opens in a new tab and shows the destination host. The URL must be `https`, at most 8,192 bytes, with a DNS host name (no IP address, at most 253 bytes) and no user name or password; a label is 1 to 80 bytes. Bidi and C1 control characters in a label or the text, and a URL the host's secret redactor would change, refuse the widget. |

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

## Error cards

Each slot renders on its own. If your handler returns an error, times out, panics or returns an invalid spec (unknown kind, a body that does not match its kind, a limit exceeded), that slot shows an error card with the reason and the rest of the page renders normally. Return an error rather than a half-filled widget.
