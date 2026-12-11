package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var groupIDRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func testToken() string { return fakeToken("dG9rLWFiY2RlZjAxMjM0") + fakeToken("NTY3ODlhYmNkZWY=") }

func sampleRows() []checkView {
	t0 := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	return []checkView{
		{Name: "nightly-backup", Schedule: "every 24h", Status: "up", NextDue: t0.Add(24 * time.Hour), LastPing: t0, LastSuccess: t0, Output: "ok\nsecond line", Token: testToken()},
		{Name: "Weekly Report With A Very Long Name That Exceeds Limits", Schedule: "every 1h", Status: "late", LastPing: t0, Token: testToken()},
		{Name: "fresh", NextDue: time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC), Schedule: "every 1h", Status: "new", Token: testToken()},
		{Name: "broken", Schedule: "every 1h", Status: "failed", LastPing: t0, Output: "boom", Token: testToken()},
	}
}

func TestChecksTable(t *testing.T) {
	ws, state := pageWidgets(sampleRows(), "http://hb.example.com", true, "")
	if state != "" {
		t.Fatalf("state %q", state)
	}
	var tbl *protocol.Widget
	for i, w := range ws {
		if w.Kind == protocol.WidgetStatus {
			t.Fatal("status widget present")
		}
		if w.Kind == protocol.WidgetTable {
			if tbl != nil {
				t.Fatal("more than one table")
			}
			tbl = &ws[i]
		}
	}
	if tbl == nil {
		t.Fatal("no table")
	}
	cols := tbl.Table.Cols
	want := []string{"Check", "State", "Last ping", "Next due", "Last output", "Set up"}
	if len(cols) != len(want) {
		t.Fatalf("cols %+v", cols)
	}
	for i, c := range cols {
		if c.Label != want[i] {
			t.Fatalf("col %d %q", i, c.Label)
		}
	}
	if cols[0].Priority != "title" || cols[2].Align != "end" || cols[3].Align != "end" ||
		!cols[4].Wrap || !cols[4].Mono || cols[4].Priority != "low" {
		t.Fatalf("col shape %+v", cols)
	}
	cells := tbl.Table.Cells
	type exp struct {
		text, tone string
	}
	for i, e := range []exp{{"up", "ok"}, {"late", "crit"}, {"waiting", "muted"}, {"failed", "crit"}} {
		c := cells[i][1]
		if !c.Badge || c.Text != e.text || c.Tone != e.tone {
			t.Fatalf("row %d state %+v", i, c)
		}
	}
	if !cells[2][2].Empty {
		t.Fatalf("never pinged last ping %+v", cells[2][2])
	}
	if cells[0][2].Empty || cells[0][2].Text == "never" {
		t.Fatalf("pinged last ping %+v", cells[0][2])
	}
	if cells[0][3].Empty || cells[2][3].Empty {
		t.Fatalf("next due %+v %+v", cells[0][3], cells[2][3])
	}
	if !cells[1][3].Empty {
		t.Fatalf("zero next due %+v", cells[1][3])
	}
	if cells[0][4].Text != "ok" {
		t.Fatalf("output %+v", cells[0][4])
	}
	for _, row := range cells {
		for _, c := range row {
			if strings.Contains(c.Text, testToken()) || strings.Contains(c.Text, "/ping/") {
				t.Fatalf("token in table cell %q", c.Text)
			}
		}
		if err := validRow(row); err != nil {
			t.Fatal(err)
		}
	}
}

func validRow(row []protocol.Cell) error {
	for _, c := range row {
		if err := c.Valid(false); err != nil {
			return err
		}
	}
	return nil
}

func TestSnippetsAreCode(t *testing.T) {
	rows := sampleRows()
	ws, _ := pageWidgets(rows, "http://hb.example.com", true, "")
	url := "http://hb.example.com/ping/" + testToken()
	groups := map[string][]protocol.Widget{}
	var order []string
	for _, w := range ws {
		if w.Kind == protocol.WidgetTable {
			continue
		}
		if w.Kind != protocol.WidgetText || w.Text.Format != "code" {
			t.Fatalf("non-code widget %+v", w)
		}
		if w.Group == "" || !groupIDRe.MatchString(w.Group) {
			t.Fatalf("invalid group %q", w.Group)
		}
		if _, ok := groups[w.Group]; !ok {
			order = append(order, w.Group)
		}
		groups[w.Group] = append(groups[w.Group], w)
	}
	if len(order) != 1 {
		t.Fatalf("groups %v", order)
	}
	for i, g := range order {
		gw := groups[g]
		if len(gw) != 5 {
			t.Fatalf("group %s has %d widgets", g, len(gw))
		}
		if !strings.Contains(gw[0].Title, rows[i].Name) {
			t.Fatalf("first title %q lacks name %q", gw[0].Title, rows[i].Name)
		}
		if gw[0].Text.Text != url {
			t.Fatalf("ping url %q", gw[0].Text.Text)
		}
		for j, kw := range []string{"curl", "restic", "borgmatic", "vzdump"} {
			if !strings.Contains(strings.ToLower(gw[j+1].Title+gw[j+1].Text.Text), kw) {
				t.Fatalf("widget %d lacks %s", j+1, kw)
			}
			if !strings.Contains(gw[j+1].Text.Text, url) {
				t.Fatalf("widget %d lacks url", j+1)
			}
		}
	}
}

