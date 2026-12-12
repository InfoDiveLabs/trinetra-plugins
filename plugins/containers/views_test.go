package main

import (
	"slices"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func fixClock(t *testing.T) {
	t.Helper()
	old := now
	now = func() time.Time { return t0 }
	t.Cleanup(func() { now = old })
}

func TestManifestHasNoPage(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Contributes.Slots {
		if s.Slot == manifest.SlotNavPage {
			t.Errorf("page slot %s", s.ID)
		}
	}
	want := []string{"action container restart", "action container start", "action container stop", "section container recent"}
	if got := manifest.Placements(m); !slices.Equal(got, want) {
		t.Errorf("placements %v", got)
	}
}

func recentHost(t *testing.T) (render func(container string) []protocol.Widget) {
	t.Helper()
	fixClock(t)
	cs := []protocol.ContainerView{{Name: "web", State: "running"}, {Name: "db", State: "running"}, {Name: "cache", State: "running"}}
	h := startHost(t, all3, []string{"all"}, cs, nil)
	sendEvent(t, h, protocol.EventContainerAction, t0.Add(-3*time.Minute), `{"plugin":"containers","verb":"stop","target":"web","user":"alice"}`)
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{Job: "job-1"}, nil
	})
	if res, err := h.Invoke(protocol.ActionRequest{Action: "restart", Confirmed: true, User: protocol.UserContext{Name: "bob", Role: manifest.RoleAdmin},
		Context: protocol.SlotContext{Container: "db"}}); err != nil || !res.OK {
		t.Fatalf("restart %+v %v", res, err)
	}
	h.SetJob(protocol.JobStatus{ID: "job-1", State: protocol.JobFailed, Output: "timeout"})
	sendEvent(t, h, protocol.EventContainerAction, t0, `{"plugin":"auto","verb":"start","target":"web","user":"unattended"}`)
	return func(c string) []protocol.Widget {
		res, err := h.Render("recent", protocol.SlotContext{Container: c})
		if err != nil {
			t.Fatal(err)
		}
		return res.Widgets
	}
}

func TestRecentSection(t *testing.T) {
	render := recentHost(t)
	ws := render("web")
	if len(ws) != 1 || ws[0].Kind != protocol.WidgetTable || ws[0].Title != "" {
		t.Fatalf("widgets %+v", ws)
	}
	tb := ws[0].Table
	var labels []string
	titles := 0
	for _, c := range tb.Cols {
		labels = append(labels, c.Label)
		if c.Priority == "title" {
			titles++
		}
	}
	if !slices.Equal(labels, []string{"Time", "Verb", "User", "Result"}) || titles != 1 || len(tb.Cells) != 2 {
		t.Fatalf("cols %v titles %d rows %d", labels, titles, len(tb.Cells))
	}
	if tb.Cells[0][1].Text != "Start" || tb.Cells[0][2].Text != "unattended (plugin auto)" || tb.Cells[0][0].Text != "just now" {
		t.Errorf("newest row %+v", tb.Cells[0])
	}
	if tb.Cells[1][1].Text != "Stop" || tb.Cells[1][2].Text != "alice" {
		t.Errorf("older row %+v", tb.Cells[1])
	}
	if r := tb.Cells[0][3]; !r.Badge || r.Tone != "ok" || r.Text != "Done" {
		t.Errorf("result %+v", r)
	}

	db := render("db")[0].Table
	if len(db.Cells) != 1 || db.Cells[0][2].Text != "bob" {
		t.Fatalf("db rows %+v", db.Cells)
	}
	if r := db.Cells[0][3]; !r.Badge || r.Tone != "crit" || r.Text != "Failed" {
		t.Errorf("failure result %+v", r)
	}

	if ws := render("cache"); len(ws) != 0 {
		t.Errorf("cache widgets %+v", ws)
	}
	if ws := render(""); len(ws) != 0 {
		t.Errorf("no container widgets %+v", ws)
	}
}
