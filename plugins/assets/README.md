# Assets

Per-server notes, costs and renewal dates for Trinetra, with renewal alerts and a cost total per currency.

Permissions:

- `fleet.read`: reads the fleet roster to link items that are nodes to Fleet and to match the Cost column to nodes. On a node that is not a fleet master the roster is the node itself, so only an item named after this node is linked.
- `alerts.raise`: raises and resolves the renewal alerts.

## Items

One per line in the `items` setting, at most 200:

```
<node-or-name> [cost=<number><currency>/<month|year>] [renews=YYYY-MM-DD] [provider="<text>"] [note="<text>"]
```

```
web-1        cost=12.50EUR/month renews=2027-03-01 provider="Hetzner Cloud" note="primary, eu-central"
backup-nas   cost=$40/year       renews=2027-01-15
"Office DNS" cost=120SEK/year    renews=2027-06-30
```

- The first word is a node name or id from the fleet, or any label for something that is not a node. It is matched to a node ignoring case. Quote it if it has spaces.
- `cost`: the amount and a currency, written either side of the amount (`12.50EUR`, `EUR12.50`, `$5`), then `/month` or `/year`. The amount is at most 1000000000000 (a larger one is refused). The currency is a three-letter code (any case, shown upper case) or one symbol. A year is shown as a twelfth per month.
- `renews`: a date. Quote values with spaces: `provider="Hetzner Cloud"`.
- Names must differ after lower-casing and replacing anything other than letters and digits with `-` (`web.1` and `web-1` clash), because the name is part of the alert key.

Currencies are never converted. The page totals each one separately, and `$` and `USD` are different currencies because `$` could mean several dollars. Write the code if you want them together.

## Alerts

`renewal.<name>.due` is raised as a warning when the renewal date is `warn_days` (default 14) or fewer days away, and stays raised while the date is in the past, so an unchanged old date keeps nagging until you update it. It resolves when you move the date out, remove the date or the item. Days are counted by calendar date in UTC and checked every hour.

## Page

The Assets page has one table of all items: the name (linked to Fleet when it is a node), the cost as written, the renewal date, a status badge (overdue, due soon within `warn_days`, ok; empty with no renewal date) and the note. Below it the monthly and yearly cost per currency. A problem with the setting or with reading the fleet roster shows above the table. With no items the page shows the not-set-up notice.

The Fleet table gets a Cost column with each node's monthly cost, matched to the item by node name or id. Nodes without an item or without a cost stay empty.

## Build

```
trinetra-plugin build plugins/assets   # host platform, into plugins/assets/dist/assets
```

## Permissions

<!-- trinetra:permissions -->
- `fleet.read` (low): Lists fleet nodes so notes, costs and renewals can be matched to a server name.
- `alerts.raise` (medium): Raises a warning when a tracked renewal is due within the configured number of days.
<!-- /trinetra:permissions -->
