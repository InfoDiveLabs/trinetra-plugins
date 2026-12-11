package main

import (
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func obj(name string) Objective {
	return Objective{Name: name, Series: "cpu", Target: 99, Window: 7 * 24 * time.Hour}
}

func okState(good, remaining float64) ObjState {
	return ObjState{Checked: true, Verdict: Verdict{HasBudget: true, GoodPct: good, Remaining: remaining}}
}

func TestObjectivesTable(t *testing.T) {
	objs := []Objective{obj("web"), obj("burn"), obj("wait"), obj("over"), obj("zero"), obj("pick"), obj("cold")}
	st := map[string]ObjState{
		"web":  okState(99.9, 60),
		"burn": {Checked: true, Fast: true, Verdict: Verdict{HasBudget: true, GoodPct: 97, Remaining: 20}},
		"wait": {Waiting: true, Wait: waitInstall},
		"pick": {Waiting: true, Wait: waitChoose},
		"cold": {Checked: true, Checks: true},
		"over": okState(100, 250),
		"zero": okState(0, -50),
	}
	ws := ObjectivesPage(objs, st, nil)
	var tb *protocol.TableWidget
	for _, w := range ws {
		if w.Kind == protocol.WidgetTable {
			tb = w.Table
		}
		if w.Kind == protocol.WidgetStat {
			t.Fatal("stat widget")
		}
	}
	if tb == nil || len(tb.Cells) != 7 {
		t.Fatalf("table = %+v", tb)
	}
	want := []string{"Objective", "Target", "Current", "Budget left", "State"}
	for i, c := range tb.Cols {
		if c.Label != want[i] {
			t.Fatalf("col %d = %q", i, c.Label)
		}
	}
	if tb.Cols[0].Priority != "title" || tb.Cols[1].Align != "end" || tb.Cols[2].Align != "end" {
		t.Fatalf("cols = %+v", tb.Cols)
	}
	web := tb.Cells[0]
	if web[1].Text != "99% over 7d" || web[2].Text != "99.900%" || web[3].Meter == nil || *web[3].Meter != 0.6 || !web[4].Badge || web[4].Tone != "ok" {
		t.Fatalf("web = %+v", web)
	}
	if burn := tb.Cells[1]; burn[3].Tone != "crit" || burn[4].Tone != "crit" || burn[4].Text != "fast burn" {
		t.Fatalf("burn = %+v", burn)
	}
	wait := tb.Cells[2]
	if wait[4].Text != "waiting" || wait[4].Tone != "muted" || !wait[4].Badge || !wait[2].Empty || !wait[3].Empty {
		t.Fatalf("wait = %+v", wait)
	}
	if pick := tb.Cells[5]; pick[4].Text != "waiting" || pick[4].Tone != "muted" {
		t.Fatalf("pick = %+v", pick)
	}
	if cold := tb.Cells[6]; cold[4].Text != "waiting" || cold[4].Tone != "muted" {
		t.Fatalf("cold = %+v", cold)
	}
	var wl *protocol.Widget
	for i, w := range ws {
		if w.Title == "Waiting for checks" {
			wl = &ws[i]
		}
	}
	if wl == nil || wl.Variant != "compact" {
		t.Fatalf("no waiting line: %+v", ws)
	}
	for _, line := range []string{
		"wait: " + waitInstall,
		"pick: " + waitChoose,
		"cold: " + waitFirst,
	} {
		if !strings.Contains(wl.Text.Text, line) {
			t.Errorf("waiting line lacks %q: %q", line, wl.Text.Text)
		}
	}
	if strings.Contains(wl.Text.Text, "web") || strings.Contains(wl.Text.Text, "burn") {
		t.Errorf("waiting line names an objective that is not waiting: %q", wl.Text.Text)
	}
	if m := tb.Cells[3][3].Meter; m == nil || *m != 1 {
		t.Fatalf("over 100%% not clamped: %+v", tb.Cells[3][3])
	}
	if m := tb.Cells[4][3].Meter; m == nil || *m != 0 || tb.Cells[4][3].Tone != "crit" {
		t.Fatalf("negative budget: %+v", tb.Cells[4][3])
	}
	for _, row := range tb.Cells {
		for _, c := range row {
			if err := c.Valid(false); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestObjectivesUnconfigured(t *testing.T) {
	ws, state := objectivesWidgets(nil, nil, nil)
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
	ws, state = objectivesWidgets(nil, nil, []string{"bad line"})
	if len(ws) != 1 || ws[0].Variant != "compact" || state == "unconfigured" {
		t.Fatalf("notes only = %+v %q", ws, state)
	}
}

func TestObjectivesMax(t *testing.T) {
	var objs []Objective
	st := map[string]ObjState{}
	for i := 0; i < maxObjectives; i++ {
		n := "o" + strings.Repeat("a", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26))
		objs = append(objs, obj(n))
		st[n] = ObjState{Err: "boom"}
	}
	ws := ObjectivesPage(objs, st, []string{"x"})
	if len(ws) > protocol.MaxWidgetsPerSlot {
		t.Fatalf("widgets = %d", len(ws))
	}
	for _, w := range ws {
		if w.Kind == protocol.WidgetText && w.Variant != "compact" {
			t.Fatalf("text not compact: %+v", w)
		}
	}
}
