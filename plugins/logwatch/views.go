package main

import (
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func isLiteral(glob string) bool { return !strings.ContainsAny(glob, `*?[\`) }

func globMatchesAny(glob string, names []string) bool {
	for _, n := range names {
		if ok, _ := path.Match(glob, n); ok {
			return true
		}
	}
	return false
}

func containerCell(r Rule, v view) protocol.Cell {
	if isLiteral(r.Container) && v.listed && globMatchesAny(r.Container, v.running) {
		return pluginsdk.LinkCell(r.Container, pluginsdk.RefCore("container", "name", r.Container))
	}
	return pluginsdk.TextCell(r.Container)
}

func stateCell(r Rule, v view, firing bool) protocol.Cell {
	switch {
	case firing:
		return pluginsdk.BadgeCell("firing", "crit")
	case !v.listed:
		return pluginsdk.BadgeCell("unknown", "muted")
	case !globMatchesAny(r.Container, v.running):
		return pluginsdk.BadgeCell("no matching container", "muted")
	}
	return pluginsdk.BadgeCell("quiet", "ok")
}

// RulesPage renders the nav page and its slot state: one table row per rule.
func RulesPage(v view) ([]pluginsdk.Widget, string) {
	var out []pluginsdk.Widget
	if len(v.notes) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Problems", strings.Join(v.notes, "\n"))))
	}
	if len(v.rules) == 0 {
		if len(out) == 0 {
			return nil, "unconfigured"
		}
		return out, ""
	}
	last := map[string]time.Time{}
	for _, a := range v.actives {
		if a.Last.After(last[a.Rule]) {
			last[a.Rule] = a.Last
		}
	}
	cols := []protocol.Column{
		{Label: "Rule", Priority: "title"},
		pluginsdk.Col("Container"),
		pluginsdk.Col("State"),
		{Label: "Matches", Align: "end"},
		{Label: "Last match", Align: "end"},
		{Label: "Pattern", Mono: true, Wrap: true, Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(v.rules))
	for _, r := range v.rules {
		_, firing := last[r.Name]
		matches, lastCell := pluginsdk.EmptyCell(), pluginsdk.EmptyCell()
		if !v.lastPoll.IsZero() {
			matches = pluginsdk.TextCell(strconv.Itoa(v.counts[r.Name]))
		}
		if firing {
			lastCell = pluginsdk.TextCell(last[r.Name].UTC().Format("15:04:05 UTC"))
		}
		cells = append(cells, []protocol.Cell{
			pluginsdk.TextCell(r.Name), containerCell(r, v), stateCell(r, v, firing),
			matches, lastCell, pluginsdk.TextCell(r.MatchSrc),
		})
	}
	out = append(out, pluginsdk.TypedTable("Rules", cols, cells))
	if len(last) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Link("See firing alerts", "", protocol.Link{Label: "Alerts", URL: pluginsdk.RefCore("alerts")})))
	}
	return out, ""
}
