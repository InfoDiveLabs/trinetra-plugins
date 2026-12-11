package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func mkRule(name, glob string) Rule {
	return Rule{Name: name, Container: glob, MatchSrc: "ERROR", Count: 1, Severity: "warning"}
}

func baseView(rules ...Rule) view {
	return view{rules: rules, counts: map[string]int{}, running: []string{"web", "db"}, listed: true, lastPoll: time.Now()}
}

func tableOf(t *testing.T, ws []pluginsdk.Widget) *protocol.TableWidget {
	t.Helper()
	for _, w := range ws {
		if w.Kind == protocol.WidgetTable {
			return w.Table
		}
	}
	t.Fatalf("no table in %+v", ws)
	return nil
}

func TestRulesTable(t *testing.T) {
	v := baseView(mkRule("one", "web"), mkRule("pat", "w*"), mkRule("gone", "cache"), mkRule("db-rule", "db"))
	v.counts = map[string]int{"one": 3, "pat": 1}
	v.actives = []Active{{Rule: "one", Container: "web", Last: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)}}
	ws, state := RulesPage(v)
	if state != "" {
		t.Fatalf("state = %q", state)
	}
	for _, w := range ws {
		if w.Kind == protocol.WidgetStatus {
			t.Fatal("Firing status widget present")
		}
	}
	tb := tableOf(t, ws)
	want := []struct {
		label, prio string
		align       string
	}{{"Rule", "title", ""}, {"Container", "", ""}, {"State", "", ""}, {"Matches", "", "end"}, {"Last match", "", "end"}, {"Pattern", "low", ""}}
	if len(tb.Cols) != len(want) {
		t.Fatalf("cols = %+v", tb.Cols)
	}
	for i, w := range want {
		if c := tb.Cols[i]; c.Label != w.label || c.Priority != w.prio || c.Align != w.align {
			t.Errorf("col %d = %+v, want %+v", i, c, w)
		}
	}
	if p := tb.Cols[5]; !p.Mono || !p.Wrap {
		t.Errorf("pattern col = %+v", p)
	}
	one, pat, gone, quiet := tb.Cells[0], tb.Cells[1], tb.Cells[2], tb.Cells[3]
	if pat[2].Text != "quiet" || pat[2].Tone != "ok" {
		t.Errorf("pattern rule state = %+v", pat[2])
	}
	if one[1].Href != pluginsdk.RefCore("container", "name", "web") || one[1].Text != "web" {
		t.Errorf("single container cell = %+v", one[1])
	}
	if pat[1].Href != "" || pat[1].Text != "w*" {
		t.Errorf("pattern cell = %+v", pat[1])
	}
	if gone[1].Href != "" {
		t.Errorf("container not running is linked: %+v", gone[1])
	}
	if !one[2].Badge || one[2].Tone != "crit" || one[2].Text != "firing" {
		t.Errorf("firing state = %+v", one[2])
	}
	if !gone[2].Badge || gone[2].Tone != "muted" || gone[2].Text != "no matching container" {
		t.Errorf("no container state = %+v", gone[2])
	}
	if !quiet[2].Badge || quiet[2].Tone != "ok" || quiet[2].Text != "quiet" {
		t.Errorf("quiet state = %+v", quiet[2])
	}
	for _, row := range tb.Cells {
		if strings.Contains(row[2].Text, "web") {
			t.Errorf("state text %q has a container name", row[2].Text)
		}
	}
	if one[3].Text != "3" || one[4].Text != "2 Jan 03:04:05 UTC" || !pat[4].Empty || pat[3].Text != "1" {
		t.Errorf("matches/last = %+v %+v %+v", one[3], one[4], pat[4])
	}
	if one[5].Text != "ERROR" {
		t.Errorf("pattern = %+v", one[5])
	}
	last := ws[len(ws)-1]
	if last.Kind != protocol.WidgetLink || last.Variant != "compact" || last.Title != "" || last.Link.Links[0].Label != "Open Alerts" || last.Link.Links[0].URL != pluginsdk.RefCore("alerts") {
		t.Errorf("alerts link = %+v", last)
	}
}

func TestNoAlertsLinkWhenQuiet(t *testing.T) {
	ws, _ := RulesPage(baseView(mkRule("one", "web")))
	for _, w := range ws {
		if w.Kind == protocol.WidgetLink {
			t.Fatal("link without a firing rule")
		}
	}
}

func TestNoRules(t *testing.T) {
	ws, state := RulesPage(baseView())
	if len(ws) != 0 || state != "unconfigured" {
		t.Fatalf("ws = %+v state = %q", ws, state)
	}
	v := baseView()
	v.notes = []string{"line 1 col 1: bad"}
	ws, state = RulesPage(v)
	if len(ws) != 1 || ws[0].Variant != "compact" || ws[0].Kind != protocol.WidgetText || state == "unconfigured" {
		t.Fatalf("bad config hidden: ws = %+v state = %q", ws, state)
	}
}

