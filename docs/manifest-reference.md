# Manifest reference

Every plugin ships a `plugin.json`. It is decoded strictly: unknown fields, trailing bytes and files over 256 KiB are rejected. `trinetra-plugin build` fills in `binaries` at build time, so the checked-in manifest keeps `"binaries": []`. `trinetra-plugin check` accepts that; `trinetra plugin install` and `trinetra plugin dev` need the filled-in copy that `build` writes to `dist/<id>/`.

## Top-level fields

| Field | Required | Rule |
|---|---|---|
| `schema` | yes | Must be `1`. |
| `id` | yes | `^[a-z][a-z0-9-]{1,31}$`. Also names the binary `trinetra-plugin-<id>` and namespaces metrics and alert keys. |
| `name` | yes | 1-64 characters. |
| `version` | yes | Semantic version, for example `0.1.0`. |
| `publisher` | yes | 1-64 characters. |
| `description` | no | At most 280 characters; the registry requires 1 to 160. |
| `license` | registry | SPDX identifier such as `Apache-2.0`. |
| `homepage` | no | Must start with `https://`. The registry requires it and expects it to link to the plugin source. |
| `host_api` | yes | Semver range of the host API you need, for example `^1.0`. Anything that uses a 1.1 feature, such as `contributes.channels`, needs `^1.1`; `provides`, `requires` and the permissions `logs.files`, `net.icmp` and `resources.raise` need `^1.2`. Every slot added in 1.5, the slot fields `order`, `section`, `icon`, `action`, `states` and `align`, and the permissions `systemd.read` and `proc.read` need `^1.5`. An incompatible range is refused at install time. |
| `min_trinetra` | no | Oldest Trinetra version that can run the plugin. The first-party plugins that use host_api 1.5 set `0.8.0-beta.3`. |
| `permissions` | yes | List from the [permission vocabulary](permissions.md). No duplicates; reserved names are refused. |
| `permission_reasons` | registry | Map from each declared permission to one sentence saying why the plugin needs it. Shown on the consent screens and written into the README by `trinetra-plugin fmt`. Optional for a local install, required for every permission in the registry. It is consent text only: it never excuses an unused permission. |
| `binaries` | yes | One entry per platform: `os` (`linux` or `darwin`), `arch` (`amd64`, `arm64`, `arm`), `sha256` (64 lowercase hex characters), `size` (positive). Filled in by `trinetra-plugin build`. |
| `config_schema` | no | Settings, see below. |
| `contributes` | no | Slots, actions and files, see below. |
| `provides` | no | Capabilities this plugin offers other plugins, as `name@major` (at most 8), each with a contract file in `contracts/`. See [Capabilities](capabilities.md). Needs `^1.2`. |
| `requires` | no | Capabilities this plugin uses, as `{"capability": "name@major", "optional": true}` (at most 16). `name@major.minor` sets a minimum contract minor. Mandatory unless `optional`. A plugin cannot require what it provides. Needs `^1.2`. |
| `contracts` | filled in | Map from each `provides` entry to the sha256 of its contract. Filled in by `trinetra-plugin build` like `binaries`, so keep it out of the source `plugin.json`. The host refuses a package whose contract files do not match. |
| `log_files` | with `logs.files` | 1 to 8 absolute log file patterns, see [permissions](permissions.md). |
| `resources` | with `resources.raise` | `{"memory": "1G", "cpu": "200%", "tasks": 256}`; each field optional, see [permissions](permissions.md). |
| `scope` | with an action permission | Map from permission name to what the plugin asks for within it, see [Scope](#scope). Needs `^1.3`. |
| `activation` | no | `always` (default), `on-slot` or `on-event`. Validated but not acted on yet: every enabled plugin is started and kept running. |

## Scope

`scope` maps a permission to what the plugin asks for inside it. Every permission uses the same shape, and every field is optional:

```json
"scope": {
  "docker.control": {"verbs": ["restart", "stop"], "unattended": true}
}
```

| Field | Meaning |
|---|---|
| `verbs` | Verbs the plugin may use. Must be a subset of the permission's verbs. |
| `flags` | Optional extras, such as `cmdline` for `proc.read`. Must be known for the permission. |
| `names` | Names the permission needs, such as units for `logs.journal` or certificate patterns for `certs.read`. Validated per permission. |
| `unattended` | Ask for unattended use. Shown on the consent screen as its own line. |

A permission that has verbs or names needs a scope entry. A scope for a permission the manifest does not list is refused, and so is a `targets` field: the admin picks targets (which containers, units and so on) at enable time. See [Permissions](permissions.md#targets).

A scope that widens in an update (a new verb, flag, name or the unattended flag) needs consent again.

## `config_schema`

A JSON Schema subset. The root is `{"type": "object", "properties": {...}}` with at most 64 properties. Property names match `^[a-z][a-z0-9_]{0,63}$`. The host validates saved values against it, applies defaults, and hands the plugin the result; plugins also get a `ValidateConfig` call for rules a schema cannot express.

Top-level keys:

| Key | Meaning |
|---|---|
| `required` | Property names that must have a value (after defaults). |
| `x-order` | Property names in display order; the rest follow alphabetically. |

Property keys:

| Key | Applies to | Meaning |
|---|---|---|
| `type` | all | `string`, `integer`, `number`, `boolean` or `array`. |
| `title` | all | Label in the settings form. Required for every property. |
| `description` | all | Help text under the field. Required for every property. |
| `default` | all | JSON value of the declared type. |
| `format` | string | `secret` (write-only, never echoed back to the UI) or `duration` (for example `30s`). |
| `enum` | string | Up to 64 allowed values. Cannot be combined with `format`. |
| `pattern` | string | Regular expression the whole value must match (it is anchored for you). |
| `minimum`, `maximum` | integer, number, duration | Inclusive bounds. For a `duration` they are in seconds (`"minimum": 10` means at least `10s`). |
| `maxItems` | array | At most 200. |
| `items` | array | Must be `{"type": "string"}`. |
| `x-section` | all | Where the field renders: `settings.form` (default) or `alert.rules`. |

String values are capped at 4096 bytes.

## `contributes`

### `slots`

Each entry fills one place in the UI. See [Slots and widgets](slots-and-widgets.md).

| Field | Rule |
|---|---|
| `slot` | One of the v1 slots. |
| `id` | `^[a-z][a-z0-9-]{0,31}$`, unique per slot. Passed to your handler as `slot_id`. |
| `title` | 1-64 characters. |
| `min_role` | Optional: `viewer`, `responder` or `admin`. Users below it do not see the slot. Empty means everyone who can sign in. |
| `order` | Optional, 0 to 999; 0 means 500. The sort key wherever the host lists offers: `order`, then plugin id, then slot id. Needs `^1.5`. |
| `section` | `nav.page` only: `monitor`, `settings` or `plugins` (default). The sidebar heading the entry sits under. Needs `^1.5`. |
| `icon` | `nav.page` only: a name from the host's nav icon set, `^[a-z][a-z0-9-]{0,31}$`. An unknown name is not an error; the host falls back to `plug`. Needs `^1.5`. |
| `action` | `*.action` slots only: the id of a declared action. Defaults to the slot `id`. Needs `^1.5`. |
| `states` | `*.action` slots only: up to 8 row states, each 1 to 32 characters of `[a-z0-9-]`, none twice. The button shows only for a row in one of them. Empty means every state. Needs `^1.5`. |
| `align` | `*.column` slots only: `start` (default), `end` or `center`. The column header is the slot `title`. Needs `^1.5`. |

A field set on a slot it does not apply to is refused.

The 1.5 slots are `node.action`, `alert.action`, `error.action`, `container.column`, `service.column`, `process.column`, `node.column`, `alert.column`, `error.column`, `alert.section` and `dashboard.stat`. A `*.action` slot must name a declared action. A ticketed action (one whose permission needs a click ticket, such as `docker.control`) may be attached only to `container.action`, and on a 1.5 manifest its permission must act on containers. The read permission each column slot needs is in [Row columns](slots-and-widgets.md#row-columns).

Limits per plugin:

| Limit | Value |
|---|---|
| Row-action slots per object (`container`, `node`, `alert`, `error`) | 8 |
| Column slots per object | 2 |
| `alert.section` slots | 2 |
| `dashboard.stat` slots | 2 |

Every `*.action`, `*.column`, `alert.section` and `dashboard.stat` slot, every `container.section` and `host.section`, and a `nav.page` under `monitor` or `settings` is a placement the admin consents to; see [Permissions](permissions.md#placements).

`settings.form` and `alert.rules` are rendered by the host from `config_schema`, so the schema must contain at least one property in that section. A `*.action` slot needs the action named by its `action` field, or an action with the same `id` when `action` is empty.

### `actions`

Buttons and forms invoke actions. Role and permission are enforced from this declaration, never from what a widget claims.

| Field | Rule |
|---|---|
| `id` | Same pattern as a slot id. |
| `label` | 1-40 characters. |
| `confirm` | Optional, at most 160 characters. Shown in the host dialog under "The plugin says" before a mutating action runs. |
| `min_role` | Required: `viewer`, `responder` or `admin`. |
| `permission` | Optional permission the plugin must hold. |
| `verb` | Only for a permission that needs a click ticket. One of the permission's verbs, and it must be in the plugin's `scope` for that permission. Refused for any other permission. The host binds the click's ticket to it. Such an action also needs `min_role` `admin` and `mutating` true. |
| `mutating` | When true the call needs confirmation and is written to the web audit log. |

### `files`

Downloads the web UI serves for the plugin, stored at `files/<name>` in the package. They are sent as attachments with a fixed content type and `nosniff`.

| Field | Rule |
|---|---|
| `name` | `^[a-z0-9][a-z0-9._-]{0,63}$`, unique. |
| `title` | Link text. |
| `content_type` | `application/json` or `text/plain`. |

### `channels`

Alert channel kinds the plugin delivers to. Declaring any needs the `alerts.deliver` permission. Operators add a channel of type `plugin:<plugin id>/<kind>` in the web UI (Notifications) or with `trinetra channel add <name> --type plugin:<id>/<kind>`; `trinetra channel types` lists what is available.

| Field | Rule |
|---|---|
| `kind` | `^[a-z][a-z0-9-]{1,31}$`, unique in the plugin. At most 8 kinds. |
| `title` | 1-64 characters, shown in the channel type list. |
| `fields` | Up to 8 settings the operator fills in: `key` (`^[a-z][a-z0-9_]{0,63}$`), `title` (1-64 characters), and optional `secret` (masked in the UI), `required` and `description` (at most 200 characters). |

## `meta.json`

Next to `plugin.json`, each registry plugin has a `meta.json`. It is registry bookkeeping: it is not packaged, not hashed and not signed, and hosts never see it.

```json
{"origin": "community", "maintainers": ["janedoe"], "security_contact": "https://github.com/InfoDiveLabs/trinetra-plugins/security/advisories/new"}
```

| Field | Rule |
|---|---|
| `origin` | `first-party` or `community`. `first-party` if and only if `publisher` is `InfoDiveLabs`; that publisher is reserved. |
| `maintainers` | At least one GitHub login. They review changes to the plugin through the generated `.github/CODEOWNERS`. |
| `security_contact` | An `https://` URL or an email address for security reports. |

## Example

The `prometheus` plugin's manifest, trimmed:

```json
{
  "schema": 1,
  "id": "prometheus",
  "name": "Prometheus exporter",
  "version": "0.1.0",
  "publisher": "InfoDiveLabs",
  "host_api": "^1.0",
  "permissions": ["metrics.read", "net.listen", "fleet.read"],
  "binaries": [],
  "config_schema": {
    "type": "object",
    "properties": {
      "listen": {"type": "string", "title": "Listen address", "pattern": "^[A-Za-z0-9.:\\[\\]-]*:[0-9]{1,5}$", "default": "127.0.0.1:9469"},
      "bearer_token": {"type": "string", "format": "secret", "title": "Bearer token"},
      "include_fleet": {"type": "boolean", "title": "Include fleet nodes", "default": false}
    },
    "x-order": ["listen", "bearer_token", "include_fleet"]
  },
  "contributes": {
    "slots": [{"slot": "settings.form", "id": "settings", "title": "Prometheus exporter", "min_role": "admin"}],
    "files": [{"name": "grafana-dashboard.json", "title": "Grafana dashboard", "content_type": "application/json"}]
  }
}
```
