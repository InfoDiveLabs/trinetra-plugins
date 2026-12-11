package main

import (
	"fmt"
	"math"
	"sort"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var emptyHint = fmt.Sprintf("Forecasts appear after %d hours of data.", minPoints)

func daysText(d float64) string {
	switch {
	case d < 1:
		h := math.Max(1, d*24)
		return fmt.Sprintf("%.0f %s", h, hoursUnit(h))
	case d < 10:
		return fmt.Sprintf("%.1f days", d)
	}
	return fmt.Sprintf("%.0f days", d)
}

func hoursUnit(h float64) string {
	if fmt.Sprintf("%.0f", h) == "1" {
		return "hour"
	}
	return "hours"
}

func snapshotFailure(snapErr string) pluginsdk.Widget {
	return pluginsdk.Compact(pluginsdk.Text("History unavailable", "Could not read the host snapshot: "+snapErr+". It is retried every 15 minutes."))
}

func stateText(r Row) string {
	switch {
	case r.Err != "":
		return "history unavailable"
	case r.F.State == stateSteady:
		return "steady"
	case r.F.State == stateTooFew:
		return "not enough data"
	case r.F.State == stateStale:
		return "no recent data"
	}
	return ""
}

func nowCell(r Row, warn float64) protocol.Cell {
	if r.Err != "" || r.F.Now <= 0 {
		return pluginsdk.EmptyCell()
	}
	tone := ""
	switch {
	case r.F.State == stateFilling && r.F.Days <= critDays:
		tone = "crit"
	case r.F.State == stateFilling && r.F.Days <= warn:
		tone = "warn"
	}
	return pluginsdk.MeterCell(fmt.Sprintf("%.1f%%", r.F.Now), min(max(r.F.Now/100, 0), 1), tone)
}

func daysTone(days, warn float64) string {
	switch {
	case days <= critDays:
		return "crit"
	case days <= warn:
		return "warn"
	}
	return ""
}

func trendCell(r Row) protocol.Cell {
	if r.Err != "" || (r.F.State != stateFilling && r.F.State != stateSteady) {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(fmt.Sprintf("%+.2f%%/day", r.F.PerDay))
}

func fullInCell(r Row, warn float64) protocol.Cell {
	switch {
	case r.Err != "":
		c := pluginsdk.TextCell(stateText(r))
		c.Tone = "warn"
		return c
	case r.F.State == stateFilling:
		c := pluginsdk.TextCell(daysText(r.F.Days))
		c.Tone = daysTone(r.F.Days, warn)
		return c
	case r.F.State == stateSteady:
		c := pluginsdk.TextCell(stateText(r))
		c.Tone = "muted"
		return c
	case r.F.State == stateStale:
		c := pluginsdk.TextCell(stateText(r))
		c.Tone = "muted"
		return c
	}
	return pluginsdk.EmptyCell()
}

func readFailures(rows []Row) (pluginsdk.Widget, bool) {
	n := 0
	for _, r := range rows {
		if r.Err != "" {
			n++
		}
	}
	if n == 0 {
		return pluginsdk.Widget{}, false
	}
	noun := "resources"
	if n == 1 {
		noun = "resource"
	}
	return pluginsdk.Compact(pluginsdk.Text("History unavailable", fmt.Sprintf("Could not read history for %d %s.", n, noun))), true
}

// CapacityPage renders the nav page: one table row per resource.
func CapacityPage(rows []Row, warn float64, snapErr string) []pluginsdk.Widget {
	if len(rows) == 0 {
		if snapErr != "" {
			return []pluginsdk.Widget{snapshotFailure(snapErr)}
		}
		return []pluginsdk.Widget{pluginsdk.Compact(pluginsdk.Text("No data yet", emptyHint))}
	}
	sorted := append([]Row(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		af, bf := a.F.State == stateFilling && a.Err == "", b.F.State == stateFilling && b.Err == ""
		if af != bf {
			return af
		}
		return af && a.F.Days < b.F.Days
	})
	cols := []pluginsdk.Column{
		{Label: "Resource", Priority: "title"},
		{Label: "Now"},
		{Label: "Trend", Align: "end"},
		{Label: "Full in", Align: "end"},
	}
	cells := make([][]protocol.Cell, 0, len(sorted))
	for _, r := range sorted {
		cells = append(cells, []protocol.Cell{pluginsdk.TextCell(r.Label), nowCell(r, warn), trendCell(r), fullInCell(r, warn)})
	}
	note := fmt.Sprintf("Trend is the median growth over the last 7 days, ignoring history before the last drop of 5 points or more. A warning is raised within %.0f days of full, critical within 3.", warn)
	var ws []pluginsdk.Widget
	if snapErr != "" {
		ws = append(ws, snapshotFailure(snapErr))
	}
	if w, ok := readFailures(rows); ok {
		ws = append(ws, w)
	}
	ws = append(ws, pluginsdk.TypedTable("Resources", cols, cells), pluginsdk.Compact(pluginsdk.Text("How to read this", note)))
	return pluginsdk.Grouped("capacity", ws...)
}

// Overview renders the dashboard panel: the soonest resource to fill and the days-to-full graph.
func Overview(rows []Row, warn float64, snapErr string) []pluginsdk.Widget {
	if len(rows) == 0 {
		if snapErr != "" {
			return []pluginsdk.Widget{snapshotFailure(snapErr)}
		}
		return nil
	}
	var soonest *Row
	var series []pluginsdk.SeriesRef
	steady := false
	for i := range rows {
		r := &rows[i]
		if r.Err == "" && r.F.State == stateSteady {
			steady = true
		}
		if r.Err != "" || r.F.State != stateFilling {
			continue
		}
		if soonest == nil || r.F.Days < soonest.F.Days {
			soonest = r
		}
		if len(series) < pluginsdk.MaxSeriesPerChart {
			series = append(series, pluginsdk.Series(r.Name+".days_to_full", r.Label))
		}
	}
	fail, failed := readFailures(rows)
	if soonest == nil {
		var out []pluginsdk.Widget
		switch {
		case failed:
			out = append(out, fail)
		case steady:
			out = append(out, pluginsdk.Compact(pluginsdk.Text("Next to fill", "No resource is filling up.")))
		default:
			out = append(out, pluginsdk.Compact(pluginsdk.Text("Next to fill", emptyHint)))
		}
		if snapErr != "" {
			out = append(out, snapshotFailure(snapErr))
		}
		return out
	}
	tone := "ok"
	switch daysTone(soonest.F.Days, warn) {
	case "crit":
		tone = "crit"
	case "warn":
		tone = "warn"
	}
	val, unit := fmt.Sprintf("%.0f", soonest.F.Days), "days"
	switch d := soonest.F.Days; {
	case d < 1:
		h := math.Max(1, d*24)
		val, unit = fmt.Sprintf("%.0f", h), hoursUnit(h)
	case d < 10:
		val = fmt.Sprintf("%.1f", d)
	}
	out := []pluginsdk.Widget{
		pluginsdk.StatTone(pluginsdk.Stat("Next to fill: "+soonest.Label, val, unit), tone),
		pluginsdk.Timeseries("Days to full", "days", series...),
	}
	if failed {
		out = append(out, fail)
	}
	if snapErr != "" {
		out = append(out, snapshotFailure(snapErr))
	}
	return out
}
