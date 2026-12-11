package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func fillRow(label string, days float64) Row {
	return Row{Resource: Resource{Label: label, Name: strings.ToLower(label)}, F: Forecast{State: stateFilling, Now: 60, PerDay: 1.5, Days: days, Full: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Points: 100}}
}

func TestNothingFilling(t *testing.T) {
	steady := Row{Resource: Resource{Label: "Memory", Name: "mem"}, F: Forecast{State: stateSteady, Now: 40}}
	ws := Overview([]Row{steady}, 14, "")
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || ws[0].Text.Text != "No resource is filling up." {
		t.Fatalf("widgets = %+v", ws)
	}

	for _, tc := range []struct {
		days float64
		val  string
		unit string
		tone string
	}{{12, "12", "days", "warn"}, {2, "2.0", "days", "crit"}, {40, "40", "days", "ok"}} {
		ws := Overview([]Row{fillRow("Root", tc.days), steady}, 14, "")
		st := ws[0].Stat
		if ws[0].Kind != protocol.WidgetStat || st.Value != tc.val || st.Unit != tc.unit || st.Tone != tc.tone {
			t.Fatalf("days %v: stat = %+v", tc.days, st)
		}
		if c := st.Value[0]; c < '0' || c > '9' {
			t.Fatalf("value %q does not start with a digit", st.Value)
		}
	}
	for _, rows := range [][]Row{{steady}, {fillRow("Root", 5)}} {
		for _, w := range append(Overview(rows, 14, ""), CapacityPage(rows, 14, "")...) {
			if w.Title == "Capacity forecast" || w.Title == "Forecast" {
				t.Fatalf("widget title %q repeats the slot", w.Title)
			}
			if w.Kind == protocol.WidgetStat && w.Stat.Value == "None" {
				t.Fatal("None stat")
			}
		}
	}
}

