package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func upPoints(now time.Time, vals ...float64) []pluginsdk.SeriesPoint {
	var pts []pluginsdk.SeriesPoint
	for i, v := range vals {
		ts := now.Add(-time.Duration(len(vals)-i) * time.Minute).Unix()
		pts = append(pts, pluginsdk.SeriesPoint{TS: ts, Min: v, Avg: v, Max: v})
	}
	return pts
}

func tableRow(t *testing.T, h *pluginsdktest.FakeHost, name string) []string {
	t.Helper()
	res, err := h.Render("objectives", protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range res.Widgets {
		if w.Kind == protocol.WidgetTable && w.Title == "Objectives" {
			for _, r := range w.Table.Cells {
				if r[0].Text == name {
					out := make([]string, len(r))
					for i, c := range r {
						out[i] = c.Text
						if c.Empty {
							out[i] = "-"
						}
					}
					return out
				}
			}
		}
	}
	return nil
}

func waitLine(t *testing.T, h *pluginsdktest.FakeHost, name string) string {
	t.Helper()
	res, err := h.Render("objectives", protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range res.Widgets {
		if w.Title == "Waiting for checks" {
			for _, l := range strings.Split(w.Text.Text, "\n") {
				if rest, ok := strings.CutPrefix(l, name+": "); ok {
					return rest
				}
			}
		}
	}
	return ""
}

func TestParseChecksTarget(t *testing.T) {
	o, err := ParseObjective(`web series=checks:api.prod target=99.9 window=7d`)
	if err != nil || o.Check != "api.prod" || o.Good != (Good{Op: OpEQ, Value: 1}) {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range []string{
		`web series=checks: target=99 window=7d`,
		`web series=checks:A! target=99 window=7d`,
		`web series=checks:a good="< 5" target=99 window=7d`,
	} {
		if _, err := ParseObjective(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestSLOChecksTarget(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{`web series=checks:web target=99 window=24h`},
	})
	now := time.Now()
	h.SetCapSeries("checks@1", map[string][]pluginsdk.SeriesPoint{"check.web.up": upPoints(now, 1, 1, 0, 1)})
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "75% good", func() bool {
		r := tableRow(t, h, "web")
		return r != nil && r[2] == "75.000%"
	})
}

func TestSLOUnboundStatus(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{
			`web series=checks:web target=99 window=24h`,
			`calm series=cpu good="< 90" target=99 window=24h`,
		},
	})
	h.SetCapUnavailable("checks@1", "no provider installed")
	h.SetSeries("cpu", points(time.Now(), 60, func(int) bool { return false }))
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "waiting and evaluated", func() bool {
		w, c := tableRow(t, h, "web"), tableRow(t, h, "calm")
		return w != nil && c != nil && w[len(w)-1] == "waiting" && c[len(c)-1] == "ok" && waitLine(t, h, "web") == "Install a checks provider such as Uptime to track this objective."
	})
	waitFor(t, "status names the wait", func() bool {
		s := h.Status()
		return strings.Contains(s.Message, "Install a checks provider such as Uptime")
	})
	if len(h.Alerts()) != 0 {
		t.Fatalf("alerts: %+v", h.Alerts())
	}
}

func TestSLOWindowLongerThanHistory(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{`web series=checks:web target=99 window=30d`},
	})
	now := time.Now()
	h.SetCapSeries("checks@1", map[string][]pluginsdk.SeriesPoint{"check.web.up": upPoints(now, 1, 1, 1, 1)})
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "history note", func() bool {
		r := tableRow(t, h, "web")
		return r != nil && r[len(r)-1] == "collecting history"
	})
	waitFor(t, "status note", func() bool { return strings.Contains(h.Status().Message, "collecting history for web") })
	if st := h.Status().State; st != "ok" {
		t.Fatalf("a window still filling is not degraded: %q", st)
	}
	if r := tableRow(t, h, "web"); r[2] != "100.000%" {
		t.Fatalf("budget not computed on available data: %v", r)
	}
}

func fakeRange(limit int64, truncate bool, all []pluginsdk.SeriesPoint, calls *int) rangeFetch {
	return func(from, to int64) ([]pluginsdk.SeriesPoint, bool, error) {
		*calls++
		if to-from > limit {
			if truncate {
				return nil, true, nil
			}
			return nil, false, fmt.Errorf("%w: reply too big", pluginsdk.ErrTooLarge)
		}
		var out []pluginsdk.SeriesPoint
		for _, p := range all {
			if p.TS >= from && p.TS <= to {
				out = append(out, p)
			}
		}
		return out, false, nil
	}
}

func hourly(from, n int64) []pluginsdk.SeriesPoint {
	var pts []pluginsdk.SeriesPoint
	for i := int64(0); i < n; i++ {
		pts = append(pts, pluginsdk.SeriesPoint{TS: from + i*3600, Min: 1, Avg: 1, Max: 1})
	}
	return pts
}

func TestChunkedSplitsOnTooLargeAndTruncated(t *testing.T) {
	const from = 1_700_000_000
	all := hourly(from, 24*30)
	for _, truncate := range []bool{false, true} {
		var calls int
		got, _, err := chunked(fakeRange(2*24*3600, truncate, all, &calls), from, from+30*24*3600, 0)
		if err != nil {
			t.Fatalf("truncate=%v: %v", truncate, err)
		}
		if len(got) != len(all) || calls < 2 {
			t.Fatalf("truncate=%v: %d points in %d calls, want %d", truncate, len(got), calls, len(all))
		}
		for i := 1; i < len(got); i++ {
			if got[i].TS <= got[i-1].TS {
				t.Fatalf("points out of order or duplicated at %d", i)
			}
		}
	}
}

