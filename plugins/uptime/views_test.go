package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func tableOf(t *testing.T, ws []protocol.Widget, title string) *protocol.TableWidget {
	t.Helper()
	for _, w := range ws {
		if w.Kind == protocol.WidgetTable && w.Title == title {
			return w.Table
		}
	}
	t.Fatalf("no table %q in %+v", title, ws)
	return nil
}

func TestChecksPage(t *testing.T) {
	now := time.Now()
	cs := []Check{
		{Name: "web", Kind: KindHTTP, Target: "https://a.test"},
		{Name: "cert", Kind: KindTLS, Target: "b.test:443"},
		{Name: "db", Kind: KindTCP, Target: "c.test:5432"},
		{Name: "fresh", Kind: KindTCP, Target: "d.test:1"},
	}
	res := map[string]Result{
		"web":  {OK: true, Latency: 12 * time.Millisecond, At: now},
		"cert": {OK: true, HasCert: true, CertDays: 41, At: now},
		"db":   {OK: false, Detail: "refused", At: now},
	}
	ws, state := ChecksPage(cs, res, nil, nil, now)
	if state != "" {
		t.Fatalf("state = %q", state)
	}
	for _, w := range ws {
		if w.Kind == protocol.WidgetStatus {
			t.Fatalf("status widget on the page: %+v", w)
		}
	}
	if ws[0].Kind != protocol.WidgetTable || ws[0].Title != "Checks" || ws[1].Kind != protocol.WidgetTimeseries {
		t.Fatalf("order = %+v", ws)
	}
	tb := ws[0].Table
	var labels []string
	for _, c := range tb.Cols {
		labels = append(labels, c.Label)
	}
	if got := strings.Join(labels, ","); got != "Check,Type,State,Latency,Days left,Target,Reason,Last check" {
		t.Fatalf("cols = %s", got)
	}
	if tb.Cols[0].Priority != "title" || tb.Cols[3].Align != "end" || !tb.Cols[3].Mono || tb.Cols[4].Align != "end" || !tb.Cols[5].Wrap || tb.Cols[5].Priority != "low" || !tb.Cols[6].Wrap || tb.Cols[6].Priority != "" || tb.Cols[7].Align != "end" {
		t.Fatalf("cols = %+v", tb.Cols)
	}
	state3 := func(row int) protocol.Cell { return tb.Cells[row][2] }
	if c := state3(0); !c.Badge || c.Text != "up" || c.Tone != "ok" {
		t.Fatalf("up cell = %+v", c)
	}
	if c := state3(2); !c.Badge || c.Text != "down" || c.Tone != "crit" {
		t.Fatalf("down cell = %+v", c)
	}
	if c := state3(3); !c.Badge || c.Text != "unknown" || c.Tone != "muted" {
		t.Fatalf("unknown cell = %+v", c)
	}
	if tb.Cells[0][3].Text != "12 ms" || !tb.Cells[0][4].Empty || !tb.Cells[2][4].Empty || !tb.Cells[3][4].Empty {
		t.Fatalf("http row latency/days = %+v %+v", tb.Cells[0][3], tb.Cells[0][4])
	}
	if tb.Cells[1][4].Text != "41" || !tb.Cells[2][3].Empty || !tb.Cells[3][3].Empty {
		t.Fatalf("days/latency cells = %+v", tb.Cells)
	}
}

func TestChecksPageReasonAndLastCheck(t *testing.T) {
	now := time.Now()
	cs := []Check{{Name: "up"}, {Name: "down"}, {Name: "lost"}, {Name: "new"}}
	res := map[string]Result{
		"up":   {OK: true, At: now.Add(-90 * time.Second)},
		"down": {Detail: "HTTP 500", At: now.Add(-2 * time.Hour)},
		"lost": {OK: true, At: now},
	}
	notes := &Notes{Unrecorded: map[string]bool{"lost": true, "down": true}}
	ws, _ := ChecksPage(cs, res, notes, nil, now)
	cl := ws[0].Table.Cells
	if !cl[0][6].Empty || cl[1][6].Text != "HTTP 500; not recorded: series limit" || cl[2][6].Text != "not recorded: series limit" || !cl[3][6].Empty {
		t.Fatalf("reasons = %+v", cl)
	}
	if cl[0][7].Text != "1m ago" || cl[1][7].Text != "2h ago" || cl[2][7].Text != "now" || !cl[3][7].Empty {
		t.Fatalf("last check = %+v", cl)
	}
}

