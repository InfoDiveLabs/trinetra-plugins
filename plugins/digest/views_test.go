package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func sentEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, stateDir(t, tue.AddDate(0, 0, -7)), tue.Add(time.Hour), weeklyTue)
	if res, err := e.h.Invoke(protocol.ActionRequest{Action: "send-now"}); err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	return e
}

func TestReportIsCode(t *testing.T) {
	e := sentEnv(t)
	e.a.mu.Lock()
	report := e.a.st.LastReport
	e.a.mu.Unlock()
	ws, state := e.a.page()
	if state != "" || len(ws) != 2 {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
	if ws[0].Kind != protocol.WidgetText || ws[0].Text.Format != "code" || ws[0].Text.Text != report || report == "" {
		t.Errorf("report widget = %+v", ws[0])
	}
	if ws[1].Action == nil || ws[1].Action.Action != "send-now" || ws[1].Variant != "compact" {
		t.Errorf("action widget = %+v", ws[1])
	}
	for _, w := range ws {
		if w.Title == "Digest" || w.Title == "Last report" {
			t.Errorf("title repeats the slot: %q", w.Title)
		}
	}
}

func TestNoReportYet(t *testing.T) {
	e := newEnv(t, t.TempDir(), tue, weeklyTue)
	ws, state := e.a.page()
	if state != "" || len(ws) != 2 {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
	if ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || ws[0].Text.Text != "No report has been sent yet." {
		t.Errorf("empty text = %+v", ws[0])
	}
	if ws[1].Action == nil || ws[1].Action.Action != "send-now" {
		t.Errorf("action = %+v", ws[1])
	}
}

func TestUnconfiguredShowsNothing(t *testing.T) {
	e := newEnv(t, t.TempDir(), tue, weeklyTue)
	e.a.mu.Lock()
	e.a.cfgErr = "map[at:bad]"
	e.a.mu.Unlock()
	ws, state := e.a.page()
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
}

func TestSendNowActionDeclared(t *testing.T) {
	raw, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Decode([]byte(strings.Replace(string(raw), `"binaries": []`,
		`"binaries": [{"os":"linux","arch":"amd64","sha256":"`+strings.Repeat("a", 64)+`","size":1}]`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	act, ok := m.ActionDecl("send-now")
	if !ok || act.MinRole != manifest.RoleAdmin || !act.Mutating {
		t.Fatalf("send-now = %+v", act)
	}
	if n := len(act.Confirm); n == 0 || n > 120 {
		t.Errorf("confirm is %d characters: %q", n, act.Confirm)
	}
	nav, ok := m.SlotDecl(manifest.SlotNavPage, "report")
	if !ok || nav.Section != "" || nav.Icon != "mail" || nav.Order != 80 {
		t.Errorf("nav = %+v", nav)
	}
}
