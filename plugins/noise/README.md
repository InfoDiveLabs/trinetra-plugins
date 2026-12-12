# Noise

Noise reads the last 7 days of alert history and shows which alerts fire most, which flap, how fast they recover, and what would quiet them. It only suggests; it changes nothing.

Permissions:

- `alerts.read`: reads the alert history (fire and recover records) every 15 minutes.

Needs host API 1.5 and Trinetra 0.8.0-beta.3. No settings.

## Where it shows

- **Alerts list, Noise column**: "flapping" (badge) for alerts that flap, otherwise "N fires · 7d". Alerts with no history in the window show "no history".
- **Alert detail, Noise section**: fires in 7 days, median time to recover, share recovered within 2 minutes, and the suggestion.
- **Monitor > Noise**: one table, most fires first (up to 200 rows), each alert linking to its detail. Columns: Fires, Flapping, Median recovery, Under 2 min, Suggestion.

Definitions:

- **Fires**: fire records in the last 7 days. A second fire while the alert is already open is not counted.
- **Flapping**: 4 fire and recover cycles fit inside any one hour (first fire to fourth recover).
- **Median time to recover** and **Under 2 min**: over fires that recovered; open fires are left out and show nothing.

Recover records with no fire in the window are ignored. Records of kind `report` (sent with notify.send) are not alerts and are excluded.

## Suggestions

- **Raise the threshold**: shown when an alert fired at least 4 times and either flaps, fired 10 or more times, or half or more of its fires recovered within 2 minutes. When the fire text has the form `cpu = 96.3 ≥ threshold 95.0` (the text built-in cpu, mem, swap, temp and disk alerts use), the suggested value is the 95th percentile of the values at fire time, rounded up, and the sentence names the setting (`thresholds.cpu_pct`, `thresholds.mem_pct`, `thresholds.swap_pct`, `thresholds.temp_c`, `thresholds.disk_pct`). Otherwise the sentence is generic.
- **Add a for-duration**: shown when at least 4 fires recovered and 60% or more did so within 2 minutes. Built-in alerts have no for-duration setting. For fleet rules the sentence tells you to add a `for 5m` clause (the rule grammar requires at least `1m`); for the uptime plugin it names `down_after_runs`.
- **Silence during HH:00–HH:00**: shown when an alert fired at least 5 times and 70% or more of the fires fall inside a window of at most 3 hours of local clock time. The window may wrap past midnight. Hours use the time zone of the machine the plugin runs on.

## Limits

The host returns at most 1000 events per call. The plugin pages backwards through the 7 days, up to 20 pages (20000 events). If that cap is hit, or the history cannot be read, the plugin status turns degraded (the previous results stay on screen).

## Build

```
trinetra-plugin build plugins/noise   # host platform, into plugins/noise/dist/noise
```

## Permissions

<!-- trinetra:permissions -->
- `alerts.read` (low): Reads the last 7 days of alert history to find noisy and flapping alerts.
<!-- /trinetra:permissions -->
