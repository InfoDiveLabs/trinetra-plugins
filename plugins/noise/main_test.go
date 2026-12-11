package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var perms = []manifest.Permission{manifest.PermAlertsRead}

func TestManifestValid(t *testing.T) {
	raw, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	pluginsdktest.Check(t)
	loose := strings.Replace(string(raw), `"binaries": []`,
		`"binaries": [{"os":"linux","arch":"amd64","sha256":"`+strings.Repeat("a", 64)+`","size":1}]`, 1)
	m, err := manifest.Decode([]byte(loose))
	if err != nil {
		t.Fatalf("DecodeManifest: %v", err)
	}
	if m.ID != "noise" || len(m.Permissions) != 1 || m.Permissions[0] != manifest.PermAlertsRead {
		t.Fatalf("manifest = %s %v", m.ID, m.Permissions)
	}
	if m.HostAPI != "^1.5" {
		t.Errorf("host_api = %q", m.HostAPI)
	}
	for _, k := range []manifest.Slot{manifest.SlotNavPage, manifest.SlotAlertColumn, manifest.SlotAlertSection} {
		if _, ok := m.SlotDecl(k, "noise"); !ok {
			t.Errorf("%s/noise missing", k)
		}
	}
	if d, _ := m.SlotDecl(manifest.SlotNavPage, "noise"); d.Section != "monitor" || d.Icon != "bell" {
		t.Errorf("nav.page = %+v", d)
	}
}

func newEnv(t *testing.T, granted []manifest.Permission) (*pluginsdktest.FakeHost, *app) {
	t.Helper()
	a := newApp()
	a.loc = time.UTC
	a.now = func() time.Time { return time.Unix(t0+6*86400, 0) }
	h := pluginsdktest.New(t, "noise", granted, map[string]any{})
	h.Start(a.p)
	return h, a
}

func newestFirst(recs []pluginsdk.AlertRecord) []pluginsdk.AlertRecord {
	out := make([]pluginsdk.AlertRecord, len(recs))
	for i, r := range recs {
		out[len(recs)-1-i] = r
	}
	return out
}

func TestAgainstFakeHost(t *testing.T) {
	h, a := newEnv(t, perms)
	var recs []pluginsdk.AlertRecord
	for i := 0; i < 5; i++ {
		at := t0 + 3*86400 + int64(i)*600
		f := ev("mem", "fire", at)
		f.Title = "mem = 92.0 ≥ threshold 90.0"
		recs = append(recs, f, ev("mem", "recover", at+60))
	}
	recs = append(recs, ev("disk:/", "fire", t0+4*86400), pluginsdk.AlertRecord{Key: "digest", Kind: "report", Time: t0 + 4*86400})
	h.SetAlertHistory(newestFirst(recs))
	a.recompute()

	if st := h.Status(); st.State != "ok" || !strings.Contains(st.Message, "2 alerts") {
		t.Fatalf("status = %+v", st)
	}
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 1 || res.Widgets[0].Kind != protocol.WidgetTable {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
	cells := res.Widgets[0].Table.Cells
	if len(cells) != 2 || cells[0][0].Text != "mem" || cells[0][1].Text != "5" || cells[0][2].Text != "flapping" || cells[0][3].Text != "1m 0s" || cells[0][4].Text != "100%" {
		t.Fatalf("cells = %+v", cells)
	}
	if !strings.Contains(cells[0][5].Text, "Raise the threshold from 90 to about 92 (set thresholds.mem_pct)") {
		t.Errorf("suggestions = %q", cells[0][5].Text)
	}
	if cells[1][0].Text != "disk:/" || !cells[1][3].Empty {
		t.Errorf("open row = %+v", cells[1])
	}
	col, err := h.RenderRows("noise", refs("mem", "disk:/", "zzz"), manifest.RoleViewer)
	if err != nil || len(col.Cells) != 3 || col.Cells["mem"].Text != "flapping" || col.Cells["zzz"].Text != "no history" {
		t.Fatalf("column = %+v err=%v", col.Cells, err)
	}
}

func TestFakeHostPagesPastTheThousandCap(t *testing.T) {
	h, a := newEnv(t, perms)
	var recs []pluginsdk.AlertRecord
	for i := 0; i < 1500; i++ {
		recs = append(recs, ev(fmt.Sprintf("k%d", i%3), "fire", t0+86400+int64(i)*20))
	}
	h.SetAlertHistory(newestFirst(recs))
	a.recompute()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.res.events != 1500 || a.res.truncated {
		t.Fatalf("events=%d truncated=%v", a.res.events, a.res.truncated)
	}
}

func TestEmptyHistoryShowsNothing(t *testing.T) {
	h, a := newEnv(t, perms)
	a.recompute()
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 1 || res.Widgets[0].Text == nil || res.Widgets[0].Text.Text != "No alerts fired in the last 7 days." {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
	if st := h.Status(); st.State != "ok" {
		t.Errorf("status = %+v", st)
	}
}

func TestFailedFirstReadSaysSo(t *testing.T) {
	h, a := newEnv(t, nil)
	a.recompute()
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 1 {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
	w := res.Widgets[0]
	if w.Title != "Alert history unavailable" || w.Text == nil || !strings.Contains(w.Text.Text, "ould not read alert history") || !strings.Contains(w.Text.Text, "retried") {
		t.Errorf("widget = %+v", w)
	}
}

func TestTruncatedHistoryIsNamed(t *testing.T) {
	h, a := newEnv(t, nil)
	a.mu.Lock()
	a.res = result{loaded: true, truncated: true, oldest: t0, stats: []alertStat{{Key: "k", Fires: 2}}}
	a.mu.Unlock()
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 2 {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
	w := res.Widgets[0]
	if w.Title != "History cut off" || w.Text == nil || !strings.Contains(w.Text.Text, "Only alerts since ") || !strings.Contains(w.Text.Text, "20000 events") {
		t.Errorf("widget = %+v", w)
	}
}

func TestRowsBeyondTheCapAreCounted(t *testing.T) {
	h, a := newEnv(t, nil)
	var st []alertStat
	for i := 0; i < maxRows+5; i++ {
		st = append(st, alertStat{Key: fmt.Sprintf("k%03d", i), Fires: 1})
	}
	a.mu.Lock()
	a.res = result{loaded: true, stats: st}
	a.mu.Unlock()
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 2 {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
	if got := res.Widgets[1].Text; got == nil || got.Text != "5 more alerts with fewer fires are not shown." {
		t.Errorf("note = %+v", res.Widgets[1])
	}
}

func TestBeforeFirstRunShowsNothing(t *testing.T) {
	h, _ := newEnv(t, perms)
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 0 {
		t.Fatalf("widgets = %+v err=%v", res.Widgets, err)
	}
}

func TestHistoryErrorReportsDegradedAndKeepsOldResults(t *testing.T) {
	h, a := newEnv(t, nil)
	a.recompute()
	if st := h.Status(); st.State != "degraded" || !strings.Contains(st.Message, "could not read alert history") {
		t.Fatalf("status = %+v", st)
	}
	a.mu.Lock()
	a.res = result{loaded: true, at: time.Unix(t0, 0), stats: []alertStat{{Key: "k", Fires: 2}}, byKey: map[string]alertStat{"k": {Key: "k", Fires: 2}}}
	a.mu.Unlock()
	a.recompute()
	res, err := h.Render("noise", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 2 || res.Widgets[0].Title != "Alert history unavailable" || res.Widgets[1].Table.Cells[0][0].Text != "k" {
		t.Fatalf("old results dropped on error: %+v err=%v", res.Widgets, err)
	}
}
