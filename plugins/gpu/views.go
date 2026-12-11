package main

import (
	"fmt"
	"strings"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// View is what the slots render: the latest GPUs and notes about problems and limits.
type View struct {
	GPUs  []GPU
	Total int
	Errs  []string
	Notes []string
}

func clamp01(f float64) float64 { return min(max(f, 0), 1) }

func utilCell(p *float64) protocol.Cell {
	if p == nil {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.MeterCell(fmt.Sprintf("%.0f%%", *p), clamp01(*p/100), "")
}

func memCell(g GPU) protocol.Cell {
	p, ok := g.MemPct()
	if !ok {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.MeterCell(fmt.Sprintf("%.0f%% (%.0f of %.0f MB)", p, *g.MemUsedMB, *g.MemTotalMB), clamp01(p/100), "")
}

func readingCell(p *float64, f, u, tone string) protocol.Cell {
	if p == nil {
		return pluginsdk.EmptyCell()
	}
	c := pluginsdk.TextCell(fmt.Sprintf(f, *p) + u)
	c.Tone = tone
	return c
}

func notesWidget(v View) []pluginsdk.Widget {
	var out []pluginsdk.Widget
	if len(v.Errs) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Problems", strings.Join(v.Errs, "\n"))))
	}
	if len(v.Notes) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Notes", strings.Join(v.Notes, "\n"))))
	}
	return out
}

func chart(title, unitName, metric string, gpus []GPU, has func(GPU) bool) pluginsdk.Widget {
	var refs []pluginsdk.SeriesRef
	for _, g := range gpus {
		if len(refs) == pluginsdk.MaxSeriesPerChart {
			break
		}
		if has(g) {
			refs = append(refs, pluginsdk.Series("gpu."+g.ID+"."+metric, g.ID))
		}
	}
	return pluginsdk.Timeseries(title, unitName, refs...)
}

// sectionWidgets renders the host overview section; with no GPU it is empty.
func sectionWidgets(v View, warn float64) []pluginsdk.Widget {
	out := notesWidget(v)
	if len(v.GPUs) == 0 {
		return out
	}
	cols := []pluginsdk.Column{
		{Label: "GPU", Priority: "title"},
		{Label: "Name", Priority: "low"},
		{Label: "Utilisation"},
		{Label: "Memory"},
		{Label: "Temperature", Align: "end"},
		{Label: "Power", Align: "end"},
		{Label: "Frequency", Align: "end", Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(v.GPUs))
	for _, g := range v.GPUs {
		tone := ""
		if g.TempC != nil && *g.TempC >= warn {
			tone = "warn"
		}
		name := pluginsdk.EmptyCell()
		if g.Name != "" {
			name = pluginsdk.TextCell(g.Name)
		}
		cells = append(cells, []protocol.Cell{pluginsdk.TextCell(g.ID), name, utilCell(g.Util), memCell(g),
			readingCell(g.TempC, "%.0f", " °C", tone), readingCell(g.PowerW, "%.0f", " W", ""), readingCell(g.FreqMHz, "%.0f", " MHz", "")})
	}
	out = append(out, pluginsdk.TypedTable("Cards", cols, cells))
	return append(out,
		chart("Utilisation", "%", "util_pct", v.GPUs, func(g GPU) bool { return g.Util != nil }),
		chart("Temperature", "°C", "temp_c", v.GPUs, func(g GPU) bool { return g.TempC != nil }))
}

// panelWidgets renders the dashboard panel; with no GPU it is empty.
func panelWidgets(v View, warn float64) []pluginsdk.Widget {
	out := notesWidget(v)
	if len(v.GPUs) == 0 {
		return out
	}
	var busy, hot *GPU
	for i := range v.GPUs {
		g := &v.GPUs[i]
		if g.Util != nil && (busy == nil || *g.Util > *busy.Util) {
			busy = g
		}
		if g.TempC != nil && (hot == nil || *g.TempC > *hot.TempC) {
			hot = g
		}
	}
	out = append(out, pluginsdk.Stat("Cards", fmt.Sprint(len(v.GPUs)), ""))
	if busy != nil {
		w := pluginsdk.Stat("Busiest", fmt.Sprintf("%.0f", *busy.Util), "%")
		w.Stat.Hint = busy.ID
		out = append(out, w)
	}
	if hot != nil {
		w := pluginsdk.Stat("Hottest", fmt.Sprintf("%.0f", *hot.TempC), "°C")
		w.Stat.Hint = hot.ID
		tone := "ok"
		if *hot.TempC >= warn {
			tone = "warn"
		}
		out = append(out, pluginsdk.StatTone(w, tone))
	}
	return append(out, chart("Utilisation", "%", "util_pct", v.GPUs, func(g GPU) bool { return g.Util != nil }))
}
