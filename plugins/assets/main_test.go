package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var perms = []manifest.Permission{manifest.PermFleetRead, manifest.PermAlertsRaise}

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
	if m.ID != "assets" {
		t.Fatalf("id = %q", m.ID)
	}
	want := map[manifest.Permission]bool{manifest.PermFleetRead: true, manifest.PermAlertsRaise: true}
	if len(m.Permissions) != len(want) {
		t.Fatalf("permissions = %v", m.Permissions)
	}
	for _, p := range m.Permissions {
		if !want[p] {
			t.Fatalf("unexpected permission %q", p)
		}
	}
	for _, s := range []struct {
		slot manifest.Slot
		id   string
	}{{manifest.SlotSettingsForm, "settings"}, {manifest.SlotAlertRules, "rules"}, {manifest.SlotNavPage, "assets"}} {
		if _, ok := m.SlotDecl(s.slot, s.id); !ok {
			t.Errorf("slot %s/%s missing", s.slot, s.id)
		}
	}
	if errs := manifest.ValidateValues(m.ConfigSchema, map[string]json.RawMessage{
		"items": json.RawMessage(`["web cost=5EUR/month renews=2027-01-01"]`), "warn_days": json.RawMessage(`30`),
	}); len(errs) != 0 {
		t.Fatalf("sample config invalid: %v", errs)
	}
}

func TestValidateConfig(t *testing.T) {
	cfg := func(lines string) pluginsdk.Config {
		return pluginsdk.Config{Values: map[string]json.RawMessage{"items": json.RawMessage(lines)}}
	}
	if errs := validateConfig(cfg(`["a cost=5EUR/month", "", "b"]`)); len(errs) != 0 {
		t.Fatalf("valid config reported %v", errs)
	}
	errs := validateConfig(cfg(`["a", "A", "b cost=zzz", "web.1", "web-1"]`))
	msg := errs["items"]
	for _, want := range []string{"line 2", "already used", "line 3"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
}

func TestItemLimit(t *testing.T) {
	var lines []string
	for i := 0; i < maxItems+1; i++ {
		lines = append(lines, "n"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	raw, _ := json.Marshal(lines)
	errs := validateConfig(pluginsdk.Config{Values: map[string]json.RawMessage{"items": raw}})
	if !strings.Contains(errs["items"], "at most") {
		t.Fatalf("errs = %v", errs)
	}
}

func day(offset int) string { return time.Now().UTC().AddDate(0, 0, offset).Format("2006-01-02") }

func hasAlert(h *pluginsdktest.FakeHost, key string) bool {
	for _, a := range h.Alerts() {
		if a.Key == key && a.Severity == "warning" {
			return true
		}
	}
	return false
}

func hasResolved(h *pluginsdktest.FakeHost, key string) bool {
	for _, r := range h.Resolved() {
		if r.Key == key {
			return true
		}
	}
	return false
}

func TestAgainstFakeHost(t *testing.T) {
	h := pluginsdktest.New(t, "assets", perms, map[string]any{
		"warn_days": 14,
		"items": []string{
			"alpha cost=10EUR/month renews=" + day(5) + ` provider="Hetzner" note="primary"`,
			"beta cost=120EUR/year renews=" + day(60),
			"Gamma.Local cost=$4/month renews=" + day(-2),
			"delta cost=3USD/month",
			"zzz-unlisted",
		},
	})
	h.SetFleetNodes([]pluginsdk.NodeSummary{
		{ID: "n1", Name: "alpha", Self: true, State: "online", Version: "0.6.0"},
		{ID: "n2", Name: "beta", State: "offline", Version: "0.5.0"},
		{ID: "n3", Name: "unrelated", State: "online"},
	})
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)

	waitFor(t, "due and overdue alerts", func() bool {
		return hasAlert(h, "renewal.alpha.due") && hasAlert(h, "renewal.gamma-local.due")
	})
	for _, al := range h.Alerts() {
		if al.Key == "renewal.beta.due" || al.Key == "renewal.delta.due" {
			t.Fatalf("unexpected alert %+v", al)
		}
	}
	for _, al := range h.Alerts() {
		if al.Key == "renewal.gamma-local.due" && !strings.Contains(al.Title, "overdue") {
			t.Errorf("overdue title = %q", al.Title)
		}
	}
	waitFor(t, "ok status", func() bool { return h.Status().State == "ok" })

	res, err := h.Render("assets", protocol.SlotContext{})
	if err != nil || len(res.Widgets) != 2 || res.State != "" {
		t.Fatalf("render: %v %+v", err, res)
	}
	tbl := res.Widgets[0].Table
	if len(tbl.Cells) != 5 {
		t.Fatalf("rows = %v", tbl.Cells)
	}
	if r := tbl.Cells[0]; r[0].Text != "alpha" || r[0].Href != pluginsdk.RefCore("fleet") || r[1].Text != "10.00 EUR/month" || r[3].Text != "due soon" {
		t.Errorf("alpha row = %v", r)
	}
	if r := tbl.Cells[1]; r[0].Href == "" || r[1].Text != "120.00 EUR/year" || r[3].Text != "ok" {
		t.Errorf("beta row = %v", r)
	}
	if r := tbl.Cells[2]; r[0].Href != "" || r[3].Text != "overdue" {
		t.Errorf("unmatched row = %v", r)
	}
	totals := res.Widgets[1].KV.Items
	if len(totals) != 3 || totals[0].Key != "$" || totals[1].Key != "EUR" || totals[2].Key != "USD" {
		t.Fatalf("totals = %v", totals)
	}
	col, err := h.RenderRows("cost", []protocol.RowRef{{Key: "n1", Name: "alpha"}, {Key: "n3", Name: "unrelated"}}, manifest.RoleViewer)
	if err != nil || len(col.Cells) != 1 || col.Cells["n1"].Text != "10 EUR/mo" {
		t.Fatalf("cost column: %v %+v", err, col)
	}

	h.SetConfig(map[string]any{"warn_days": 14, "items": []string{"alpha cost=10EUR/month renews=" + day(90)}})
	waitFor(t, "alerts resolved after renewal date moved or item removed", func() bool {
		return hasResolved(h, "renewal.alpha.due") && hasResolved(h, "renewal.gamma-local.due")
	})
}

func TestFleetErrorStillRenders(t *testing.T) {
	h := pluginsdktest.New(t, "assets", []manifest.Permission{manifest.PermAlertsRaise}, map[string]any{
		"items": []string{"alpha cost=5EUR/month"},
	})
	a := newApp()
	a.every = time.Hour
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "config applied", func() bool { return len(a.itemsCopy()) == 1 })
	res, err := h.Render("assets", protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Widgets[0].Kind != protocol.WidgetText || !strings.Contains(res.Widgets[0].Text.Text, "fleet") {
		t.Fatalf("widgets = %+v", res.Widgets)
	}
	if res.Widgets[1].Table.Cells[0][1].Text != "5.00 EUR/month" {
		t.Fatalf("row = %v", res.Widgets[1].Table.Cells[0])
	}
}

func TestEmptyPage(t *testing.T) {
	if w, state := Page(nil, nil, "", nil, time.Now(), 14); len(w) != 0 || state != "unconfigured" {
		t.Fatalf("empty page = %+v %q", w, state)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
