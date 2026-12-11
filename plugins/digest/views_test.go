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
	if state != "" || len(ws) != 3 {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
	if ws[0].Variant != "bare" || ws[0].Text == nil || ws[0].Text.Text != "Weekly, next report Tue 15 Dec 09:00 UTC. This report was sent Tue 8 Dec 10:00 UTC." {
		t.Errorf("schedule line = %+v", ws[0])
	}
	if ws[1].Action == nil || ws[1].Action.Action != "send-now" || ws[1].Group == "" || ws[1].Group != ws[0].Group {
		t.Errorf("send now must share a card with the schedule line: %+v", ws[1])
	}
	if ws[2].Kind != protocol.WidgetText || ws[2].Text.Format != "code" || ws[2].Text.Text != report || report == "" {
		t.Errorf("report widget = %+v", ws[2])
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
	if state != "" || len(ws) != 3 {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
	if ws[0].Text == nil || ws[0].Text.Text != "Weekly, next report Tue 15 Dec 09:00 UTC." {
		t.Errorf("schedule line = %+v", ws[0])
	}
	if ws[1].Action == nil || ws[1].Action.Action != "send-now" {
		t.Errorf("action = %+v", ws[1])
	}
	if ws[2].Kind != protocol.WidgetText || ws[2].Variant != "compact" || ws[2].Text.Text != "No report has been sent yet." {
		t.Errorf("empty text = %+v", ws[2])
	}
}

func TestInvalidSettingsKeepReportAndAction(t *testing.T) {
	e := sentEnv(t)
	e.h.SetConfig(map[string]any{"schedule": "daily", "at": "99:99", "weekday": "Funday", "timezone": "UTC"})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && e.h.Status().State != "degraded" {
		time.Sleep(10 * time.Millisecond)
	}
	if e.h.Status().State != "degraded" {
		t.Fatal("never degraded")
	}
	ws, state := e.a.page()
	if state != "" || len(ws) != 4 {
		t.Fatalf("state %q widgets %+v", state, ws)
	}
	if ws[0].Kind != protocol.WidgetText || ws[0].Title != "Settings problem" || ws[0].Variant != "compact" {
		t.Errorf("problem line = %+v", ws[0])
	}
	if msg := ws[0].Text.Text; strings.Contains(msg, "map[") || !strings.HasPrefix(msg, "at: ") || !strings.Contains(msg, "; weekday: ") {
		t.Errorf("message = %q", msg)
	}
	if ws[1].Text == nil || ws[1].Text.Text != "This report was sent Tue 8 Dec 10:00 UTC." {
		t.Errorf("with a settings problem the next report is not promised: %+v", ws[1])
	}
	if ws[2].Action == nil || ws[2].Action.Action != "send-now" {
		t.Errorf("action = %+v", ws[2])
	}
	if ws[3].Text == nil || ws[3].Text.Format != "code" || ws[3].Text.Text == "" {
		t.Errorf("report = %+v", ws[3])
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
