package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
)

const certHorizonDays = 30

// Store holds the configured checks and their latest results for the views.
type Store struct {
	mu     sync.Mutex
	checks []Check
	res    map[string]Result
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{res: map[string]Result{}} }

// SetChecks replaces the check list and drops results of checks that are gone.
func (s *Store) SetChecks(cs []Check) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checks = append([]Check(nil), cs...)
	keep := map[string]Result{}
	for _, c := range cs {
		if r, ok := s.res[c.Name]; ok {
			keep[c.Name] = r
		}
	}
	s.res = keep
}

// Record stores the latest result for c.
func (s *Store) Record(c Check, r Result) {
	s.mu.Lock()
	s.res[c.Name] = r
	s.mu.Unlock()
}

// Snapshot returns copies of the checks and results.
func (s *Store) Snapshot() ([]Check, map[string]Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]Result, len(s.res))
	for k, v := range s.res {
		res[k] = v
	}
	return append([]Check(nil), s.checks...), res
}

func latencyText(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) + " ms" }

// Notes carries the plugin's limit warnings into the checks page.
type Notes struct {
	Lines      []string
	Unrecorded map[string]bool
}

func stateCell(r Result, ran bool) pluginsdk.Cell {
	switch {
	case !ran:
		return pluginsdk.BadgeCell("unknown", "muted")
	case r.OK:
		return pluginsdk.BadgeCell("up", "ok")
	}
	return pluginsdk.BadgeCell("down", "crit")
}

func daysCell(r Result, ran bool) pluginsdk.Cell {
	switch {
	case ran && r.HasDomain:
		return pluginsdk.TextCell(fmt.Sprintf("%.0f", r.DomainDays))
	case ran && r.HasCert:
		return pluginsdk.TextCell(fmt.Sprintf("%.0f", r.CertDays))
	}
	return pluginsdk.EmptyCell()
}

func reasonCell(r Result, ran, unrecorded bool) pluginsdk.Cell {
	var parts []string
	if ran && !r.OK && r.Detail != "" {
		parts = append(parts, r.Detail)
	}
	if unrecorded {
		parts = append(parts, "not recorded: series limit")
	}
	if len(parts) == 0 {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(strings.Join(parts, "; "))
}

func agoCell(r Result, ran bool, now time.Time) pluginsdk.Cell {
	if !ran || r.At.IsZero() {
		return pluginsdk.EmptyCell()
	}
	d := now.Sub(r.At)
	switch {
	case d < time.Minute:
		return pluginsdk.TextCell("now")
	case d < time.Hour:
		return pluginsdk.TextCell(fmt.Sprintf("%dm ago", int(d.Minutes())))
	case d < 48*time.Hour:
		return pluginsdk.TextCell(fmt.Sprintf("%dh ago", int(d.Hours())))
	}
	return pluginsdk.TextCell(fmt.Sprintf("%dd ago", int(d.Hours()/24)))
}

func latencySeries(checks []Check) []pluginsdk.SeriesRef {
	var series []pluginsdk.SeriesRef
	for _, c := range checks {
		if len(series) == pluginsdk.MaxSeriesPerChart {
			break
		}
		if c.Kind == KindTLS || c.Kind == KindDomain {
			continue
		}
		series = append(series, pluginsdk.Series(seriesNames(c)[1], c.Name))
	}
	return series
}

// ChecksPage renders the checks table, the latency chart and the objectives; with no checks it returns nothing and state "unconfigured".
func ChecksPage(checks []Check, res map[string]Result, n *Notes, slo map[string]SLOState, now time.Time) ([]pluginsdk.Widget, string) {
	if len(checks) == 0 {
		return nil, "unconfigured"
	}
	cols := []pluginsdk.Column{
		{Label: "Check", Priority: "title"},
		{Label: "Type", Priority: "low"},
		{Label: "State"},
		{Label: "Latency", Align: "end", Mono: true},
		{Label: "Days left", Align: "end", Priority: "low"},
		{Label: "Target", Wrap: true, Priority: "low"},
		{Label: "Reason", Wrap: true},
		{Label: "Last check", Align: "end"},
	}
	cells := make([][]pluginsdk.Cell, 0, len(checks))
	for _, c := range checks {
		r, ran := res[c.Name]
		lat := pluginsdk.EmptyCell()
		if ran && r.OK {
			lat = pluginsdk.TextCell(latencyText(r.Latency))
		}
		cells = append(cells, []pluginsdk.Cell{pluginsdk.TextCell(c.Name), pluginsdk.TextCell(string(c.Kind)), stateCell(r, ran), lat, daysCell(r, ran), pluginsdk.TextCell(c.Target), reasonCell(r, ran, n != nil && n.Unrecorded[c.Name]), agoCell(r, ran, now)})
	}
	var out []pluginsdk.Widget
	if n != nil && len(n.Lines) > 0 {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Limits", strings.Join(n.Lines, "\n"))))
	}
	out = append(out, pluginsdk.TypedTable("Checks", cols, cells))
	if series := latencySeries(checks); len(series) > 0 {
		out = append(out, pluginsdk.Timeseries("Latency", "ms", series...))
	}
	return append(out, Objectives(checks, slo)...), ""
}

// pageWidgets assembles the checks page; the node cap keeps its widget count within the host limit.
func pageWidgets(checks []Check, res map[string]Result, n *Notes, slo map[string]SLOState, nodes []locNode, cells map[string]map[string]string, now time.Time) ([]pluginsdk.Widget, string) {
	ws, state := ChecksPage(checks, res, n, slo, now)
	if state != "" {
		return nil, state
	}
	ws = append(ws, LocationTables(checks, nodes, cells)...)
	return ws, ""
}

func downCount(checks []Check, res map[string]Result) int {
	down := 0
	for _, c := range checks {
		if r, ran := res[c.Name]; ran && !r.OK {
			down++
		}
	}
	return down
}

// panelWidgets renders the dashboard panel: the latency chart, plus the expiring-certs stat when any cert is near expiry; no checks, no widgets.
func panelWidgets(checks []Check, res map[string]Result) []pluginsdk.Widget {
	if len(checks) == 0 {
		return nil
	}
	n := 0
	for _, r := range res {
		if r.HasCert && r.CertDays < certHorizonDays {
			n++
		}
	}
	stat := pluginsdk.Stat("", strconv.Itoa(n), "")
	noun := "certs"
	if n == 1 {
		noun = "cert"
	}
	stat.Stat.Hint = fmt.Sprintf("%s expiring within %d days", noun, certHorizonDays)
	tone := "ok"
	if n > 0 {
		tone = "warn"
	}
	var ws []pluginsdk.Widget
	if series := latencySeries(checks); len(series) > 0 {
		ws = append(ws, pluginsdk.Bare(pluginsdk.Timeseries("", "ms", series...)))
	}
	if n > 0 {
		ws = append(ws, pluginsdk.Bare(pluginsdk.StatTone(stat, tone)))
	}
	return pluginsdk.Grouped("uptime", ws...)
}

// statWidget is the dashboard tile counting checks that are down; no checks, no tile.
func statWidget(down, total int) []pluginsdk.Widget {
	if total == 0 {
		return nil
	}
	w := pluginsdk.Stat("", strconv.Itoa(down), "")
	noun := "checks"
	if total == 1 {
		noun = "check"
	}
	w.Stat.Hint = fmt.Sprintf("of %d %s", total, noun)
	w.Stat.Href = pluginsdk.RefPage("checks")
	tone := "ok"
	if down > 0 {
		tone = "crit"
	}
	return []pluginsdk.Widget{pluginsdk.StatTone(w, tone)}
}
