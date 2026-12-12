package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func fullView(t testing.TB) *view {
	t.Helper()
	d := &Data{PVE: pveFromFixtures(t), PBS: pbsFromFixtures(t), At: fixedClock()}
	var sel selector
	picked, lim := sel.pick(d.PVE.Guests, nil)
	_, lim = buildSeries(&d.PVE, picked, lim)
	return &view{Data: d, Picked: picked, Lim: lim, Now: fixedClock()}
}

func find(ws []protocol.Widget, title string) *protocol.Widget {
	for i := range ws {
		if ws[i].Title == title {
			return &ws[i]
		}
	}
	return nil
}

func cellRow(w *protocol.Widget, first string) []protocol.Cell {
	for _, r := range w.Table.Cells {
		if r[0].Text == first {
			return r
		}
	}
	return nil
}

func pageOf(v *view) []protocol.Widget {
	ws, _ := pageWidgets(v)
	return ws
}

func TestClusterPage(t *testing.T) {
	v := fullView(t)
	v.Data.PVE.Nodes[1] = Node{Name: "pve2", Status: "offline"}
	ws, state := pageWidgets(v)
	if state != "" {
		t.Fatalf("state = %q", state)
	}
	for _, w := range ws {
		if w.Title == "Proxmox" {
			t.Fatalf("widget repeats the slot title: %q", w.Title)
		}
		if w.Table != nil {
			if len(w.Table.Rows) != 0 || len(w.Table.Cols) == 0 {
				t.Fatalf("%s is not a typed table", w.Title)
			}
			for i, r := range w.Table.Cells {
				if len(r) != len(w.Table.Cols) {
					t.Fatalf("%s row %d has %d cells for %d columns", w.Title, i, len(r), len(w.Table.Cols))
				}
				for _, c := range r {
					if c.Text == "-" || (c.Text == "" && !c.Empty) {
						t.Fatalf("%s row %d has an untyped empty cell %+v", w.Title, i, c)
					}
				}
			}
		}
	}
	nodes := find(ws, "Nodes")
	if nodes == nil || len(nodes.Table.Cells) != 2 {
		t.Fatalf("nodes = %+v", nodes)
	}
	if c := nodes.Table.Cells[0]; c[1].Text != "online" || c[1].Tone != "ok" || !c[1].Badge || c[2].Text != "8.7%" || c[3].Text != "30%" || c[4].Text != "30d" {
		t.Errorf("node row = %+v", c)
	}
	if c := nodes.Table.Cells[1]; c[1].Text != "offline" || c[1].Tone != "crit" || !c[2].Empty {
		t.Errorf("offline node row = %+v", c)
	}
	guests := find(ws, "Guests")
	if guests == nil || len(guests.Table.Cells) != 4 {
		t.Fatalf("guests = %+v", guests)
	}
	if first := guests.Table.Cells[0]; first[0].Text != "101" || first[4].Text != "running" {
		t.Errorf("guests are sorted busiest running first, got %+v", first)
	}
	web := cellRow(guests, "100")
	if web == nil || web[1].Text != "web01" || web[4].Text != "running" || web[4].Tone != "ok" || !web[4].Badge || web[5].Text != "4.1%" || web[6].Text != "50%" || web[7].Text != "10d" {
		t.Errorf("row = %+v", web)
	}
	for _, r := range guests.Table.Cells {
		switch r[4].Text {
		case "stopped":
			if r[4].Tone != "muted" || !r[5].Empty || !r[7].Empty {
				t.Errorf("stopped row = %+v", r)
			}
		}
	}
	for _, i := range []int{5, 6, 7} {
		if guests.Table.Cols[i].Align != "end" {
			t.Errorf("guest column %d not end-aligned", i)
		}
	}
	if bk := find(ws, "Recent backups"); bk == nil || len(bk.Table.Cells) != 7 || cellRow(bk, "") != nil || bk.Table.Cells[0][5].Text != "failed" {
		t.Fatalf("backups = %+v", bk)
	}
	if ds := find(ws, "Backup datastores"); ds == nil || len(ds.Table.Cells) != 2 {
		t.Fatalf("datastores = %+v", ds)
	}
	if f := find(ws, "Failed backup tasks"); f == nil || len(f.Table.Cells) != 2 {
		t.Fatalf("failed = %+v", f)
	}
	if ch := find(ws, "Guest CPU"); ch == nil || len(ch.Timeseries.Series) != 3 || ch.Timeseries.Series[0].Label == "" {
		t.Fatalf("cpu chart = %+v", ch)
	}
	if find(ws, "Node CPU") == nil {
		t.Fatal("node chart missing")
	}
}