func TestChecksPageObjectivesAfterChart(t *testing.T) {
	cs := []Check{{Name: "web", Kind: KindHTTP, Target: "https://a.test", SLO: 99.9, SLOWindow: 24 * time.Hour}, {Name: "plain", Kind: KindTCP}}
	ws, _ := ChecksPage(cs, nil, nil, map[string]SLOState{}, time.Now())
	if len(ws) != 4 || ws[1].Kind != protocol.WidgetTimeseries || ws[2].Title != "Objectives" {
		t.Fatalf("page = %+v", ws)
	}
	ws, _ = ChecksPage(cs[1:], nil, nil, nil, time.Now())
	for _, w := range ws {
		if w.Title == "Objectives" {
			t.Fatal("objectives without an slo")
		}
	}
}

func TestChecksPageNotesAreCompactText(t *testing.T) {
	ws, _ := ChecksPage([]Check{{Name: "a"}}, nil, &Notes{Lines: []string{"2 checks not run"}}, nil, time.Now())
	if ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "2 checks not run") {
		t.Fatalf("note = %+v", ws[0])
	}
}

func TestByLocationGrid(t *testing.T) {
	var nodes []locNode
	for i := 0; i < 11; i++ {
		nodes = append(nodes, locNode{ID: fmt.Sprintf("n%02d", i), Name: fmt.Sprintf("node %d", i)})
	}
	cs := []Check{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	cells := map[string]map[string]string{"a": {"n00": locUp, "n01": locDown}}
	ws := LocationTables(cs, nodes, cells)
	if len(ws) != 1 {
		t.Fatalf("%d widgets", len(ws))
	}
	tb := ws[0].Table
	if tb.Layout != "scroll" || len(tb.Cols) != 12 || len(tb.Cells) != 3 || tb.Cols[0].Priority != "title" || tb.Cols[0].Label != "Check" {
		t.Fatalf("table = %+v", tb)
	}
	if tb.Cols[1].Label != "node 0" {
		t.Fatalf("cols = %+v", tb.Cols)
	}
	want := []struct{ text, tone string }{{"up", "ok"}, {"down", "crit"}, {"unknown", "muted"}}
	for i, w := range want {
		if c := tb.Cells[0][i+1]; !c.Badge || c.Text != w.text || c.Tone != w.tone {
			t.Fatalf("cell %d = %+v", i, c)
		}
	}
}

func TestPageWidgetCountIsBounded(t *testing.T) {
	var cs []Check
	var nodes []locNode
	sloSt := map[string]SLOState{}
	for i := 0; i < 100; i++ {
		name := fmt.Sprintf("c%03d", i)
		cs = append(cs, Check{Name: name, Kind: KindHTTP, SLO: 99, SLOWindow: 24 * time.Hour})
		sloSt[name] = SLOState{Err: "boom", Checked: true}
	}
	for i := 0; i < maxLocationNodes; i++ {
		nodes = append(nodes, locNode{ID: fmt.Sprintf("n%03d", i), Name: fmt.Sprintf("n%03d", i)})
	}
	ws, _ := pageWidgets(cs, nil, &Notes{Lines: []string{"x"}}, sloSt, nodes, nil, time.Now())
	if len(ws) > protocol.MaxWidgetsPerSlot {
		t.Fatalf("%d widgets, cap %d", len(ws), protocol.MaxWidgetsPerSlot)
	}
	if want := 6 + (maxLocationNodes+protocol.MaxTableColumns-2)/(protocol.MaxTableColumns-1); len(ws) != want {
		t.Fatalf("%d widgets, want %d", len(ws), want)
	}
}

func TestDashboardPanel(t *testing.T) {
	cs := []Check{{Name: "web", Kind: KindHTTP}, {Name: "cert", Kind: KindTLS}}
	res := map[string]Result{"cert": {HasCert: true, CertDays: 5}}
	ws := panelWidgets(cs, res)
	if len(ws) != 2 {
		t.Fatalf("widgets = %+v", ws)
	}
	for _, w := range ws {
		if w.Title != "" || w.Group == "" || w.Group != ws[0].Group {
			t.Fatalf("widget = %+v", w)
		}
	}
	if ws[1].Kind != protocol.WidgetStat || ws[1].Stat.Value != "1" || ws[1].Stat.Tone != "warn" {
		t.Fatalf("stat = %+v", ws[1])
	}
	if got := panelWidgets(nil, nil); len(got) != 0 {
		t.Fatalf("empty panel = %+v", got)
	}
}

func TestStatTile(t *testing.T) {
	ws := statWidget(2, 4)
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetStat {
		t.Fatalf("widgets = %+v", ws)
	}
	if s := ws[0].Stat; s.Value != "2" || s.Tone != "crit" || s.Href != pluginsdk.RefPage("checks") {
		t.Fatalf("stat = %+v", s)
	}
	if ws[0].Title != "" {
		t.Fatalf("tile repeats the slot title: %q", ws[0].Title)
	}
	if s := statWidget(0, 4)[0].Stat; s.Value != "0" || s.Tone != "ok" {
		t.Fatalf("stat = %+v", s)
	}
	if len(statWidget(0, 0)) != 0 {
		t.Fatal("tile without checks")
	}
	if len(statWidget(100, 100)[0].Stat.Value) > protocol.MaxStatTileValue {
		t.Fatal("value too long")
	}
}

func TestUnconfigured(t *testing.T) {
	ws, state := ChecksPage(nil, nil, nil, nil, time.Now())
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
	ws, state = pageWidgets(nil, nil, nil, nil, nil, nil, time.Now())
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
}

func TestDownCount(t *testing.T) {
	cs := []Check{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	res := map[string]Result{"a": {OK: true}, "b": {OK: false}}
	if got := downCount(cs, res); got != 1 {
		t.Fatalf("down = %d", got)
	}
}

func TestSingularHints(t *testing.T) {
	cs := []Check{{Name: "cert", Kind: KindTLS}}
	ws := panelWidgets(cs, map[string]Result{"cert": {HasCert: true, CertDays: 5}})
	if h := ws[len(ws)-1].Stat.Hint; h != "cert expiring within 30 days" {
		t.Errorf("hint = %q", h)
	}
	if h := statWidget(0, 1)[0].Stat.Hint; h != "of 1 check" {
		t.Errorf("hint = %q", h)
	}
	if h := statWidget(0, 4)[0].Stat.Hint; h != "of 4 checks" {
		t.Errorf("hint = %q", h)
	}
}

func TestPanelDropsStatWithoutExpiringCerts(t *testing.T) {
	cs := []Check{{Name: "web", Kind: KindHTTP}, {Name: "cert", Kind: KindTLS}}
	ws := panelWidgets(cs, map[string]Result{"cert": {HasCert: true, CertDays: 90}})
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetTimeseries {
		t.Fatalf("widgets = %+v", ws)
	}
}

func TestChecksPageFailureReasonShownOnCards(t *testing.T) {
	ws, _ := ChecksPage([]Check{{Name: "a"}}, nil, nil, nil, time.Now())
	for _, c := range ws[0].Table.Cols {
		switch c.Label {
		case "Reason":
			if c.Priority == "low" {
				t.Errorf("Reason must stay visible on cards")
			}
		case "Type", "Days left":
			if c.Priority != "low" {
				t.Errorf("%s should be low priority", c.Label)
			}
		}
	}
}
