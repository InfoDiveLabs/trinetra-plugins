package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var granted = []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}

const testNow = 1765460000

func fixClock(t *testing.T) {
	t.Helper()
	old := now
	now = func() time.Time { return time.Unix(testNow, 0) }
	t.Cleanup(func() { now = old })
}

func errID(i int) string { return fmt.Sprintf("%012x", 0xa00000000000+i) }

func journal(n int) (protocol.ErrorsResponse, map[string]protocol.ErrorDetail) {
	resp := protocol.ErrorsResponse{Env: testEnv}
	details := map[string]protocol.ErrorDetail{}
	for i := range n {
		d := realDetail()
		d.ErrID = errID(i)
		d.Component = fmt.Sprintf("plugin:c%d", i)
		d.Last = int64(testNow - 3600 + i*10)
		resp.Groups = append(resp.Groups, d.ErrorGroup)
		details[d.ErrID] = d
	}
	return resp, details
}

func alerts(n int, prefix string, t0 int64) []protocol.AlertRecord {
	var out []protocol.AlertRecord
	for i := range n {
		out = append(out, protocol.AlertRecord{Key: fmt.Sprintf("%s-%d", prefix, i), Severity: "warning", Kind: "cpu", Source: "host",
			Time: t0 + int64(i)*60, Title: fmt.Sprintf("CPU high %d", i)})
	}
	return out
}