func TestStorageMeter(t *testing.T) {
	ss := []Storage{
		{ID: "ok", Node: "n", Type: "dir", Status: "available", Active: true, Used: 62 << 30, Total: 100 << 30, UsedPct: 62},
		{ID: "warn", Node: "n", Type: "dir", Status: "available", Active: true, UsedPct: 91},
		{ID: "crit", Node: "n", Type: "dir", Status: "available", Active: true, UsedPct: 98},
		{ID: "over", Node: "n", Type: "dir", Status: "available", Active: true, UsedPct: 104},
		{ID: "zero", Node: "n", Type: "dir", Status: "available", Active: true, UsedPct: 0},
		{ID: "off", Node: "n", Type: "dir", Status: "unavailable"},
	}
	w := storageTable(ss, 97)
	used := len(w.Table.Cols) - 2
	if w.Table.Cols[used].Label != "Used %" {
		t.Fatalf("cols = %+v", w.Table.Cols)
	}
	for id, want := range map[string]struct {
		text, tone string
		v          float64
	}{"ok": {"62%", "", 0.62}, "warn": {"91%", "warn", 0.91}, "crit": {"98%", "crit", 0.98}, "over": {"104%", "crit", 1}, "zero": {"0.0%", "", 0}} {
		c := cellRow(&w, id)[used]
		if c.Meter == nil || *c.Meter != want.v || c.Text != want.text || c.Tone != want.tone {
			t.Errorf("%s meter = %+v", id, c)
		}
	}
	off := cellRow(&w, "off")
	if !off[used].Empty || !off[3].Empty || !off[4].Empty || off[6].Tone != "muted" {
		t.Errorf("inactive storage = %+v", off)
	}
	for _, i := range []int{3, 4} {
		if w.Table.Cols[i].Align != "end" {
			t.Errorf("size column %d not end-aligned", i)
		}
	}
}

func TestProxmoxUnconfigured(t *testing.T) {
	for name, v := range map[string]*view{
		"nil":   nil,
		"empty": {Data: &Data{}, Now: time.Unix(fixedNow, 0)},
	} {
		ws, state := pageWidgets(v)
		if len(ws) != 0 || state != "unconfigured" {
			t.Fatalf("%s page = %+v %q", name, ws, state)
		}
		if p := panelWidgets(v); len(p) != 0 {
			t.Fatalf("%s panel = %+v", name, p)
		}
	}
}

