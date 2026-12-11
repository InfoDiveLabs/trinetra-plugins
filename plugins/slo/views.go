package main

import (
	"fmt"
	"strings"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// objectivesWidgets is the page plus the slot state: unconfigured when nothing is set up.
func objectivesWidgets(objs []Objective, st map[string]ObjState, notes []string) ([]pluginsdk.Widget, string) {
	ws := ObjectivesPage(objs, st, notes)
	if len(ws) == 0 {
		return nil, "unconfigured"
	}
	return ws, ""
}

func stateBadge(s ObjState) protocol.Cell {
	t := stateText(s)
	tone := "muted"
	switch {
	case s.Err != "", s.Fast, s.Verdict.Remaining < 0 && s.Verdict.HasBudget:
		tone = "crit"
	case s.Slow:
		tone = "warn"
	case t == "ok":
		tone = "ok"
	}
	return pluginsdk.BadgeCell(t, tone)
}

func budgetCell(s ObjState) protocol.Cell {
	v := s.Verdict
	if s.Err != "" || s.Waiting || !v.HasBudget {
		return pluginsdk.EmptyCell()
	}
	tone := "ok"
	switch {
	case s.Fast, v.Remaining < 0:
		tone = "crit"
	case s.Slow:
		tone = "warn"
	}
	return pluginsdk.MeterCell(fmt.Sprintf("%.1f%%", v.Remaining), min(max(v.Remaining/100, 0), 1), tone)
}

// ObjectivesPage renders the nav page: problems, one typed objectives table and a budget chart.
func ObjectivesPage(objs []Objective, st map[string]ObjState, notes []string) []pluginsdk.Widget {
	var out []pluginsdk.Widget
	if len(notes) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Settings problems", joinErrs(notes))))
	}
	if len(objs) == 0 {
		return out
	}
	cols := []pluginsdk.Column{
		{Label: "Objective", Priority: "title"},
		{Label: "Target", Align: "end"},
		{Label: "Current", Align: "end"},
		{Label: "Budget left"},
		{Label: "State"},
	}
	cells := make([][]protocol.Cell, 0, len(objs))
	var series []pluginsdk.SeriesRef
	var errLines []string
	for _, o := range objs {
		s := st[o.Name]
		cur := pluginsdk.EmptyCell()
		if s.Err == "" && !s.Waiting && s.Verdict.HasBudget {
			cur = pluginsdk.TextCell(fmt.Sprintf("%.3f%%", s.Verdict.GoodPct))
		}
		if s.Err != "" {
			errLines = append(errLines, o.Name+": "+s.Err)
		}
		target := pluginsdk.TextCell(fmt.Sprintf("%g%% over %s", o.Target, windowText(o.Window)))
		cells = append(cells, []protocol.Cell{pluginsdk.TextCell(o.Name), target, cur, budgetCell(s), stateBadge(s)})
		if len(series) < pluginsdk.MaxSeriesPerChart {
			series = append(series, pluginsdk.Series(fmt.Sprintf(budgetSeriesFmt, o.Name), o.Name))
		}
	}
	out = append(out, pluginsdk.TypedTable("Objectives", cols, cells))
	if len(errLines) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Series errors", strings.Join(errLines, "\n"))))
	}
	return append(out, pluginsdk.Timeseries("Error budget remaining", "%", series...))
}

func stateText(s ObjState) string {
	switch {
	case s.Err != "":
		return "error"
	case s.Waiting && s.Wait != "":
		return s.Wait
	case s.Waiting:
		return waitUnknown
	case !s.Checked:
		return "waiting for first run"
	case !s.Verdict.HasBudget && s.Checks:
		return waitFirst
	case !s.Verdict.HasBudget:
		return "no data"
	case s.Fast:
		return "fast burn"
	case s.Slow:
		return "slow burn"
	case s.Verdict.Remaining < 0:
		return "budget spent"
	}
	if s.Short {
		return statusShort
	}
	return "ok"
}