func TestCapacityTable(t *testing.T) {
	few := Row{Resource: Resource{Label: "Data", Name: "data"}, F: Forecast{State: stateTooFew, Now: 150}}
	zero := Row{Resource: Resource{Label: "Zero", Name: "zero"}, F: Forecast{State: stateTooFew}}
	ws := CapacityPage([]Row{few, fillRow("Root", 5), zero}, 14, "")
	if len(ws) != 2 {
		t.Fatalf("widgets = %d", len(ws))
	}
	if ws[1].Kind != protocol.WidgetText || ws[1].Variant != "compact" || ws[1].Group == "" || ws[0].Group != ws[1].Group || ws[1].Title != "How to read this" {
		t.Fatalf("explanation not last, compact and in the table's group: %+v", ws[1])
	}
	tb := ws[0].Table
	if ws[0].Kind != protocol.WidgetTable || tb == nil || len(tb.Cells) != 3 {
		t.Fatalf("table = %+v", ws[1])
	}
	want := []string{"Resource", "Now", "Trend", "Full in"}
	for i, c := range tb.Cols {
		if c.Label != want[i] {
			t.Fatalf("col %d = %q", i, c.Label)
		}
	}
	if tb.Cols[0].Priority != "title" || tb.Cols[2].Align != "end" || tb.Cols[3].Align != "end" {
		t.Fatalf("cols = %+v", tb.Cols)
	}
	root := tb.Cells[0]
	if root[0].Text != "Root" || root[1].Meter == nil || *root[1].Meter != 0.6 || root[3].Tone != "warn" {
		t.Fatalf("filling row = %+v", root)
	}
	data := tb.Cells[1]
	if data[1].Meter == nil || *data[1].Meter != 1 {
		t.Fatalf("meter over 100%% not clamped: %+v", data[1])
	}
	if !data[2].Empty || !data[3].Empty {
		t.Fatalf("not enough data cells = %+v", data)
	}
	if !tb.Cells[2][1].Empty {
		t.Fatalf("zero now should be empty: %+v", tb.Cells[2][1])
	}
	for _, row := range tb.Cells {
		for _, c := range row {
			if err := c.Valid(false); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestCapacityMaxRows(t *testing.T) {
	var rows []Row
	for i := 0; i < 100; i++ {
		rows = append(rows, fillRow("R"+strings.Repeat("x", i%5), float64(i+1)))
	}
	if n := len(CapacityPage(rows, 14, "")); n > protocol.MaxWidgetsPerSlot {
		t.Fatalf("widgets = %d", n)
	}
	if n := len(Overview(rows, 14, "")); n > protocol.MaxWidgetsPerSlot {
		t.Fatalf("widgets = %d", n)
	}
}

func TestForecastNoData(t *testing.T) {
	ws := CapacityPage(nil, 14, "")
	if len(ws) != 1 || ws[0].Variant != "compact" || ws[0].Text.Text != fmt.Sprintf("Forecasts appear after %d hours of data.", minPoints) {
		t.Fatalf("page = %+v", ws)
	}
	if ws := Overview(nil, 14, ""); len(ws) != 0 {
		t.Fatalf("panel = %+v", ws)
	}
}

func TestHistoryReadFailed(t *testing.T) {
	bad := Row{Resource: Resource{Label: "Data", Name: "data"}, Err: "boom"}
	ws := Overview([]Row{bad, bad}, 14, "")
	if len(ws) != 1 || ws[0].Text == nil || ws[0].Text.Text != "Could not read history for 2 resources." {
		t.Fatalf("panel = %+v", ws)
	}
	mixed := Overview([]Row{bad, fillRow("Root", 5)}, 14, "")
	if len(mixed) != 3 || mixed[0].Kind != protocol.WidgetStat || mixed[2].Text == nil || mixed[2].Text.Text != "Could not read history for 1 resource." {
		t.Fatalf("mixed panel = %+v", mixed)
	}
	pg := CapacityPage([]Row{bad}, 14, "")
	if len(pg) != 3 || pg[0].Text.Text != "Could not read history for 1 resource." {
		t.Fatalf("page = %+v", pg)
	}
	row := pg[1].Table.Cells[0]
	if row[3].Text != "history unavailable" || row[3].Tone != "warn" || !row[2].Empty {
		t.Fatalf("row = %+v", row)
	}
}

func TestPanelBeforeAnyForecastIsNotAllClear(t *testing.T) {
	few := Row{Resource: Resource{Label: "Data", Name: "data"}, F: Forecast{State: stateTooFew, Now: 50}}
	ws := Overview([]Row{few}, 14, "")
	if len(ws) != 1 || ws[0].Text == nil || ws[0].Text.Text != emptyHint || strings.Contains(ws[0].Text.Text, "No resource") {
		t.Fatalf("panel = %+v", ws)
	}
}

func TestSnapshotFailureBeforeFirstSuccess(t *testing.T) {
	for name, ws := range map[string][]protocol.Widget{"panel": Overview(nil, 14, "rpc down"), "page": CapacityPage(nil, 14, "rpc down")} {
		if len(ws) == 0 || ws[0].Title != "History unavailable" || ws[0].Text == nil || ws[0].Text.Text != "Could not read the host snapshot: rpc down. It is retried every 15 minutes." {
			t.Errorf("%s = %+v", name, ws)
		}
		for _, w := range ws {
			if w.Text != nil && strings.Contains(w.Text.Text, "after") {
				t.Errorf("%s still says no data: %+v", name, w)
			}
		}
	}
}

func TestOneHourIsSingular(t *testing.T) {
	if got := daysText(0.01); got != "1 hour" {
		t.Errorf("daysText = %q", got)
	}
	ws := Overview([]Row{fillRow("Root", 0.01)}, 14, "")
	if ws[0].Stat.Value != "1" || ws[0].Stat.Unit != "hour" {
		t.Errorf("stat = %+v", ws[0].Stat)
	}
}

func TestPanelPlaceholdersCarryNoEyebrow(t *testing.T) {
	few := Row{Resource: Resource{Label: "Data", Name: "data"}, F: Forecast{State: stateTooFew, Now: 50}}
	steady := Row{Resource: Resource{Label: "Data", Name: "data"}, F: Forecast{State: stateSteady}}
	for _, rows := range [][]Row{{few}, {steady}} {
		for _, w := range Overview(rows, 14, "") {
			if w.Title != "" {
				t.Errorf("placeholder titled %q repeats the panel title", w.Title)
			}
		}
	}
}
