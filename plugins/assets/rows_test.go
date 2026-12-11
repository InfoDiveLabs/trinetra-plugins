package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func mustItems(t *testing.T, lines ...string) []Item {
	t.Helper()
	var out []Item
	for _, l := range lines {
		it, err := ParseItem(l)
		if err != nil {
			t.Fatalf("%q: %v", l, err)
		}
		out = append(out, it)
	}
	return out
}

func TestCostColumn(t *testing.T) {
	items := mustItems(t, "web1 cost=12EUR/month", "db1 cost=240USD/year", "Named cost=$5/month", "nocost renews=2027-01-01")
	rows := []protocol.RowRef{
		{Key: "web1", Name: "web1"}, {Key: "db1", Name: "db1"}, {Key: "cache1", Name: "cache1"},
		{Key: "n-77", Name: "named"}, {Key: "n-78", Name: "nocost"},
	}
	got := costCells(items, rows)
	want := map[string]protocol.Cell{
		"web1": {Text: "12 EUR/mo"}, "db1": {Text: "20 USD/mo"}, "n-77": {Text: "$5/mo"},
	}
	if len(got) != len(want) {
		t.Fatalf("cells %+v", got)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %+v, want %+v", k, got[k], w)
		}
	}
	if _, ok := got["cache1"]; ok {
		t.Error("cache1 has a cell")
	}
	if _, ok := got["n-78"]; ok {
		t.Error("item without cost has a cell")
	}
	// matched by node id when the name differs
	byID := costCells(items, []protocol.RowRef{{Key: "WEB1", Name: "host-a"}})
	if byID["WEB1"].Text != "12 EUR/mo" {
		t.Errorf("by id: %+v", byID)
	}
	if got := costCells(nil, rows); len(got) != 0 {
		t.Errorf("no items: %+v", got)
	}
	if c := costCells(mustItems(t, "x cost=12.5EUR/month"), []protocol.RowRef{{Key: "x"}})["x"]; c.Text != "12.50 EUR/mo" {
		t.Errorf("fraction: %+v", c)
	}
	for _, c := range costCells(items, rows) {
		if err := c.Valid(true); err != nil {
			t.Errorf("row cell invalid: %v", err)
		}
	}
}

func TestCostColumn500Nodes(t *testing.T) {
	var lines []string
	for i := 0; i < maxItems; i++ {
		lines = append(lines, fmt.Sprintf("node%d cost=%dEUR/month", i, i+1))
	}
	items := mustItems(t, lines...)
	rows := make([]protocol.RowRef, protocol.MaxHookRows)
	for i := range rows {
		rows[i] = protocol.RowRef{Key: fmt.Sprintf("id%d", i), Name: fmt.Sprintf("node%d", i)}
	}
	start := time.Now()
	got := costCells(items, rows)
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("took %v", d)
	}
	if len(got) != maxItems {
		t.Fatalf("cells = %d, want %d", len(got), maxItems)
	}
}
