package main

import (
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func fp(v float64) *float64 { return &v }

func TestNoGPUIsEmpty(t *testing.T) {
	if ws := panelWidgets(View{}, 85); len(ws) != 0 {
		t.Fatalf("panel = %+v", ws)
	}
	if ws := sectionWidgets(View{}, 85); len(ws) != 0 {
		t.Fatalf("section = %+v", ws)
	}
}

func TestGPUWidgetsUntitled(t *testing.T) {
	v := View{GPUs: []GPU{{ID: "0", Name: "RTX", Util: fp(40), MemUsedMB: fp(500), MemTotalMB: fp(1000), TempC: fp(90)}}, Total: 1}
	for _, ws := range [][]protocol.Widget{panelWidgets(v, 85), sectionWidgets(v, 85)} {
		for _, w := range ws {
			if w.Title == "GPU" || w.Title == "GPUs" {
				t.Fatalf("widget title %q repeats the slot", w.Title)
			}
		}
	}
	var tbl *protocol.TableWidget
	for _, w := range sectionWidgets(v, 85) {
		if w.Table != nil {
			tbl = w.Table
		}
	}
	if tbl == nil || len(tbl.Cells) != 1 {
		t.Fatalf("table = %+v", tbl)
	}
	row := tbl.Cells[0]
	if row[1].Meter == nil || *row[1].Meter != 0.4 || row[2].Meter == nil || *row[2].Meter != 0.5 {
		t.Fatalf("meters = %+v %+v", row[2], row[3])
	}
	if tbl.Cols[4].Align != "end" || row[4].Tone != "warn" || row[4].Text != "90 °C" {
		t.Fatalf("temperature = %+v %+v", tbl.Cols[4], row[4])
	}
	if !row[5].Empty || !row[6].Empty {
		t.Fatalf("missing readings must be empty cells: %+v %+v", row[5], row[6])
	}
	v.GPUs[0].TempC = fp(60)
	for _, w := range sectionWidgets(v, 85) {
		if w.Table != nil && w.Table.Cells[0][4].Tone != "" {
			t.Fatalf("cool card toned %q", w.Table.Cells[0][4].Tone)
		}
	}
}

func TestSectionWidgetsBounded(t *testing.T) {
	var gs []GPU
	for i := 0; i < 16; i++ {
		gs = append(gs, GPU{ID: string(rune('a' + i)), Util: fp(1), TempC: fp(1)})
	}
	v := View{GPUs: gs, Total: 40, Notes: []string{"a", "b"}}
	if n := len(sectionWidgets(v, 85)); n > protocol.MaxWidgetsPerSlot {
		t.Fatalf("%d widgets", n)
	}
}

func TestMeterClamped(t *testing.T) {
	v := View{GPUs: []GPU{{ID: "0", Util: fp(104), MemUsedMB: fp(1100), MemTotalMB: fp(1000)}, {ID: "1", Util: fp(-3), MemUsedMB: fp(5), MemTotalMB: fp(0)}}}
	for _, w := range sectionWidgets(v, 85) {
		if w.Table == nil {
			continue
		}
		for _, row := range w.Table.Cells {
			for _, c := range row {
				if err := c.Valid(false); err != nil {
					t.Fatalf("cell %+v: %v", c, err)
				}
			}
		}
		if m := w.Table.Cells[0][1].Meter; m == nil || *m != 1 {
			t.Fatalf("util meter = %v", m)
		}
		if m := w.Table.Cells[1][1].Meter; m == nil || *m != 0 {
			t.Fatalf("negative util meter = %v", m)
		}
	}
}

func TestNoGPUWithErrorsShowsProblems(t *testing.T) {
	v := View{Errs: []string{"nvidia-smi failed"}}
	for _, ws := range [][]protocol.Widget{panelWidgets(v, 85), sectionWidgets(v, 85)} {
		if len(ws) != 1 || ws[0].Variant != "compact" || ws[0].Title != "Problems" || ws[0].Text.Text != "nvidia-smi failed" {
			t.Fatalf("widgets = %+v", ws)
		}
	}
}

func TestLimitLinesAreNotes(t *testing.T) {
	v := View{Notes: []string{"40 GPUs found, only the first 16 are tracked."}}
	for _, ws := range [][]protocol.Widget{panelWidgets(v, 85), sectionWidgets(v, 85)} {
		if len(ws) != 1 || ws[0].Title != "Notes" {
			t.Fatalf("widgets = %+v", ws)
		}
	}
}

func TestTemperatureUnitIsDegreesCelsius(t *testing.T) {
	v := View{GPUs: []GPU{{ID: "0", TempC: fp(90)}}}
	var got string
	for _, w := range sectionWidgets(v, 85) {
		if w.Table != nil {
			got = w.Table.Cells[0][4].Text
			if w.Title != "Cards" {
				t.Errorf("table title %q", w.Title)
			}
		}
		if w.Timeseries != nil && w.Title == "Temperature" && w.Timeseries.Unit != "°C" {
			t.Errorf("chart unit %q", w.Timeseries.Unit)
		}
	}
	if got != "90 °C" {
		t.Errorf("cell = %q", got)
	}
	for _, w := range panelWidgets(v, 85) {
		if w.Title == "Hottest" && w.Stat.Unit != "°C" {
			t.Errorf("stat unit %q", w.Stat.Unit)
		}
	}
}
