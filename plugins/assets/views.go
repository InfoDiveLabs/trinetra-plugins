package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func textOrEmpty(s string) protocol.Cell {
	if s == "" {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(s)
}

func statusCell(it Item, now time.Time, warn int) protocol.Cell {
	if !it.HasRenewal() {
		return pluginsdk.EmptyCell()
	}
	switch d := DaysUntil(it.Renews, now); {
	case d < 0:
		return pluginsdk.BadgeCell("overdue", "crit")
	case d <= warn:
		return pluginsdk.BadgeCell("due soon", "warn")
	}
	return pluginsdk.BadgeCell("ok", "ok")
}

// Page renders the nav page and its slot state: one typed table of items and the cost totals per currency.
// fleetErr is shown when the roster could not be read, and problems when lines of the setting were rejected.
func Page(items []Item, nodes []pluginsdk.NodeSummary, fleetErr string, problems []string, now time.Time, warn int) ([]pluginsdk.Widget, string) {
	var out []pluginsdk.Widget
	if len(problems) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Problems", joinErrs(problems))))
	}
	if len(items) == 0 {
		if len(out) == 0 {
			return nil, "unconfigured"
		}
		return out, ""
	}
	isNode := map[string]bool{}
	if fleetErr != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Fleet", "Node links are unavailable: the fleet roster could not be read ("+fleetErr+").")))
	} else {
		for _, n := range nodes {
			isNode[strings.ToLower(n.Name)] = true
			isNode[strings.ToLower(n.ID)] = true
		}
	}
	cols := []protocol.Column{
		{Label: "Item", Priority: "title"},
		{Label: "Cost", Align: "end", Mono: true},
		{Label: "Renews", Align: "end"},
		pluginsdk.Col("Status"),
		{Label: "Provider", Priority: "low"},
		{Label: "Note", Wrap: true, Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(items))
	for _, it := range items {
		name := pluginsdk.TextCell(it.Name)
		if isNode[strings.ToLower(it.Name)] {
			name = pluginsdk.LinkCell(it.Name, pluginsdk.RefCore("fleet"))
		}
		cost, renews := pluginsdk.EmptyCell(), pluginsdk.EmptyCell()
		if it.Cost != nil {
			cost = pluginsdk.TextCell(it.Cost.String())
		}
		if it.HasRenewal() {
			renews = pluginsdk.TextCell(it.Renews.Format("2006-01-02"))
		}
		cells = append(cells, []protocol.Cell{name, cost, renews, statusCell(it, now, warn), textOrEmpty(it.Provider), textOrEmpty(it.Note)})
	}
	group := []pluginsdk.Widget{pluginsdk.TypedTable("", cols, cells)}
	var kv []protocol.KV
	for _, t := range Totals(items) {
		kv = append(kv, protocol.KV{Key: t.Currency, Value: fmt.Sprintf("%.2f per month, %.2f per year", t.Monthly, t.Monthly*12)})
	}
	if len(kv) > 0 {
		group = append(group, pluginsdk.KV("Cost per currency (not converted)", kv...))
	}
	return append(out, pluginsdk.Grouped("assets", group...)...), ""
}
