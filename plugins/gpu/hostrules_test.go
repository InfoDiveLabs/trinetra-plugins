package main

import (
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
)

// hostAccepts mirrors the real host's series-name rule (internal/pluginhost/series.go): the name must match
// the metric pattern and must not start with the plugin's own id, because the host adds that prefix itself.
// The SDK fake host does not apply this rule.
func hostAccepts(id, name string) bool {
	return manifest.MetricPattern.MatchString(name) && !strings.HasPrefix(name, id+".")
}

func TestSeriesNamesPassHostRules(t *testing.T) {
	g := GPU{ID: "0", Util: fp(10), MemUsedMB: fp(1), MemTotalMB: fp(2), TempC: fp(40), PowerW: fp(5), FreqMHz: fp(300)}
	s := g.Series()
	if len(s) != 5 {
		t.Fatalf("series = %v", s)
	}
	for name := range s {
		if !hostAccepts("gpu", name) {
			t.Errorf("host would reject series %q", name)
		}
	}
}

func TestChartRefsMatchPublishedSeries(t *testing.T) {
	gs := []GPU{{ID: "0", Util: fp(10), TempC: fp(40)}, {ID: "1", Util: fp(10), TempC: fp(40)}}
	published := map[string]bool{}
	for _, g := range gs {
		for k := range g.Series() {
			published[k] = true
		}
	}
	n := 0
	for _, w := range sectionWidgets(View{GPUs: gs}, 85) {
		if w.Timeseries == nil {
			continue
		}
		for _, r := range w.Timeseries.Series {
			n++
			metric := strings.TrimPrefix(r.Metric, "pluginLocal:")
			if !hostAccepts("gpu", metric) || !published[metric] {
				t.Errorf("chart ref %q is not a published, host-valid series", r.Metric)
			}
			if !strings.HasPrefix(r.Label, "GPU ") {
				t.Errorf("legend %q must read GPU <id>", r.Label)
			}
		}
	}
	if n == 0 {
		t.Fatal("no chart refs")
	}
}

func TestPanelHintsNameTheCard(t *testing.T) {
	v := View{GPUs: []GPU{{ID: "0", Util: fp(10), TempC: fp(40)}}}
	for _, w := range panelWidgets(v, 85) {
		if (w.Title == "Busiest" || w.Title == "Hottest") && w.Stat.Hint != "GPU 0" {
			t.Errorf("%s hint = %q", w.Title, w.Stat.Hint)
		}
	}
}

func TestCardsTableReadable(t *testing.T) {
	v := View{GPUs: []GPU{{ID: "0", Name: "RTX 3090", Util: fp(40), MemUsedMB: fp(20480), MemTotalMB: fp(24564), TempC: fp(81)}}}
	for _, w := range sectionWidgets(v, 85) {
		if w.Table == nil {
			continue
		}
		var title, mem string
		for i, c := range w.Table.Cols {
			if c.Priority == "title" {
				title = w.Table.Cells[0][i].Text
			}
			if c.Label == "Memory" {
				mem = w.Table.Cells[0][i].Text
			}
		}
		if title != "GPU 0 · RTX 3090" {
			t.Errorf("title cell = %q", title)
		}
		if strings.Contains(mem, "MB") || strings.Contains(mem, "(") {
			t.Errorf("memory meter text %q must be the percentage only", mem)
		}
		found := false
		for i, c := range w.Table.Cols {
			if c.Label == "Memory used" && w.Table.Cells[0][i].Text == "20.0 of 24.0 GiB" {
				found = true
			}
		}
		if !found {
			t.Errorf("no 'Memory used' column with GiB text: %+v", w.Table.Cols)
		}
	}
}