func startPage(t *testing.T, config map[string]any, setup func(h *pluginsdktest.FakeHost)) (*pluginsdktest.FakeHost, protocol.RenderResult) {
	t.Helper()
	fixClock(t)
	h := pluginsdktest.New(t, pluginID, granted, config)
	if setup != nil {
		setup(h)
	}
	h.Start(newPlugin())
	res, err := h.Render(pluginID, protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	return h, res
}

func summary(t *testing.T, res protocol.RenderResult) string {
	t.Helper()
	if len(res.Widgets) == 0 || res.Widgets[0].Text == nil || res.Widgets[0].Title != "Issue drafts" {
		t.Fatalf("no summary: %+v", res.Widgets)
	}
	if res.Widgets[0].Text.Format != "plain" {
		t.Errorf("summary format %q", res.Widgets[0].Text.Format)
	}
	return res.Widgets[0].Text.Text
}

func labels(w protocol.Widget) []string {
	var out []string
	for _, l := range w.Link.Links {
		out = append(out, l.Label)
	}
	return out
}

func isAlertRow(w protocol.Widget) bool { return strings.HasPrefix(w.Title, "Alert · ") }

func TestPageRendersRowsNewestFirst(t *testing.T) {
	resp, details := journal(3)
	resp.Groups[0], resp.Groups[2] = resp.Groups[2], resp.Groups[0]
	_, res := startPage(t, nil, func(h *pluginsdktest.FakeHost) { h.SetJournalErrors(resp, details) })
	s := summary(t, res)
	if !strings.Contains(s, "3 error groups, 3 shown.") || !strings.Contains(s, "Set your repository in this plugin's settings") ||
		!strings.Contains(s, "Nothing is sent by Trinetra: each button opens GitHub with the form filled in, and you submit it there.") {
		t.Errorf("summary %q", s)
	}
	if strings.Contains(s, "trinetra errors") {
		t.Errorf("older-groups hint with nothing left out: %q", s)
	}
	if len(res.Widgets) != 4 {
		t.Fatalf("%d widgets", len(res.Widgets))
	}
	for i, w := range res.Widgets[1:] {
		want := "plugin:c" + fmt.Sprint(2-i) + " · " + errID(2-i)
		if w.Kind != protocol.WidgetLink || w.Title != want {
			t.Errorf("row %d: %s %q, want %q", i, w.Kind, w.Title, want)
		}
	}
	first := res.Widgets[1]
	if got := labels(first); strings.Join(got, "|") != "Draft Trinetra bug|Search existing" {
		t.Errorf("labels %q", got)
	}
	if !strings.HasPrefix(first.Link.Links[0].URL, "https://github.com/InfoDiveLabs/trinetra/issues/new?") {
		t.Errorf("trinetra link %q", first.Link.Links[0].URL)
	}
	txt := first.Link.Text
	for _, part := range []string{"panic: runtime error: index out of range [4]", " · 7× · first 2025-12-10 20:53 UTC · last ", " · web-1"} {
		if !strings.Contains(txt, part) {
			t.Errorf("row text %q lacks %q", txt, part)
		}
	}
}

func TestErrorRowTextIsFirstLineCut(t *testing.T) {
	d := realDetail()
	d.Message = strings.Repeat("é", 400) + "\nsecond line"
	w := errorRow(d, testEnv, "web-1", settings{})
	msg, _, _ := strings.Cut(w.Link.Text, " · ")
	if msg != strings.Repeat("é", 300) {
		t.Errorf("message %q", msg)
	}
	if strings.Contains(w.Link.Text, "second line") || strings.Contains(w.Link.Text, "\n") {
		t.Errorf("text %q", w.Link.Text)
	}
}

func TestRowTextDropsUnsafeRunes(t *testing.T) {
	d := realDetail()
	d.Message = "bad‮evil\u0085x\x07y"
	d.Hosts = []string{"web⁦-1"}
	w := errorRow(d, testEnv, "web-1", settings{})
	if strings.ContainsFunc(w.Link.Text, func(r rune) bool { return unsafeText(r) }) || strings.ContainsRune(w.Link.Text, 0x07) {
		t.Errorf("text %q", w.Link.Text)
	}
}

func TestRowTextCutToWidgetLimit(t *testing.T) {
	d := realDetail()
	for i := range 2000 {
		d.Hosts = append(d.Hosts, fmt.Sprintf("host-%d", i))
	}
	w := errorRow(d, testEnv, "web-1", settings{})
	if len(w.Link.Text) > protocol.MaxWidgetString {
		t.Errorf("text %d bytes", len(w.Link.Text))
	}
}

func TestLongRepoLabelCut(t *testing.T) {
	repo := "acme/" + strings.Repeat("r", 100)
	w := errorRow(realDetail(), testEnv, "web-1", settings{ownRepo: repo})
	for _, l := range w.Link.Links {
		if len(l.Label) > protocol.MaxLinkLabel {
			t.Errorf("label %d bytes", len(l.Label))
		}
	}
	if len(w.Link.Links) != 3 || !strings.HasPrefix(w.Link.Links[1].Label, "Draft issue in acme/rrr") {
		t.Errorf("links %q", labels(w))
	}
}

func TestPageWithOwnRepo(t *testing.T) {
	resp, details := journal(3)
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) { h.SetJournalErrors(resp, details) })
	if s := summary(t, res); !strings.Contains(s, "Drafts for your repository go to acme/infra.") {
		t.Errorf("summary %q", s)
	}
	if len(res.Widgets) != 4 {
		t.Fatalf("%d widgets", len(res.Widgets))
	}
	for _, w := range res.Widgets[1:] {
		if got := labels(w); strings.Join(got, "|") != "Draft Trinetra bug|Draft issue in acme/infra|Search existing" {
			t.Fatalf("labels %q", got)
		}
		if !strings.HasPrefix(w.Link.Links[1].URL, "https://github.com/acme/infra/issues/new?") {
			t.Errorf("own link %q", w.Link.Links[1].URL)
		}
	}
}

func TestSearchUsesOriginErrID(t *testing.T) {
	d := realDetail()
	d.Occurrences[0].Fields["origin_err_id"] = "0f0f0f0f0f0f"
	w := errorRow(d, testEnv, "web-1", settings{})
	last := w.Link.Links[len(w.Link.Links)-1]
	u, err := url.Parse(last.URL)
	if err != nil || last.Label != "Search existing" || u.Query().Get("q") != "0f0f0f0f0f0f" {
		t.Errorf("search link %+v", last)
	}
}