func TestProxmoxInvalidSettingsShowsWarning(t *testing.T) {
	ws, state := pageWidgets(&view{Data: &Data{}, Problems: []string{"url must be https"}})
	if state != "" || len(ws) != 2 || ws[0].Variant != "compact" || ws[0].Kind != protocol.WidgetText || ws[1].Link == nil {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
}

func TestProxmoxWaitingForFirstPoll(t *testing.T) {
	v := &view{Data: &Data{PVE: PVEData{Configured: true}}}
	if ws, state := pageWidgets(v); len(ws) != 0 || state != "" {
		t.Fatalf("page = %+v %q", ws, state)
	}
	if ws := panelWidgets(v); len(ws) != 0 {
		t.Fatalf("panel = %+v", ws)
	}
}

func TestProxmoxUnreachable(t *testing.T) {
	err := errors.New("connection refused")
	v := &view{Data: &Data{At: fixedClock(), PVE: PVEData{Configured: true, GuestsErr: err, NodesErr: err, StorageErr: err}}, Now: fixedClock()}
	ws, state := pageWidgets(v)
	if state != "" || len(ws) != 2 {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
	if ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "PVE") {
		t.Fatalf("warning = %+v", ws[0])
	}
	if ws[1].Kind != protocol.WidgetLink || len(ws[1].Link.Links) != 1 || ws[1].Link.Links[0].URL != pluginsdk.RefSettings() {
		t.Fatalf("link = %+v", ws[1])
	}
	if p := panelWidgets(v); len(p) != 1 || p[0].Kind != protocol.WidgetText {
		t.Fatalf("panel = %+v", p)
	}
}

func TestClusterPageShowsErrorsAndLimits(t *testing.T) {
	v := fullView(t)
	v.Problems = []string{"PVE nodes: authentication failed (HTTP 401)"}
	v.Lim.GuestsTotal, v.Lim.GuestsShown = 500, 40
	ws := pageOf(v)
	p := find(ws, "Problems")
	if p == nil || ws[0].Title != "Problems" || p.Variant != "compact" || !strings.Contains(p.Text.Text, "authentication failed") {
		t.Fatalf("problems = %+v", p)
	}
	n := find(ws, "Notes")
	if n == nil || n.Variant != "compact" || !strings.Contains(n.Text.Text, "40 of 500") || strings.Contains(n.Text.Text, "authentication") {
		t.Fatalf("notes = %+v", n)
	}
}

func TestClusterPageCapsRows(t *testing.T) {
	v := fullView(t)
	v.Data.PVE = bigPVE(900, 40, 120)
	v.Problems = []string{"a", "b"}
	ws := pageOf(v)
	g := find(ws, "Guests")
	if len(g.Table.Cells) != protocol.MaxTableRows {
		t.Fatalf("rows = %d", len(g.Table.Cells))
	}
	n := find(ws, "Notes")
	if n == nil || !strings.Contains(n.Text.Text, "500 of 900 guests") {
		t.Fatalf("notes = %+v", n)
	}
	if len(ws) > protocol.MaxWidgetsPerSlot {
		t.Fatalf("%d widgets", len(ws))
	}
	for _, w := range ws {
		if w.Table != nil && (len(w.Table.Cells) > protocol.MaxTableRows || len(w.Table.Cols) > protocol.MaxTableColumns) {
			t.Fatalf("table %q too large", w.Title)
		}
	}
}

func TestOverviewPanel(t *testing.T) {
	v := fullView(t)
	ws := panelWidgets(v)
	stats := map[string]*protocol.StatWidget{}
	for _, w := range ws {
		if w.Stat != nil {
			stats[w.Title] = w.Stat
		}
	}
	if s := stats["Guests running"]; s == nil || s.Value != "2 of 4" && s.Value != "3 of 4" {
		t.Fatalf("guests stat = %+v", s)
	}
	if s := stats["Nodes online"]; s == nil || s.Value != "2 of 2" || s.Tone != "ok" {
		t.Fatalf("nodes stat = %+v", s)
	}
	if s := stats["Fullest storage"]; s == nil || s.Value != "95%" || s.Hint != "offsite" || s.Tone != "crit" {
		t.Fatalf("storage stat = %+v", s)
	}
	if s := stats["Backup problems"]; s == nil || s.Value != "3" || s.Tone != "crit" && s.Tone != "warn" {
		t.Fatalf("backup stat = %+v", s)
	}
	if len(ws) != 4 {
		t.Fatalf("panel has %d widgets, want the 4 stats", len(ws))
	}
	for _, w := range ws {
		if w.Kind != protocol.WidgetStat {
			t.Fatalf("panel carries a %s widget %q", w.Kind, w.Title)
		}
	}
	v.Data.PVE.Nodes[0].Online = false
	for _, w := range panelWidgets(v) {
		if w.Title == "Nodes online" && w.Stat.Tone != "crit" {
			t.Fatalf("offline node tone = %q", w.Stat.Tone)
		}
	}
}

func TestFormatHelpers(t *testing.T) {
	for in, want := range map[float64]string{0: "", 59: "<1m", 3600: "1h 0m", 90061: "1d 1h", 864321: "10d", 2592000: "30d"} {
		if got := uptimeText(in); got != want {
			t.Errorf("uptimeText(%v) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[float64]string{0: "0 B", 1536: "1.5 KiB", 5368709120: "5.0 GiB", 1.5e12: "1.4 TiB"} {
		if got := bytesText(in); got != want {
			t.Errorf("bytesText(%v) = %q, want %q", in, got, want)
		}
	}
	if got := ageText(50 * 3600); got != "2d 2h" {
		t.Errorf("ageText = %q", got)
	}
}

func TestUnnamedGuestShowsVMID(t *testing.T) {
	w := guestTable([]Guest{{VMID: "300", Type: "qemu", Node: "n", Status: "stopped"}})
	if c := w.Table.Cells[0][1]; c.Text != "300" || c.Empty {
		t.Fatalf("name cell = %+v", c)
	}
}

func TestPanelDoesNotShowGreenZerosOnFirstPollFailure(t *testing.T) {
	err := errors.New("connection refused")
	v := &view{Data: &Data{At: fixedClock(), PVE: PVEData{Configured: true, NodesErr: err, Guests: []Guest{{Name: "a", Status: "running"}}}}, Now: fixedClock()}
	ws := panelWidgets(v)
	if w := find(ws, "Problems"); w == nil || !strings.Contains(w.Text.Text, "connection refused") {
		t.Fatalf("no problems line: %+v", ws)
	}
	if w := find(ws, "Nodes online"); w != nil {
		t.Fatalf("nodes stat on a failed read: %+v", w.Stat)
	}
}

func TestPanelDoesNotShowZeroBackupProblemsWhenTasksUnread(t *testing.T) {
	err := errors.New("HTTP 500")
	v := &view{Data: &Data{At: fixedClock(), PBS: PBSData{Configured: true, TaskErr: err, Datastores: []Datastore{{Name: "ds"}}}}, Now: fixedClock()}
	ws := panelWidgets(v)
	if w := find(ws, "Problems"); w == nil || !strings.Contains(w.Text.Text, "HTTP 500") {
		t.Fatalf("no problems line: %+v", ws)
	}
	if w := find(ws, "Backup problems"); w != nil {
		t.Fatalf("backup stat with unread tasks: %+v", w.Stat)
	}
}
