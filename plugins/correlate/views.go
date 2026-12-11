package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
)

const stuckAfter = 2 * 60

const pendingHint = "A report is prepared about 5 minutes after an alert fires."

func clock(ts int64) string { return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04:05 UTC") }

func num(f float64) string { return fmt.Sprintf("%.4g", f) }

// alertSection returns the widgets for one alert key: its newest report, a pending note, or nothing.
func (a *app) alertSection(key string) []pluginsdk.Widget {
	if key == "" {
		return nil
	}
	a.mu.Lock()
	for _, p := range a.pending {
		if p.alert.Key == key {
			problem := a.problems["analysis"]
			a.mu.Unlock()
			if problem != "" && a.now().Unix() > p.due+stuckAfter {
				return []pluginsdk.Widget{pluginsdk.Compact(pluginsdk.Text("Report", "The report could not be built: "+strings.TrimPrefix(problem, "analysis: ")+". It is retried every minute."))}
			}
			return []pluginsdk.Widget{pluginsdk.Compact(pluginsdk.Text("Report", pendingHint))}
		}
	}
	a.mu.Unlock()
	for _, r := range a.reports.All() {
		if r.Key == key {
			return sectionWidgets(&r)
		}
	}
	return nil
}

// sectionWidgets renders a report as a top-movers table, charts and the container changes.
func sectionWidgets(r *Report) []pluginsdk.Widget {
	var out []pluginsdk.Widget
	if len(r.Movers) > 0 {
		cols := []pluginsdk.Column{
			{Label: "Series", Priority: "title"},
			{Label: "Before", Align: "end"},
			{Label: "After", Align: "end"},
			{Label: "Change", Align: "end"},
		}
		var cells [][]pluginsdk.Cell
		var charts []pluginsdk.Widget
		for i, m := range r.Movers {
			if i == shownMovers {
				break
			}
			change := pluginsdk.BadgeCell(fmt.Sprintf("↑ %.1fσ", math.Abs(m.Z)), "warn")
			if m.Peak < m.Baseline {
				change = pluginsdk.BadgeCell(fmt.Sprintf("↓ %.1fσ", math.Abs(m.Z)), "warn")
			}
			cells = append(cells, []pluginsdk.Cell{pluginsdk.TextCell(m.Metric), pluginsdk.TextCell(num(m.Baseline)), pluginsdk.TextCell(num(m.Peak)), change})
			if i < shownCharts {
				charts = append(charts, pluginsdk.Timeseries(m.Metric, "", pluginsdk.SeriesRef{Metric: m.Metric, Label: m.Metric}))
			}
		}
		out = append(out, pluginsdk.TypedTable("Top movers", cols, cells))
		out = append(out, pluginsdk.Grouped("charts", charts...)...)
	}
	if len(r.Events) > 0 {
		cols := []pluginsdk.Column{{Label: "Time", Mono: true}, {Label: "Container", Priority: "title"}, {Label: "Change", Wrap: true}}
		cells := make([][]pluginsdk.Cell, 0, len(r.Events))
		for i := len(r.Events) - 1; i >= 0; i-- {
			e := r.Events[i]
			cells = append(cells, []pluginsdk.Cell{pluginsdk.TextCell(time.Unix(e.At, 0).UTC().Format("15:04:05")), pluginsdk.TextCell(e.Name), pluginsdk.TextCell(e.What)})
		}
		out = append(out, pluginsdk.TypedTable("Container changes", cols, cells))
	}
	note := ""
	if len(out) == 0 {
		note = "Fired " + clock(r.Fired) + ". Nothing moved by 3 or more robust deviations, and no container changed."
	}
	if r.Skipped > 0 || r.Failed > 0 {
		note = strings.TrimSpace(note + fmt.Sprintf(" %d left out by the %d series limit, %d could not be read.", r.Skipped, maxSeries, r.Failed))
	}
	if note != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Report", note)))
	}
	return out
}