func TestAlertsOnlyWithOwnRepo(t *testing.T) {
	setup := func(h *pluginsdktest.FakeHost) {
		h.SetActiveAlerts([]protocol.AlertRecord{{Key: "disk:/", Severity: "critical", Kind: "disk", Source: "host", Time: testNow - 30}})
		h.SetAlertHistory(alerts(2, "hist", testNow-7200))
	}
	_, res := startPage(t, nil, setup)
	for _, w := range res.Widgets {
		if isAlertRow(w) {
			t.Fatalf("alert row without own_repo: %+v", w)
		}
	}
	_, res = startPage(t, map[string]any{"own_repo": "acme/infra"}, setup)
	var titles []string
	for _, w := range res.Widgets[1:] {
		if !isAlertRow(w) {
			continue
		}
		titles = append(titles, w.Title)
		if got := labels(w); len(got) != 1 || got[0] != "Draft issue in acme/infra" {
			t.Errorf("alert labels %q", got)
		}
		for _, l := range w.Link.Links {
			if strings.Contains(strings.ToLower(l.URL), "infodivelabs/trinetra") {
				t.Errorf("alert row links to trinetra: %s", l.URL)
			}
		}
	}
	if strings.Join(titles, "|") != "Alert · disk:/|Alert · hist-1|Alert · hist-0" {
		t.Errorf("alert rows %q", titles)
	}
	if w := res.Widgets[1]; !strings.Contains(w.Link.Text, "critical · active") {
		t.Errorf("active alert text %q", w.Link.Text)
	}
	if w := res.Widgets[2]; w.Link.Text != "CPU high 1 · warning · 2025-12-11 11:34 UTC" {
		t.Errorf("history alert text %q", w.Link.Text)
	}
}

func TestAlertRowsDedupedByKey(t *testing.T) {
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetActiveAlerts([]protocol.AlertRecord{{Key: "a", Severity: "warning", Kind: "cpu", Time: testNow - 10}})
		h.SetAlertHistory([]protocol.AlertRecord{
			{Key: "a", Severity: "warning", Title: "old a", Time: testNow - 600},
			{Key: "b", Severity: "warning", Title: "b1", Time: testNow - 500},
			{Key: "b", Severity: "warning", Title: "b2", Time: testNow - 400},
		})
	})
	var got []string
	for _, w := range res.Widgets {
		if isAlertRow(w) {
			got = append(got, w.Title+"="+strings.SplitN(w.Link.Text, " · ", 2)[0])
		}
	}
	if strings.Join(got, "|") != "Alert · a=cpu|Alert · b=b2" {
		t.Errorf("rows %q", got)
	}
}

func budgetSetup(h *pluginsdktest.FakeHost) {
	resp, details := journal(300)
	h.SetJournalErrors(resp, details)
	h.SetActiveAlerts(alerts(25, "act", testNow-3000))
	h.SetAlertHistory(alerts(25, "hist", testNow-6000))
}

func TestPageBudget(t *testing.T) {
	for _, tc := range []struct {
		config       map[string]any
		alerts, rows int
	}{
		{map[string]any{"own_repo": "acme/infra"}, 7, 12},
		{nil, 0, 19},
	} {
		_, res := startPage(t, tc.config, budgetSetup)
		if len(res.Widgets) != protocol.MaxWidgetsPerSlot {
			t.Fatalf("%v: %d widgets", tc.config, len(res.Widgets))
		}
		var a, r int
		for _, w := range res.Widgets[1:] {
			if isAlertRow(w) {
				a++
			} else {
				r++
			}
		}
		if a != tc.alerts || r != tc.rows {
			t.Errorf("%v: %d alerts, %d rows", tc.config, a, r)
		}
		s := summary(t, res)
		if !strings.Contains(s, fmt.Sprintf("100 error groups, %d shown.", tc.rows)) || !strings.Contains(s, "Older groups: run trinetra errors on the host.") {
			t.Errorf("summary %q", s)
		}
		b, err := json.Marshal(res)
		if err != nil || len(b) >= protocol.MaxMessageBytes {
			t.Errorf("encoded %d bytes, %v", len(b), err)
		}
	}
}

