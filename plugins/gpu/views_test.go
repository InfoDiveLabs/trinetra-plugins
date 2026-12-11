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
	if row[2].Meter == nil || *row[2].Meter != 0.4 || row[3].Meter == nil || *row[3].Meter != 0.5 {
		t.Fatalf("meters = %+v %+v", row[2], row[3])
	}
	if tbl.Cols[4].Align != "end" || row[4].Tone != "warn" || row[4].Text != "90 C" {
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
