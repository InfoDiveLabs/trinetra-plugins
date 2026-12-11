package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const maxRows = 200

func duration(sec int64) string {
	switch {
	case sec < 60:
		return fmt.Sprintf("%ds", sec)
	case sec < 3600:
		return fmt.Sprintf("%dm %ds", sec/60, sec%60)
	case sec < 86400:
		return fmt.Sprintf("%dh %dm", sec/3600, sec%3600/60)
	}
	return fmt.Sprintf("%dd %dh", sec/86400, sec%86400/3600)
}

// sectionWidgets is the Alerts detail section for one alert key.
func sectionWidgets(s alertStat, ok bool) []pluginsdk.Widget {
	if !ok {
		return nil
	}
	items := []protocol.KV{{Key: "Fires (7d)", Value: fmt.Sprint(s.Fires)}}
	if s.Cycles > 0 {
		items = append(items,
			protocol.KV{Key: "Median time to recover", Value: duration(s.MedianTTR)},
			protocol.KV{Key: "Recover within 2 min", Value: fmt.Sprintf("%.0f%%", s.FastShare*100)})
	}
	out := []pluginsdk.Widget{pluginsdk.KV("Last 7 days", items...)}
	if len(s.Suggestions) > 0 {
		out = append(out, pluginsdk.Text("Suggestion", strings.Join(s.Suggestions, " ")))
	}
	return out
}

// pageWidgets is the suggestions page: notes about the data, then one table with a row per alert key, most fires first.
func pageWidgets(res result, problem string) []pluginsdk.Widget {
	var out []pluginsdk.Widget
	if problem != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Alert history unavailable", strings.ToUpper(problem[:1])+problem[1:]+". It is retried every 15 minutes.")))
	}
	stats := res.stats
	if res.loaded && res.truncated {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("History cut off", fmt.Sprintf("Only alerts since %s are counted: the history stops at %d events.", time.Unix(res.oldest, 0).UTC().Format("2 Jan 15:04 UTC"), maxPages*pageSize))))
	}
	if len(stats) == 0 {
		if res.loaded {
			out = append(out, pluginsdk.Compact(pluginsdk.Text("", "No alerts fired in the last 7 days.")))
		}
		return out
	}
	cols := []protocol.Column{
		{Label: "Alert", Priority: "title"},
		{Label: "Fires", Align: "end"},
		{Label: "Flapping"},
		{Label: "Median recovery", Align: "end"},
		{Label: "Under 2 min", Align: "end"},
		{Label: "Suggestion", Wrap: true, Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(stats))
	for _, s := range stats {
		if len(cells) == maxRows {
			break
		}
		flap, ttr, fast, sug := pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell()
		if s.Flapping {
			flap = pluginsdk.BadgeCell("flapping", "warn")
		}
		if s.Cycles > 0 {
			ttr = pluginsdk.TextCell(duration(s.MedianTTR))
			fast = pluginsdk.TextCell(fmt.Sprintf("%.0f%%", s.FastShare*100))
		}
		if len(s.Suggestions) > 0 {
			sug = pluginsdk.TextCell(strings.Join(s.Suggestions, " "))
		}
		cells = append(cells, []protocol.Cell{
			pluginsdk.LinkCell(s.Key, pluginsdk.RefCore("alert", "key", s.Key)),
			pluginsdk.TextCell(fmt.Sprint(s.Fires)), flap, ttr, fast, sug,
		})
	}
	out = append(out, pluginsdk.TypedTable("Last 7 days, most fires first", cols, cells))
	if n := len(stats) - maxRows; n > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("", fmt.Sprintf("%d more %s with fewer fires are not shown.", n, plural(n, "alert", "alerts")))))
	}
	return out
}