func TestPageWhenErrorsUnavailable(t *testing.T) {
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.RefuseMethod(protocol.MethodErrors)
		h.SetActiveAlerts(alerts(2, "act", testNow-300))
	})
	if s := summary(t, res); !strings.Contains(s, "The error journal could not be read") {
		t.Errorf("summary %q", s)
	}
	var a int
	for _, w := range res.Widgets {
		if isAlertRow(w) {
			a++
		}
	}
	if a != 2 {
		t.Errorf("%d alert rows", a)
	}
}

func TestPageWhenAlertsUnavailable(t *testing.T) {
	resp, details := journal(2)
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetJournalErrors(resp, details)
		h.RefuseMethod(protocol.MethodActiveAlerts)
		h.RefuseMethod(protocol.MethodAlertHistory)
	})
	if s := summary(t, res); strings.Count(s, "Alerts could not be read") != 1 {
		t.Errorf("summary %q", s)
	}
	if len(res.Widgets) != 3 {
		t.Errorf("%d widgets", len(res.Widgets))
	}
}

func TestPageSkipsGroupWhoseDetailFails(t *testing.T) {
	resp, details := journal(3)
	delete(details, errID(1))
	_, res := startPage(t, nil, func(h *pluginsdktest.FakeHost) { h.SetJournalErrors(resp, details) })
	if s := summary(t, res); !strings.Contains(s, "3 error groups, 2 shown.") {
		t.Errorf("summary %q", s)
	}
	if len(res.Widgets) != 3 {
		t.Fatalf("%d widgets", len(res.Widgets))
	}
	for _, w := range res.Widgets[1:] {
		if strings.Contains(w.Title, errID(1)) {
			t.Errorf("skipped group rendered: %q", w.Title)
		}
	}
}

func TestPageEmpty(t *testing.T) {
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, nil)
	if len(res.Widgets) != 1 {
		t.Fatalf("%d widgets", len(res.Widgets))
	}
	if s := summary(t, res); !strings.Contains(s, "0 error groups") {
		t.Errorf("summary %q", s)
	}
}

func TestRowsPassHostValidation(t *testing.T) {
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, budgetSetup)
	for i, w := range res.Widgets {
		if len(w.Title) > protocol.MaxWidgetString {
			t.Errorf("widget %d title %d bytes", i, len(w.Title))
		}
		if w.Link == nil {
			continue
		}
		if len(w.Link.Text) > protocol.MaxWidgetString || strings.ContainsFunc(w.Link.Text, unsafeText) {
			t.Errorf("widget %d text", i)
		}
		for _, l := range w.Link.Links {
			if err := hostLinkOK(l.URL); err != nil {
				t.Errorf("widget %d %s: %v", i, l.Label, err)
			}
			if _, ok := safeLink(l.Label, l.URL); !ok {
				t.Errorf("widget %d %s: safeLink refuses", i, l.Label)
			}
		}
	}
}

func TestViewerCannotRender(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Contributes.Slots {
		if s.ID == pluginID && s.Slot == manifest.SlotNavPage {
			if s.MinRole != manifest.RoleAdmin {
				t.Errorf("min_role %q", s.MinRole)
			}
			return
		}
	}
	t.Fatal("no issues page slot")
}

