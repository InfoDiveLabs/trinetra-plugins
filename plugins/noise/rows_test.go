package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func statsFixture() map[string]alertStat {
	return map[string]alertStat{
		"cpu":  {Key: "cpu", Fires: 12, Cycles: 12, Flapping: true},
		"disk": {Key: "disk", Fires: 3, Cycles: 3},
	}
}

func refs(keys ...string) []protocol.RowRef {
	out := make([]protocol.RowRef, len(keys))
	for i, k := range keys {
		out[i] = protocol.RowRef{Key: k}
	}
	return out
}

func TestNoiseColumn(t *testing.T) {
	cells := rowCells(statsFixture(), refs("cpu", "disk", "mem"))
	if got, want := cells["cpu"], (protocol.Cell{Text: "flapping", Tone: "warn", Badge: true}); got != want {
		t.Errorf("cpu = %+v", got)
	}
	if got, want := cells["disk"], (protocol.Cell{Text: "3 fires · 7d", Tone: "muted"}); got != want {
		t.Errorf("disk = %+v", got)
	}
	if _, ok := cells["mem"]; ok {
		t.Error("mem should be absent")
	}
	for k, c := range cells {
		if len(c.Text) > 120 {
			t.Errorf("%s text is %d bytes", k, len(c.Text))
		}
		if err := c.Valid(true); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
	if c := rowCells(map[string]alertStat{"one": {Fires: 1}}, refs("one"))["one"]; c.Text != "1 fire · 7d" {
		t.Errorf("singular = %q", c.Text)
	}
}

func TestNoiseColumn500Rows(t *testing.T) {
	stats := map[string]alertStat{}
	for i := 0; i < 2000; i++ {
		k := fmt.Sprintf("alert-%d", i)
		stats[k] = alertStat{Key: k, Fires: i%9 + 1}
	}
	var keys []string
	for i := 0; i < 500; i++ {
		keys = append(keys, fmt.Sprintf("alert-%d", i*4))
	}
	start := time.Now()
	cells := rowCells(stats, refs(keys...))
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("took %v", d)
	}
	if len(cells) != 500 {
		t.Errorf("cells = %d", len(cells))
	}
}

func TestNoiseColumnThroughHost(t *testing.T) {
	h, a := newEnv(t, perms)
	a.mu.Lock()
	a.res = result{loaded: true, stats: []alertStat{statsFixture()["cpu"]}, byKey: statsFixture()}
	a.mu.Unlock()
	res, err := h.RenderRows("noise", refs("cpu", "mem"), manifest.RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cells) != 1 || res.Cells["cpu"].Text != "flapping" {
		t.Fatalf("cells = %+v", res.Cells)
	}
	if _, ok := res.Cells["mem"]; ok {
		t.Error("mem present")
	}
}