func TestUnconfigured(t *testing.T) {
	ws, state := pageWidgets(sampleRows(), "http://x", false, "")
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("%v %q", ws, state)
	}
	ws, state = pageWidgets(nil, "http://x", true, "")
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("%v %q", ws, state)
	}
}

func manyRows(n int) []checkView {
	rows := make([]checkView, n)
	for i := range rows {
		rows[i] = checkView{Name: fmt.Sprintf("job-%d", i), Status: "up", Token: testToken()}
	}
	return rows
}

func TestWidgetCap(t *testing.T) {
	for _, n := range []int{1, 4, 50, maxChecks} {
		ws, _ := pageWidgets(manyRows(n), "http://x", true, "")
		if len(ws) > 6 || len(ws) > pluginsdk.MaxWidgetsPerSlot {
			t.Fatalf("%d checks give %d widgets", n, len(ws))
		}
	}
}

func TestSetUpLinks(t *testing.T) {
	ws, _ := pageWidgets(manyRows(3), "http://x", true, "")
	cols := ws[0].Table.Cols
	if cols[len(cols)-1].Label != "Set up" {
		t.Fatalf("cols %+v", cols)
	}
	for i, row := range ws[0].Table.Cells {
		c := row[len(row)-1]
		want := pluginsdk.RefPageParam("checks", "check", fmt.Sprintf("job-%d", i))
		if i == 0 {
			if c.Href != "" || c.Text != "Showing" || c.Tone != "muted" {
				t.Fatalf("selected row %+v", c)
			}
			continue
		}
		if c.Href != want || c.Text != "Show setup" {
			t.Fatalf("row %d link %+v", i, c)
		}
	}
	ws, _ = pageWidgets(manyRows(3), "http://x", true, "job-2")
	if c := ws[0].Table.Cells[2][5]; c.Text != "Showing" || c.Href != "" {
		t.Fatalf("job-2 selected: %+v", c)
	}
	if c := ws[0].Table.Cells[0][5]; c.Text != "Show setup" || c.Href == "" {
		t.Fatalf("job-0 unselected: %+v", c)
	}
}

func TestOutputIsClippedWithOneEllipsis(t *testing.T) {
	c := outputCell(strings.Repeat("a", 300))
	if !strings.HasSuffix(c.Text, "…") || strings.Contains(c.Text, "...") || len(c.Text) > 120 {
		t.Fatalf("cell %q (%d bytes)", c.Text, len(c.Text))
	}
}

func TestSelectedCheck(t *testing.T) {
	rows := manyRows(3)
	rows[1].Token = fakeToken("dG9rLXNlY29uZDAxMjM0") + fakeToken("NTY3ODk=")
	ws, _ := pageWidgets(rows, "http://x", true, "job-1")
	if ws[1].Title != "job-1 ping URL" || ws[1].Text.Text != "http://x/ping/"+rows[1].Token {
		t.Fatalf("selected %+v", ws[1])
	}
}

func TestBadCheckParamFallsBack(t *testing.T) {
	rows := manyRows(3)
	for _, p := range []string{"nope", "<b>ZZMARK</b>", "job-1\n", strings.Repeat("z", 5000), "JOB-1"} {
		ws, state := pageWidgets(rows, "http://x", true, p)
		if state != "" || len(ws) != 6 || ws[1].Title != "job-0 ping URL" {
			t.Fatalf("param %.20q: state %q n %d", p, state, len(ws))
		}
		for _, w := range ws {
			if w.Text != nil && strings.Contains(w.Text.Text+w.Title, "ZZMARK") {
				t.Fatal("param echoed")
			}
		}
	}
}

func TestUnsafeNameStillLinks(t *testing.T) {
	rows := manyRows(3)
	rows[1].Name = strings.Repeat("a", 200)
	rows[2].Name = "x\u202ey"
	ws, _ := pageWidgets(rows, "http://x", true, "")
	for i := 1; i < 3; i++ {
		if got, want := ws[0].Table.Cells[i][5].Href, pluginsdk.RefPageParam("checks", "check", fmt.Sprintf("n%d", i)); got != want {
			t.Fatalf("row %d href %q", i, got)
		}
	}
	ws, _ = pageWidgets(rows, "http://x", true, "n2")
	if ws[1].Title != rows[2].Name+" ping URL" {
		t.Fatalf("selected %q", ws[1].Title)
	}
}

func TestDueIsRelative(t *testing.T) {
	pageNow = func() time.Time { return time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC) }
	defer func() { pageNow = time.Now }()
	for _, tc := range []struct {
		due  time.Time
		want string
	}{
		{time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC), "overdue 5 h"},
		{time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC), "in 7 h"},
		{time.Date(2026, 12, 11, 4, 20, 0, 0, time.UTC), "in 20 min"},
	} {
		if c := dueCell(tc.due); c.Text != tc.want {
			t.Errorf("dueCell = %q, want %q", c.Text, tc.want)
		}
	}
	if !dueCell(time.Time{}).Empty {
		t.Error("zero due must be empty")
	}
}

func TestUnsetPublicURLWarnsAboutHost(t *testing.T) {
	ws, _ := pageWidgets(sampleRows(), "http://HOST:9470", true, "")
	if ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "Replace HOST") || !strings.Contains(ws[0].Text.Text, "Public URL") {
		t.Fatalf("first widget = %+v", ws[0])
	}
	ws, _ = pageWidgets(sampleRows(), "https://hb.example.com", true, "")
	if ws[0].Kind != protocol.WidgetTable {
		t.Fatalf("note shown with a public URL: %+v", ws[0])
	}
}
