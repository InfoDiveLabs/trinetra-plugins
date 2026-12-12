package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var viewNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func dayAt(off int) string { return viewNow.AddDate(0, 0, off).Format("2006-01-02") }

func TestAssetsTable(t *testing.T) {
	items := mustItems(t,
		"alpha cost=10EUR/month renews="+dayAt(5)+` provider="Hetzner" note="primary"`,
		"beta cost=120EUR/year renews="+dayAt(60),
		"gamma cost=$4/month renews="+dayAt(-2),
		"delta cost=3USD/month",
		"zzz",
		"epsilon renews="+dayAt(200),
	)
	nodes := []pluginsdk.NodeSummary{{ID: "n1", Name: "alpha"}, {ID: "n2", Name: "beta"}}
	ws, state := Page(items, nodes, "", nil, viewNow, 14)
	if state != "" || len(ws) != 2 {
		t.Fatalf("state %q widgets %d", state, len(ws))
	}
	for _, w := range ws {
		if w.Group != "assets" {
			t.Errorf("widget %q group %q", w.Title, w.Group)
		}
	}
	tbl := ws[0].Table
	if tbl == nil || len(tbl.Cols) != 6 || len(tbl.Cells) != 6 {
		t.Fatalf("table %+v", tbl)
	}
	c := tbl.Cols
	if c[0].Label != "Item" || c[0].Priority != "title" || c[1].Label != "Cost" || c[1].Align != "end" || !c[1].Mono ||
		c[2].Label != "Renews" || c[2].Align != "end" || c[3].Label != "Status" || c[4].Label != "Provider" || c[4].Priority != "low" || c[5].Label != "Note" || !c[5].Wrap || c[5].Priority != "low" {
		t.Errorf("columns %+v", c)
	}
	for _, col := range c {
		if col.Label == "State" || col.Label == "Version" {
			t.Errorf("fleet column %q copied", col.Label)
		}
	}
	rows := tbl.Cells
	if rows[0][0].Href != pluginsdk.RefCore("fleet") || rows[0][0].Text != "alpha" {
		t.Errorf("node item = %+v", rows[0][0])
	}
	if rows[2][0].Href != "" || rows[4][0].Href != "" {
		t.Errorf("non-node linked: %+v %+v", rows[2][0], rows[4][0])
	}
	if rows[0][1].Text != "10.00 EUR/month" || rows[0][2].Text != dayAt(5) || rows[0][4].Text != "Hetzner" || rows[0][5].Text != "primary" {
		t.Errorf("alpha = %+v", rows[0])
	}
	wantStatus := []protocol.Cell{
		pluginsdk.BadgeCell("due soon", "warn"), pluginsdk.BadgeCell("ok", "ok"), pluginsdk.BadgeCell("overdue", "crit"),
		pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.BadgeCell("ok", "ok"),
	}
	for i, w := range wantStatus {
		if rows[i][3] != w {
			t.Errorf("row %d status = %+v, want %+v", i, rows[i][3], w)
		}
	}
	if !rows[3][2].Empty || !rows[4][1].Empty || !rows[4][4].Empty || !rows[4][5].Empty || !rows[5][1].Empty {
		t.Errorf("missing values not empty: %+v %+v", rows[3], rows[4])
	}
	kv := ws[1].KV
	if kv == nil || len(kv.Items) != 3 || kv.Items[1].Key != "EUR" || !strings.Contains(kv.Items[1].Value, "20.00") || !strings.Contains(kv.Items[1].Value, "240.00") {
		t.Fatalf("totals %+v", ws[1])
	}
}

func TestAssetsUnconfigured(t *testing.T) {
	ws, state := Page(nil, nil, "", nil, viewNow, 14)
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("%+v %q", ws, state)
	}
}

func TestAssetsProblemsNotUnconfigured(t *testing.T) {
	ws, state := Page(nil, nil, "", []string{"line 1: bad"}, viewNow, 14)
	if state == "unconfigured" || len(ws) != 1 || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "line 1: bad") {
		t.Fatalf("%+v %q", ws, state)
	}
}

func TestAssetsFleetErrorWarnsAndDoesNotLink(t *testing.T) {
	items := mustItems(t, "alpha cost=5EUR/month")
	ws, _ := Page(items, []pluginsdk.NodeSummary{{ID: "n1", Name: "alpha"}}, "boom", nil, viewNow, 14)
	if len(ws) != 3 || ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "boom") {
		t.Fatalf("%+v", ws)
	}
	if ws[1].Table.Cells[0][0].Href != "" {
		t.Error("linked despite roster failure")
	}
}

func TestAssetsMaximum(t *testing.T) {
	var lines []string
	for i := 0; i < maxItems; i++ {
		lines = append(lines, fmt.Sprintf("n%d cost=%dEUR/month renews=%s", i, i+1, dayAt(i-100)))
	}
	ws, _ := Page(mustItems(t, lines...), nil, "fleet down", []string{"p"}, viewNow, 14)
	if len(ws) > protocol.MaxWidgetsPerSlot {
		t.Fatalf("%d widgets", len(ws))
	}
	for _, row := range ws[len(ws)-2].Table.Cells {
		for _, c := range row {
			if err := c.Valid(false); err != nil {
				t.Errorf("cell: %v", err)
			}
		}
	}
	if n := len(ws[len(ws)-2].Table.Cells); n != maxItems {
		t.Errorf("rows = %d", n)
	}
}

func TestAssetsTableHasNoTitle(t *testing.T) {
	ws, _ := Page(mustItems(t, "a cost=5EUR/month"), nil, "", nil, viewNow, 14)
	if ws[0].Title != "" {
		t.Errorf("table title %q", ws[0].Title)
	}
}

func TestDayWordIsSingularForOne(t *testing.T) {
	if dayWord(1) != "day" || dayWord(2) != "days" || dayWord(0) != "days" {
		t.Error("dayWord")
	}
}
