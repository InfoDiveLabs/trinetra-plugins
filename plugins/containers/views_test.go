package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func fixClock(t *testing.T) {
	t.Helper()
	old := now
	now = func() time.Time { return t0 }
	t.Cleanup(func() { now = old })
}

func renderAs(t *testing.T, h *pluginsdktest.FakeHost, role manifest.Role) []protocol.Widget {
	t.Helper()
	var out protocol.RenderResult
	err := h.Call(protocol.CallRenderSlot, protocol.SlotRequest{Slot: manifest.SlotNavPage, SlotID: "containers",
		User: protocol.UserContext{Name: "u", Role: role}}, &out)
	if err != nil {
		t.Fatal(err)
	}
	return out.Widgets
}

func table(t *testing.T, ws []protocol.Widget, title string) *protocol.TableWidget {
	t.Helper()
	for _, w := range ws {
		if w.Kind == protocol.WidgetTable && w.Title == title {
			return w.Table
		}
	}
	t.Fatalf("no table %q in %+v", title, ws)
	return nil
}

func texts(ws []protocol.Widget) []string {
	var out []string
	for _, w := range ws {
		if w.Kind == protocol.WidgetText {
			out = append(out, w.Text.Text)
		}
	}
	return out
}

func TestRowTargetMatchesHostRule(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
	}{
		{"-", true},
		{"web", true},
		{strings.Repeat("a", 200), true},
		{strings.Repeat("a", 201), false},
		{"", false},
		{"a  b", false},
		{" web", false},
		{"web ", false},
		{"web\x7f", false},
		{"café", false},
	}
	for _, c := range cases {
		if got := rowTarget(c.name); got != c.ok {
			t.Errorf("rowTarget(%q) = %v, want %v", c.name, got, c.ok)
		}
	}
}

func TestLongNameCellIsCapped(t *testing.T) {
	fixClock(t)
	long := strings.Repeat("n", 300)
	h := startHost(t, all3, []string{"all"}, []protocol.ContainerView{{Name: long, State: "running"}}, nil)
	ws := renderAs(t, h, manifest.RoleAdmin)
	checkHostLimits(t, ws)
	cell := table(t, ws, "Containers").Rows[0][0]
	if len(cell) > 200 || !strings.HasSuffix(cell, "…") || !strings.HasPrefix(long, strings.TrimSuffix(cell, "…")) {
		t.Errorf("name cell %d bytes: %q", len(cell), cell)
	}
	multi := strings.Repeat("é", 150)
	h2 := startHost(t, all3, []string{"all"}, []protocol.ContainerView{{Name: multi, State: "running"}}, nil)
	cell = table(t, renderAs(t, h2, manifest.RoleAdmin), "Containers").Rows[0][0]
	if len(cell) > 200 || !utf8.ValidString(cell) || !strings.HasSuffix(cell, "…") {
		t.Errorf("multibyte cell %d bytes valid=%v", len(cell), utf8.ValidString(cell))
	}
}

func checkHostLimits(t *testing.T, ws []protocol.Widget) {
	t.Helper()
	if len(ws) > protocol.MaxWidgetsPerSlot {
		t.Errorf("%d widgets", len(ws))
	}
	for _, w := range ws {
		tb := w.Table
		if tb == nil || len(tb.RowActions) == 0 && len(tb.RowTargets) == 0 {
			continue
		}
		if len(tb.RowActions) != len(tb.Rows) || len(tb.RowTargets) != len(tb.Rows) || len(tb.Rows) > protocol.MaxActionRows {
			t.Errorf("table %q: %d rows, %d actions, %d targets", w.Title, len(tb.Rows), len(tb.RowActions), len(tb.RowTargets))
		}
		for i := range tb.Rows {
			if len(tb.RowActions[i]) > protocol.MaxRowActions || !rowTarget(tb.RowTargets[i]) {
				t.Errorf("table %q row %d: actions %v target %q", w.Title, i, tb.RowActions[i], tb.RowTargets[i])
			}
		}
	}
}