func TestPageUsesCurrentSettings(t *testing.T) {
	fixClock(t)
	resp, details := journal(1)
	h := pluginsdktest.New(t, pluginID, granted, nil)
	h.SetJournalErrors(resp, details)
	p := newPlugin()
	updated := make(chan struct{}, 1)
	p.OnConfig(func(c pluginsdk.Config) {
		if c.String("own_repo") == "acme/ops" {
			updated <- struct{}{}
		}
	})
	h.Start(p)
	h.SetConfig(map[string]any{"own_repo": "acme/ops"})
	select {
	case <-updated:
	case <-time.After(5 * time.Second):
		t.Fatal("config not delivered")
	}
	res, err := h.Render(pluginID, protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Widgets) != 2 || len(res.Widgets[1].Link.Links) != 3 || !strings.HasPrefix(res.Widgets[1].Link.Links[1].URL, "https://github.com/acme/ops/issues/new?") {
		t.Fatalf("widgets %+v", res.Widgets)
	}
}

func TestRowFirstLineSplitsOnCR(t *testing.T) {
	d := realDetail()
	d.Message = "first\rsecond"
	w := errorRow(d, testEnv, "web-1", settings{})
	if !strings.HasPrefix(w.Link.Text, "first · ") {
		t.Errorf("text %q", w.Link.Text)
	}
}

func TestLongRepoLabelEndsWithEllipsis(t *testing.T) {
	w := errorRow(realDetail(), testEnv, "web-1", settings{ownRepo: "acme/" + strings.Repeat("r", 100)})
	l := w.Link.Links[1].Label
	if len(l) > protocol.MaxLinkLabel || !strings.HasSuffix(l, "…") {
		t.Errorf("label %q", l)
	}
	if w = errorRow(realDetail(), testEnv, "web-1", settings{ownRepo: "acme/infra"}); w.Link.Links[1].Label != "Draft issue in acme/infra" {
		t.Errorf("label %q", w.Link.Links[1].Label)
	}
}

func TestRowWithoutSafeDraftStaysAsText(t *testing.T) {
	d := realDetail()
	d.ErrID = "not-hex"
	d.Message = "payload " + strings.Repeat("x", 60)
	w := errorRow(d, testEnv, "web-1", settings{ownRepo: "acme/infra"})
	if w.Kind != protocol.WidgetText || w.Title != "plugin:containers · not-hex" || !strings.HasPrefix(w.Text.Text, "payload xxx") ||
		!strings.Contains(w.Text.Text, "Not available for this error: Draft Trinetra bug, Draft issue in acme/infra.") {
		t.Errorf("widget %+v", w)
	}
}

func TestAlertRowWithRefusedLinkKeepsTitle(t *testing.T) {
	key := "k" + strings.Repeat("x", 60)
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetActiveAlerts([]protocol.AlertRecord{{Key: key, Severity: "critical", Kind: "docker", Time: testNow - 30}})
	})
	if len(res.Widgets) != 2 {
		t.Fatalf("%d widgets", len(res.Widgets))
	}
	w := res.Widgets[1]
	if w.Kind != protocol.WidgetText || w.Title != "Alert · "+key ||
		w.Text.Text != "docker · critical · active\nNot available for this alert: Draft issue in acme/infra." {
		t.Errorf("widget %+v", w)
	}
}

func TestContainerAlertRowKeepsItsLink(t *testing.T) {
	_, res := startPage(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetActiveAlerts([]protocol.AlertRecord{{Key: "docker:" + containerID, Severity: "critical", Kind: "docker", Time: testNow - 30}})
	})
	if w := res.Widgets[1]; w.Link == nil || hostLinkOK(w.Link.Links[0].URL) != nil {
		t.Errorf("widget %+v", w)
	}
}

