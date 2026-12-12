package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func sectionEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	movers := []Mover{
		{Metric: "disk:/", Z: 9.5, Baseline: 40, Peak: 91, At: fire + 30},
		{Metric: "load1", Z: -4, Baseline: 2, Peak: 0.5, At: fire + 60},
	}
	for i := 0; i < 10; i++ {
		movers = append(movers, Mover{Metric: "net:eth0:rx", Z: 3.5, Baseline: 1, Peak: 2, At: fire})
	}
	old := Report{Key: "disk./.usage", Fired: fire - 900, Movers: []Mover{{Metric: "cpu", Z: 5, Baseline: 1, Peak: 2}}}
	cur := Report{Key: "disk./.usage", Fired: fire, Skipped: 3, Movers: movers, Events: []ContainerEvent{{Name: "db", At: fire + 5, What: "removed"}}}
	for _, r := range []Report{old, cur} {
		if err := e.a.reports.Add(r); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func renderSection(t *testing.T, e *env, key string) []protocol.Widget {
	t.Helper()
	res, err := e.h.Render("changed", protocol.SlotContext{Params: map[string]string{"alert": key}})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return res.Widgets
}

func TestAlertSectionForKnownAlert(t *testing.T) {
	ws := renderSection(t, sectionEnv(t), "disk./.usage")
	if len(ws) < 3 {
		t.Fatalf("widgets = %d", len(ws))
	}
	tb := ws[0]
	if tb.Kind != protocol.WidgetTable || tb.Title != "Top movers" || tb.Table.Cols == nil {
		t.Fatalf("first widget = %+v", tb)
	}
	cols := tb.Table.Cols
	if len(cols) != 4 || cols[0].Label != "Series" || cols[0].Priority != "title" ||
		cols[1].Label != "Before" || cols[1].Align != "end" || cols[2].Label != "After" || cols[2].Align != "end" ||
		cols[3].Label != "Change" || cols[3].Align != "end" {
		t.Fatalf("cols = %+v", cols)
	}
	if n := len(tb.Table.Cells); n != 8 {
		t.Fatalf("rows = %d, want 8", n)
	}
	up, down := tb.Table.Cells[0][3], tb.Table.Cells[1][3]
	if !up.Badge || up.Tone != "warn" || !down.Badge || down.Tone != "warn" || up.Text != "↑ 9.5σ" || down.Text != "↓ 4.0σ" {
		t.Errorf("change cells = %+v %+v", up, down)
	}
	if tb.Table.Cells[0][0].Text != "disk:/" || tb.Table.Cells[0][1].Text != "40" || tb.Table.Cells[0][2].Text != "91" {
		t.Errorf("row = %+v", tb.Table.Cells[0])
	}
	var group string
	charts := 0
	for _, w := range ws[1:] {
		if w.Kind == protocol.WidgetTimeseries {
			charts++
			if group == "" {
				group = w.Group
			}
			if w.Group == "" || w.Group != group {
				t.Errorf("chart group %q, want %q", w.Group, group)
			}
		}
	}
	if charts == 0 {
		t.Error("no charts")
	}
	if charts != 4 {
		t.Errorf("charts = %d, want 4", charts)
	}
	ev, foot := ws[len(ws)-2], ws[len(ws)-1]
	if ev.Kind != protocol.WidgetTable || ev.Title != "Container changes" || len(ev.Table.Cells) != 1 || ev.Table.Cells[0][1].Text != "db" || ev.Table.Cells[0][2].Text != "removed" {
		t.Errorf("events widget = %+v", ev)
	}
	if got := labels(ev.Table.Cols); got != "Time,Container,Change" {
		t.Errorf("event columns = %s", got)
	}
	if strings.Contains(foot.Text.Text, "Fired") || !strings.Contains(foot.Text.Text, "3 left out") {
		t.Errorf("footer = %q", foot.Text.Text)
	}
	for _, w := range ws {
		if w.Title == "What changed" || w.Title == "Correlate" {
			t.Errorf("widget titled %q", w.Title)
		}
	}
}

func TestAlertSectionUsesNewestReportAndOmitsEvents(t *testing.T) {
	e := sectionEnv(t)
	r := Report{Key: "k", Fired: fire, Movers: []Mover{{Metric: "cpu", Z: 5, Baseline: 1, Peak: 2}}}
	if err := e.a.reports.Add(r); err != nil {
		t.Fatal(err)
	}
	ws := renderSection(t, e, "k")
	if len(ws) != 2 || ws[0].Kind != protocol.WidgetTable || ws[1].Kind != protocol.WidgetTimeseries {
		t.Fatalf("widgets = %+v", ws)
	}
	if got := renderSection(t, e, "disk./.usage")[0].Table.Cells[0][0].Text; got != "disk:/" {
		t.Errorf("newest report not used: %q", got)
	}
}

func TestAlertSectionEmpty(t *testing.T) {
	e := sectionEnv(t)
	if ws := renderSection(t, e, "nope"); len(ws) != 0 {
		t.Errorf("unknown alert: %d widgets", len(ws))
	}
	e.a.mu.Lock()
	e.a.pending = append(e.a.pending, pendingAlert{alert: pluginsdk.AlertRecord{Key: "young", Time: fire}, due: fire + afterSec})
	e.a.mu.Unlock()
	ws := renderSection(t, e, "young")
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetText || ws[0].Text.Text != "A report is prepared about 5 minutes after an alert fires." {
		t.Errorf("pending = %+v", ws)
	}
}

func TestAlertSectionNoMoversNoEvents(t *testing.T) {
	e := newEnv(t)
	if err := e.a.reports.Add(Report{Key: "quiet", Fired: fire}); err != nil {
		t.Fatal(err)
	}
	ws := renderSection(t, e, "quiet")
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetText || !strings.Contains(ws[0].Text.Text, "Nothing moved") {
		t.Fatalf("widgets = %+v", ws)
	}
}

func TestAlertSectionRefiredShowsPendingNotOldReport(t *testing.T) {
	e := sectionEnv(t)
	e.a.mu.Lock()
	e.a.pending = append(e.a.pending, pendingAlert{alert: pluginsdk.AlertRecord{Key: "disk./.usage", Time: fire + 3600}, due: fire + 3600 + afterSec})
	e.a.mu.Unlock()
	ws := renderSection(t, e, "disk./.usage")
	if len(ws) != 1 || ws[0].Text == nil || ws[0].Text.Text != pendingHint {
		t.Fatalf("widgets = %+v", ws)
	}
}

func TestNoPageSlot(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Contributes.Slots {
		if s.Slot == manifest.SlotNavPage {
			t.Errorf("page slot %s", s.ID)
		}
	}
	if got := manifest.Placements(m); !slices.Equal(got, []string{"section alert changed"}) {
		t.Errorf("placements %v", got)
	}
}

func TestAlertSectionSaysWhenTheReportKeepsFailing(t *testing.T) {
	e := newEnv(t)
	due := fire + afterSec
	e.a.mu.Lock()
	e.a.pending = append(e.a.pending, pendingAlert{alert: pluginsdk.AlertRecord{Key: "stuck", Time: fire}, due: due})
	e.a.mu.Unlock()
	e.a.setProblem("analysis", errors.New("host snapshot unavailable"))

	e.now.Store(due + 60)
	if ws := renderSection(t, e, "stuck"); len(ws) != 1 || ws[0].Text.Text != pendingHint {
		t.Fatalf("a fresh failure is still on its way: %+v", ws)
	}
	e.now.Store(due + 3*60)
	ws := renderSection(t, e, "stuck")
	if len(ws) != 1 || ws[0].Title != "Report" || ws[0].Text == nil || strings.Contains(ws[0].Text.Text, "prepared about") ||
		!strings.Contains(ws[0].Text.Text, "The report could not be built: ") || !strings.Contains(ws[0].Text.Text, "host snapshot unavailable") || !strings.Contains(ws[0].Text.Text, "retried every minute") {
		t.Fatalf("widgets = %+v", ws)
	}
}

func labels(cols []protocol.Column) string {
	var l []string
	for _, c := range cols {
		l = append(l, c.Label)
	}
	return strings.Join(l, ",")
}

func TestContainerChangesNewestFirst(t *testing.T) {
	r := &Report{Key: "k", Fired: fire, Events: []ContainerEvent{{Name: "a", At: fire - 60, What: "removed"}, {Name: "b", At: fire + 60, What: "removed"}}}
	for _, w := range sectionWidgets(r) {
		if w.Title == "Container changes" {
			if w.Table.Cells[0][1].Text != "b" || w.Table.Cells[1][1].Text != "a" {
				t.Fatalf("rows = %+v", w.Table.Cells)
			}
			return
		}
	}
	t.Fatal("no container changes table")
}