func TestPageTableAndRowActions(t *testing.T) {
	fixClock(t)
	cs := []protocol.ContainerView{
		{Name: "db", State: "exited", Image: "postgres:16", ComposeProject: "shop", StartedAt: t0.Add(-48 * time.Hour).Unix()},
		{Name: "web", State: "running", Health: "healthy", Image: "nginx:1.27", ComposeProject: "shop", Restarts: 2, StartedAt: t0.Add(-3 * time.Hour).Unix()},
		{Name: "zeta", State: "running", Image: "busybox", StartedAt: t0.Add(-90 * time.Second).Unix()},
		{Name: "bad  name", State: "running", Image: "x"},
		{Name: "api", State: "running", Image: "api:2", StartedAt: t0.Add(-5 * time.Minute).Unix()},
	}
	h := startHost(t, all3, []string{"web", "api", "db", "bad*"}, cs, nil)
	ws := renderAs(t, h, manifest.RoleAdmin)
	checkHostLimits(t, ws)
	if len(ws) == 0 || ws[0].Kind != protocol.WidgetText || ws[0].Text.Text != "4 running, 1 stopped" {
		t.Errorf("status line %+v", ws)
	}
	tb := table(t, ws, "Containers")
	if !slices.Equal(tb.Columns, []string{"Name", "State", "Health", "Image", "Project", "Restarts", "Started"}) {
		t.Errorf("columns %v", tb.Columns)
	}
	wantRows := [][]string{
		{"api", "running", "", "api:2", "", "0", "5 min ago"},
		{"bad  name", "running", "", "x", "", "0", ""},
		{"web", "running", "healthy", "nginx:1.27", "shop", "2", "3 h ago"},
		{"zeta", "running", "", "busybox", "", "0", "1 min ago"},
		{"db", "exited", "", "postgres:16", "shop", "0", ""},
	}
	if !slices.EqualFunc(tb.Rows, wantRows, slices.Equal) {
		t.Errorf("rows\n%q\nwant\n%q", tb.Rows, wantRows)
	}
	wantActs := [][]string{{"stop", "restart"}, nil, {"stop", "restart"}, nil, {"start"}}
	if len(tb.RowActions) != len(wantActs) {
		t.Fatalf("row actions %v", tb.RowActions)
	}
	for i := range wantActs {
		if !slices.Equal(tb.RowActions[i], wantActs[i]) {
			t.Errorf("row %d actions %v, want %v", i, tb.RowActions[i], wantActs[i])
		}
	}
	for i, name := range []string{"api", "", "web", "zeta", "db"} {
		if name != "" && tb.RowTargets[i] != name {
			t.Errorf("row %d target %q, want %q", i, tb.RowTargets[i], name)
		}
	}

	viewer := table(t, renderAs(t, h, manifest.RoleViewer), "Containers")
	if viewer.RowActions != nil || viewer.RowTargets != nil {
		t.Errorf("viewer sees actions %v %v", viewer.RowActions, viewer.RowTargets)
	}
}

const noTargets = "No containers are selected for control. Choose them on the plugin's page."

func TestPageWithoutTargetsExplains(t *testing.T) {
	fixClock(t)
	cs := []protocol.ContainerView{{Name: "web", State: "running"}}
	h := startHost(t, all3, nil, cs, nil)
	ws := renderAs(t, h, manifest.RoleAdmin)
	if !slices.Contains(texts(ws), noTargets) {
		t.Errorf("admin texts %q", texts(ws))
	}
	tb := table(t, ws, "Containers")
	if tb.RowActions != nil || tb.RowTargets != nil {
		t.Errorf("action column without targets: %v %v", tb.RowActions, tb.RowTargets)
	}
	if slices.Contains(texts(renderAs(t, h, manifest.RoleViewer)), noTargets) {
		t.Error("viewer is told to choose targets")
	}
}

func TestPageTruncatesAt200(t *testing.T) {
	fixClock(t)
	var cs []protocol.ContainerView
	for i := range 300 {
		cs = append(cs, protocol.ContainerView{Name: fmt.Sprintf("c%03d", i), State: "running"})
	}
	h := startHost(t, all3, []string{"all"}, cs, nil)
	ws := renderAs(t, h, manifest.RoleAdmin)
	checkHostLimits(t, ws)
	tb := table(t, ws, "Containers")
	if len(tb.Rows) != 200 || len(tb.RowActions) != 200 || len(tb.RowTargets) != 200 {
		t.Errorf("rows %d actions %d targets %d", len(tb.Rows), len(tb.RowActions), len(tb.RowTargets))
	}
	if !slices.Contains(texts(ws), "Showing 200 of 300 containers.") {
		t.Errorf("texts %q", texts(ws))
	}
	if ws[0].Text.Text != "300 running, 0 stopped" {
		t.Errorf("status %q", ws[0].Text.Text)
	}
}