func TestPageStopsAtDeadline(t *testing.T) {
	var calls atomic.Int64
	old := now
	now = func() time.Time {
		return time.Unix(testNow, 0).Add(time.Duration(calls.Add(1)) * 400 * time.Millisecond)
	}
	t.Cleanup(func() { now = old })
	resp, details := journal(10)
	h := pluginsdktest.New(t, pluginID, granted, nil)
	h.SetJournalErrors(resp, details)
	h.Start(newPlugin())
	res, err := h.Render(pluginID, protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	rows := len(res.Widgets) - 1
	if rows == 0 || rows >= 10 {
		t.Fatalf("%d rows", rows)
	}
	want := fmt.Sprintf("10 error groups, %d shown. %d groups not drafted in time.", rows, 10-rows)
	if s := summary(t, res); !strings.Contains(s, want) {
		t.Errorf("summary %q, want %q", s, want)
	}
}

func TestPageStopsWhenContextEnds(t *testing.T) {
	fixClock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if rows, c := buildRows(ctx, nil, []protocol.ErrorGroup{{ErrID: errID(0)}, {ErrID: errID(1)}}, protocol.ErrorEnv{}, "", settings{}, now().Add(time.Second)); len(rows) != 0 || c.late != 2 {
		t.Errorf("%d rows, %+v", len(rows), c)
	}
}

func TestDeadlineLeavesReplyMargin(t *testing.T) {
	start := time.Unix(testNow, 0)
	if got := deadline(context.Background(), start); !got.Equal(start.Add(1500 * time.Millisecond)) {
		t.Errorf("no ctx deadline: %v", got)
	}
	ctx, cancel := context.WithDeadline(context.Background(), start.Add(time.Second))
	defer cancel()
	if got := deadline(ctx, start); !got.Equal(start.Add(700 * time.Millisecond)) {
		t.Errorf("ctx deadline: %v", got)
	}
}

func heavyDetail(i int) protocol.ErrorDetail {
	d := realDetail()
	d.ErrID = errID(i)
	d.Last = int64(testNow - i)
	d.Message = strings.Repeat("connection reset by peer while reading frame; ", 44)
	var stack strings.Builder
	for f := 0; stack.Len() < 16<<10; f++ {
		fmt.Fprintf(&stack, "github.com/InfoDiveLabs/trinetra/internal/pkg%d.(*worker).run(0xc000%04x)\n\t/src/internal/pkg%d/worker.go:%d +0x%x\n", f, f, f, f+10, f*16)
	}
	d.Stack = stack.String()[:16<<10]
	fields := map[string]string{}
	for f := range 100 {
		fields[fmt.Sprintf("field_%03d", f)] = strings.Repeat(fmt.Sprintf("v%d ", f), 1600/4)
	}
	d.Occurrences = nil
	for o := range 5 {
		d.Occurrences = append(d.Occurrences, protocol.ErrorOccurrence{Time: d.Last - int64(o), Host: "web-1", Count: 1, Fields: fields})
	}
	return d
}

func TestWorstCaseRenderIsFast(t *testing.T) {
	resp := protocol.ErrorsResponse{Env: testEnv}
	details := map[string]protocol.ErrorDetail{}
	for i := range 19 {
		d := heavyDetail(i)
		resp.Groups = append(resp.Groups, d.ErrorGroup)
		details[d.ErrID] = d
	}
	fixClock(t)
	h := pluginsdktest.New(t, pluginID, granted, map[string]any{"own_repo": "acme/infra"})
	h.SetJournalErrors(resp, details)
	h.Start(newPlugin())
	start := time.Now()
	res, err := h.Render(pluginID, protocol.SlotContext{})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	rows := len(res.Widgets) - 1
	if raceSlowdown == 1 && rows != 19 {
		t.Fatalf("%d rows: %q", rows, summary(t, res))
	}
	if rows < 19 && !strings.Contains(summary(t, res), fmt.Sprintf("%d groups not drafted in time.", 19-rows)) {
		t.Errorf("%d rows: %q", rows, summary(t, res))
	}
	for _, w := range res.Widgets[1:] {
		if len(w.Link.Links) != 3 {
			t.Errorf("%s: %q", w.Title, labels(w))
		}
	}
	if raceSlowdown == 1 && took > 500*time.Millisecond {
		t.Errorf("render took %v", took)
	}
	t.Logf("render took %v", took)
}

func unsafeText(r rune) bool {
	return r >= 0x80 && r <= 0x9f || r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}
