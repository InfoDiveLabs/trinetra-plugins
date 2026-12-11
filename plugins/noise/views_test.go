package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func TestNoiseSection(t *testing.T) {
	s := alertStat{Key: "mem", Fires: 5, Cycles: 4, MedianTTR: 90, FastShare: 0.75, Suggestions: []string{"Raise the threshold.", "Add a for-duration."}}
	ws := sectionWidgets(s, true)
	if len(ws) != 2 || ws[0].Kind != protocol.WidgetKV || ws[1].Kind != protocol.WidgetText {
		t.Fatalf("widgets = %+v", ws)
	}
	want := []protocol.KV{{Key: "Fires (7d)", Value: "5"}, {Key: "Median time to recover", Value: "1m 30s"}, {Key: "Recover within 2 min", Value: "75%"}}
	items := ws[0].KV.Items
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Errorf("item %d = %+v, want %+v", i, items[i], want[i])
		}
	}
	if ws[1].Text.Text != "Raise the threshold. Add a for-duration." {
		t.Errorf("text = %q", ws[1].Text.Text)
	}
	for _, w := range ws {
		if w.Title == "Noise" || w.Title == "noise" {
			t.Errorf("widget title repeats the slot: %q", w.Title)
		}
	}
	if ws := sectionWidgets(alertStat{Key: "x", Fires: 1}, true); len(ws) != 1 || len(ws[0].KV.Items) != 1 {
		t.Errorf("no cycles, no suggestion = %+v", ws)
	}
	if ws := sectionWidgets(alertStat{}, false); len(ws) != 0 {
		t.Errorf("unknown alert = %+v", ws)
	}
}

func TestNoisePageIsOneTable(t *testing.T) {
	stats := []alertStat{
		{Key: "a&b=c", Fires: 9, Cycles: 4, Flapping: true, MedianTTR: 30, FastShare: 1, Suggestions: []string{"Raise."}},
		{Key: "open", Fires: 1},
	}
	ws := pageWidgets(result{loaded: true, stats: stats}, "")
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetTable || ws[0].Table.Cols == nil {
		t.Fatalf("widgets = %+v", ws)
	}
	tb := ws[0]
	if tb.Title == "Noise" {
		t.Error("title repeats slot")
	}
	cols := tb.Table.Cols
	labels := []string{"Alert", "Fires", "Flapping", "Median recovery", "Under 2 min", "Suggestion"}
	if len(cols) != len(labels) {
		t.Fatalf("cols = %+v", cols)
	}
	for i, l := range labels {
		if cols[i].Label != l {
			t.Errorf("col %d = %q, want %q", i, cols[i].Label, l)
		}
	}
	if cols[0].Priority != "title" || cols[1].Align != "end" || cols[3].Align != "end" || cols[4].Align != "end" || !cols[5].Wrap || cols[5].Priority != "low" {
		t.Errorf("cols = %+v", cols)
	}
	r := tb.Table.Cells[0]
	if r[0].Href != pluginsdk.RefCore("alert", "key", "a&b=c") || r[0].Text != "a&b=c" {
		t.Errorf("alert cell = %+v", r[0])
	}
	if r[1].Text != "9" || r[2] != pluginsdk.BadgeCell("flapping", "warn") || r[3].Text != "30s" || r[4].Text != "100%" || r[5].Text != "Raise." {
		t.Errorf("row = %+v", r)
	}
	o := tb.Table.Cells[1]
	if !o[2].Empty || !o[3].Empty || !o[4].Empty || !o[5].Empty {
		t.Errorf("empty cells = %+v", o)
	}
	if len(pageWidgets(result{}, "")) != 0 {
		t.Error("before the first read there is nothing to say")
	}
}

func TestNoisePageCapsRows(t *testing.T) {
	var st []alertStat
	for i := 0; i < maxRows+5; i++ {
		st = append(st, alertStat{Key: fmt.Sprintf("k%03d", i), Fires: 1})
	}
	ws := pageWidgets(result{loaded: true, stats: st}, "")
	if len(ws) != 2 || len(ws[0].Table.Cells) != maxRows {
		t.Fatalf("widgets = %d", len(ws))
	}
}

func TestDurationText(t *testing.T) {
	for in, want := range map[int64]string{5: "5s", 90: "1m 30s", 3700: "1h 1m", 200000: "2d 7h"} {
		if got := duration(in); got != want {
			t.Errorf("duration(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSectionAndPageThroughHost(t *testing.T) {
	h, a := newEnv(t, perms)
	st := []alertStat{{Key: "mem", Fires: 5, Cycles: 4, MedianTTR: 60, FastShare: 1, Suggestions: []string{"Raise."}}}
	a.mu.Lock()
	a.res = result{loaded: true, stats: st, byKey: map[string]alertStat{"mem": st[0]}}
	a.mu.Unlock()

	res, err := h.Render("noise", protocol.SlotContext{Params: map[string]string{"alert": "mem"}})
	if err != nil || len(res.Widgets) != 2 || res.Widgets[0].Kind != protocol.WidgetKV {
		t.Fatalf("section = %+v err=%v", res.Widgets, err)
	}
	res, err = h.Render("noise", protocol.SlotContext{Params: map[string]string{"alert": "nope/../x?y=1"}})
	if err != nil || len(res.Widgets) != 0 {
		t.Fatalf("unknown = %+v err=%v", res.Widgets, err)
	}
	res, err = h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 1 || res.Widgets[0].Table == nil || strings.Contains(res.Widgets[0].Title, "Noise") {
		t.Fatalf("page = %+v err=%v", res.Widgets, err)
	}
}