func TestRecentActionsFromEvents(t *testing.T) {
	fixClock(t)
	cs := []protocol.ContainerView{{Name: "web", State: "running"}, {Name: "db", State: "exited"}}
	h := startHost(t, all3, []string{"all"}, cs, nil)
	sendEvent(t, h, protocol.EventContainerAction, t0.Add(-2*time.Minute), `{"plugin":"containers","verb":"start","target":"db","user":"alice"}`)
	tb := table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if !slices.Equal(tb.Columns, []string{"Time", "Container", "Verb", "User", "Result"}) {
		t.Errorf("columns %v", tb.Columns)
	}
	if len(tb.Rows) != 1 || !slices.Equal(tb.Rows[0], []string{"2 min ago", "db", "start", "alice", "ok"}) {
		t.Errorf("rows %q", tb.Rows)
	}
	if tb.RowActions != nil {
		t.Error("recent actions have buttons")
	}

	sendEvent(t, h, protocol.EventContainerAction, t0, `{"plugin":"autoheal","verb":"restart","target":"web","user":"unattended"}`)
	tb = table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if !slices.Equal(tb.Rows[0], []string{"just now", "web", "restart", "unattended (plugin autoheal)", "ok"}) {
		t.Errorf("other plugin row %q", tb.Rows[0])
	}

	for _, ev := range []string{
		`{"plugin":"updater","verb":"update","target":"shop","user":"alice"}`,
		`{"plugin":"other","verb":"pause","target":"web","user":"alice"}`,
		`{"plugin":"other","verb":"unpause","target":"web","user":"alice"}`,
		`{"plugin":"other","verb":"kill","target":"web","user":"alice"}`,
	} {
		sendEvent(t, h, protocol.EventContainerAction, t0, ev)
	}
	if tb = table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions"); len(tb.Rows) != 2 {
		t.Errorf("other verbs listed: %q", tb.Rows)
	}

	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{Job: "job-7"}, nil
	})
	if res, err := h.Invoke(protocol.ActionRequest{Action: "stop", Confirmed: true, User: protocol.UserContext{Name: "bob", Role: manifest.RoleAdmin},
		Context: protocol.SlotContext{Container: "web"}}); err != nil || !res.OK {
		t.Fatalf("stop %+v %v", res, err)
	}
	tb = table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if !slices.Equal(tb.Rows[0], []string{"just now", "web", "stop", "bob", "running"}) {
		t.Errorf("own job row %q", tb.Rows[0])
	}
	sendEvent(t, h, protocol.EventContainerAction, t0, `{"plugin":"containers","verb":"stop","target":"web","user":"bob"}`)
	sendEvent(t, h, protocol.EventJobDone, t0, `{"id":"job-7","state":"ok"}`)
	tb = table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if len(tb.Rows) != 3 || !slices.Equal(tb.Rows[0], []string{"just now", "web", "stop", "bob", "ok"}) {
		t.Errorf("after job.done %q", tb.Rows)
	}

	for i := range 12 {
		sendEvent(t, h, protocol.EventContainerAction, t0, fmt.Sprintf(`{"plugin":"containers","verb":"start","target":"c%d","user":"alice"}`, i))
	}
	tb = table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if len(tb.Rows) != 10 || tb.Rows[0][1] != "c11" || tb.Rows[9][1] != "c2" {
		t.Errorf("kept %d rows, first %q last %q", len(tb.Rows), tb.Rows[0], tb.Rows[len(tb.Rows)-1])
	}
}

func TestRecentJobPolledWhenEventMissed(t *testing.T) {
	fixClock(t)
	cs := []protocol.ContainerView{{Name: "web", State: "running"}}
	h := startHost(t, all3, []string{"all"}, cs, nil)
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{Job: "job-9"}, nil
	})
	if res, err := h.Invoke(protocol.ActionRequest{Action: "restart", Confirmed: true, Context: protocol.SlotContext{Container: "web"}}); err != nil || !res.OK {
		t.Fatalf("restart %+v %v", res, err)
	}
	h.SetJob(protocol.JobStatus{ID: "job-9", State: protocol.JobFailed, Output: "Error response from daemon: boom"})
	tb := table(t, renderAs(t, h, manifest.RoleAdmin), "Recent actions")
	if len(tb.Rows) != 1 || tb.Rows[0][4] != "failed" {
		t.Errorf("rows %q", tb.Rows)
	}
}