func TestFailureIsNotAllClear(t *testing.T) {
	v := baseView(mkRule("one", "web"))
	v.listed = false
	v.running = nil
	v.notes = []string{"list containers: boom"}
	ws, _ := RulesPage(v)
	if ws[0].Kind != protocol.WidgetText || ws[0].Variant != "compact" || !strings.Contains(ws[0].Text.Text, "boom") {
		t.Fatalf("no warning first: %+v", ws[0])
	}
	st := tableOf(t, ws).Cells[0][2]
	if st.Text == "quiet" || st.Tone == "ok" || st.Text == "no matching container" {
		t.Errorf("state after failed listing = %+v", st)
	}
	if c := tableOf(t, ws).Cells[0][3]; !c.Empty {
		t.Errorf("matches after failed listing = %+v", c)
	}
	v = baseView(mkRule("one", "web"))
	v.lastPoll = time.Time{}
	v.listed = false
	c := tableOf(t, mustPage(v)).Cells[0]
	if c[2].Tone == "ok" || !c[3].Empty {
		t.Errorf("before first poll = %+v %+v", c[2], c[3])
	}
}

func mustPage(v view) []pluginsdk.Widget {
	ws, _ := RulesPage(v)
	return ws
}

func TestLogLikeTextStaysText(t *testing.T) {
	v := baseView(mkRule("one", "web"))
	v.notes = []string{"web: <script>alert(1)</script> https://evil.example/x"}
	v.rules[0].MatchSrc = "[click](https://evil.example)"
	for _, w := range mustPage(v) {
		if w.Kind == protocol.WidgetLink {
			t.Fatal("link widget from untrusted text")
		}
		if w.Kind == protocol.WidgetText && w.Text.Format != "plain" {
			t.Errorf("text format %q", w.Text.Format)
		}
	}
	for _, c := range tableOf(t, mustPage(v)).Cells[0] {
		if c.Href != "" && c.Href != pluginsdk.RefCore("container", "name", "web") {
			t.Errorf("unexpected href %q", c.Href)
		}
	}
}

func TestMaxRulesAllFiring(t *testing.T) {
	v := baseView()
	v.notes = []string{"x"}
	for i := 0; i < maxRules; i++ {
		n := fmt.Sprintf("r%d", i)
		v.rules = append(v.rules, mkRule(n, "web"))
		v.actives = append(v.actives, Active{Rule: n, Container: "web", Last: time.Now()})
		v.counts[n] = 1000
	}
	ws, _ := RulesPage(v)
	if len(ws) > 20 {
		t.Fatalf("%d widgets", len(ws))
	}
	tb := tableOf(t, ws)
	if len(tb.Cells) != maxRules {
		t.Fatalf("rows = %d", len(tb.Cells))
	}
	for _, row := range tb.Cells {
		if len(row) != len(tb.Cols) {
			t.Fatal("ragged row")
		}
	}
}

func TestListingFailureDropsStaleCount(t *testing.T) {
	v := baseView(mkRule("one", "web"))
	v.counts = map[string]int{"one": 7}
	v.listed = false
	v.notes = []string{"list containers: boom"}
	if c := tableOf(t, mustPage(v)).Cells[0]; !c[3].Empty {
		t.Errorf("stale count shown: %+v", c[3])
	}
}

func TestReadFailureIsNotQuiet(t *testing.T) {
	v := baseView(mkRule("one", "web"), mkRule("two", "w*"), mkRule("other", "db"))
	v.failed = map[string]bool{"web": true}
	v.notes = []string{"web: boom"}
	cells := tableOf(t, mustPage(v)).Cells
	for _, i := range []int{0, 1} {
		st := cells[i][2]
		if st.Text != "read failed" || st.Tone != "warn" || !st.Badge || !cells[i][3].Empty {
			t.Errorf("rule %d: state %+v matches %+v", i, st, cells[i][3])
		}
	}
	if cells[2][2].Text != "quiet" || cells[2][3].Empty {
		t.Errorf("unrelated rule: %+v %+v", cells[2][2], cells[2][3])
	}
}

func TestSkippedContainersNotChecked(t *testing.T) {
	v := baseView(mkRule("one", "web"))
	v.skipped = map[string]bool{"web": true}
	c := tableOf(t, mustPage(v)).Cells[0]
	if c[2].Text != "not checked" || c[2].Tone != "muted" || !c[3].Empty {
		t.Errorf("skipped rule: %+v %+v", c[2], c[3])
	}
}