func TestChunkedFailsAtMinimumChunk(t *testing.T) {
	for _, truncate := range []bool{false, true} {
		var calls int
		got, _, err := chunked(fakeRange(60, truncate, hourly(0, 100), &calls), 0, 30*24*3600, 0)
		if err == nil || got != nil {
			t.Fatalf("truncate=%v: partial data returned: %d points, %v", truncate, len(got), err)
		}
		if !strings.Contains(err.Error(), "below 1h") {
			t.Fatalf("error not clear: %v", err)
		}
		if calls > 2*30 {
			t.Fatalf("%d calls before giving up", calls)
		}
	}
}

func TestChunkedPassesOtherErrors(t *testing.T) {
	want := fmt.Errorf("%w: gone", pluginsdk.ErrUnavailable)
	_, _, err := chunked(func(int64, int64) ([]pluginsdk.SeriesPoint, bool, error) { return nil, false, want }, 0, 100, 0)
	if !errors.Is(err, pluginsdk.ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestSLOTruncatedHostReportsError(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{`web series=checks:web target=99 window=7d`},
	})
	h.SetCapSeries("checks@1", map[string][]pluginsdk.SeriesPoint{"check.web.up": upPoints(time.Now(), 1, 1)})
	h.SetCapTruncated("checks@1", true)
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "error row", func() bool {
		r := tableRow(t, h, "web")
		return r != nil && r[len(r)-1] == "error" && r[2] == "-"
	})
}

func TestChunkedStartsAtSizeAndRemembersWhatWorked(t *testing.T) {
	const from = 1_700_000_000
	const day = 24 * 3600
	all := hourly(from, 24*30)
	var calls int
	got, used, err := chunked(fakeRange(30*day, false, all, &calls), from, from+30*day, 7*24*time.Hour)
	if err != nil || len(got) != len(all) || calls != 5 || used != 7*24*time.Hour {
		t.Fatalf("%d points, %d calls, used %v, %v", len(got), calls, used, err)
	}
	calls = 0
	got, used, err = chunked(fakeRange(2*day, false, all, &calls), from, from+30*day, 7*24*time.Hour)
	if err != nil || len(got) != len(all) || used > 2*24*time.Hour || used < 24*time.Hour {
		t.Fatalf("%d points, used %v, %v", len(got), used, err)
	}
	first := calls
	calls = 0
	if _, _, err := chunked(fakeRange(2*day, false, all, &calls), from, from+30*day, used); err != nil || calls >= first {
		t.Fatalf("reusing %v took %d reads, first run took %d: %v", used, calls, first, err)
	}
}

func TestSLOWaitingResolvesOpenAlerts(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{`web series=checks:web target=99 window=24h`},
	})
	bad := make([]float64, 360)
	h.SetCapSeries("checks@1", map[string][]pluginsdk.SeriesPoint{"check.web.up": upPoints(time.Now(), bad...)})
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "burn alerts", func() bool {
		return hasAlert(h, "slo.web.fast_burn", "critical") && hasAlert(h, "slo.web.slow_burn", "warning")
	})
	h.SetCapUnavailable("checks@1", "no provider installed")
	waitFor(t, "alerts resolved while waiting", func() bool {
		return hasResolved(h, "slo.web.fast_burn") && hasResolved(h, "slo.web.slow_burn")
	})
	waitFor(t, "waiting row", func() bool {
		r := tableRow(t, h, "web")
		return r != nil && r[len(r)-1] == "waiting" && waitLine(t, h, "web") == waitInstall
	})
}

func TestSLOChooseProviderStatus(t *testing.T) {
	h := pluginsdktest.New(t, "slo", perms, map[string]any{
		"objectives": []string{`web series=checks:web target=99 window=24h`},
	})
	h.SetCapUnavailable("checks@1", "choose a provider")
	a := newApp()
	a.every = 20 * time.Millisecond
	h.Start(a.p)
	t.Cleanup(a.stop)
	waitFor(t, "choose copy", func() bool {
		r := tableRow(t, h, "web")
		return r != nil && r[len(r)-1] == "waiting" && waitLine(t, h, "web") == "Choose which plugin provides checks under Integrations → SLO." &&
			strings.Contains(h.Status().Message, "Choose which plugin provides checks under Integrations → SLO.")
	})
}

func TestWaitMessage(t *testing.T) {
	wrap := func(reason string) error {
		return fmt.Errorf("%w: %s", pluginsdk.ErrUnavailable, reason)
	}
	for _, c := range []struct{ reason, want string }{
		{"checks@1 is not available: choose a provider", "Choose which plugin provides checks under Integrations → SLO."},
		{"provider uptime is disabled", "Enable uptime under Integrations to track this objective."},
		{"provider implements checks@1.0, method needs 1.2", "Update the checks provider to track this objective."},
		{"checks@1 is not available: no provider installed", "Install a checks provider such as Uptime to track this objective."},
		{"something else entirely", "Checks are unavailable. Open Integrations → SLO to see why."},
	} {
		if got := waitMessage(wrap(c.reason)); got != c.want {
			t.Errorf("%q: got %q, want %q", c.reason, got, c.want)
		}
		if c.want != waitInstall && strings.Contains(waitMessage(wrap(c.reason)), "Install") {
			t.Errorf("%q must not say install", c.reason)
		}
	}
}
