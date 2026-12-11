package main

import (
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
)

const noReport = "No report has been sent yet."

// page returns the last report as code with a Send now button, led by any settings or send problem.
func (a *app) page() ([]pluginsdk.Widget, string) {
	a.mu.Lock()
	st, lastErr, cfgErr := a.st, a.err, a.cfgErr
	a.mu.Unlock()
	var out []pluginsdk.Widget
	if cfgErr != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Settings problem", cfgErr)))
	}
	if lastErr != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Last send failed", lastErr)))
	}
	if line := a.scheduleLine(st, cfgErr == ""); line != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("", line)))
	}
	if st.LastReport == "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("", noReport)))
	} else {
		out = append(out, pluginsdk.Code("", st.LastReport))
	}
	return append(out, pluginsdk.Compact(pluginsdk.Action("send-now", nil))), ""
}

// scheduleLine says how often the report goes out, when the next one is due and when the shown one was sent.
func (a *app) scheduleLine(st state, scheduleValid bool) string {
	a.mu.Lock()
	sc := a.sched
	a.mu.Unlock()
	const layout = "Mon 2 Jan 15:04 MST"
	var parts []string
	if scheduleValid && sc.Loc != nil {
		freq := "Daily"
		if sc.Weekly {
			freq = "Weekly"
		}
		parts = append(parts, freq+", next report "+sc.Next(a.now()).In(sc.Loc).Format(layout)+".")
	}
	if st.LastReport != "" && st.LastReportAt != 0 {
		loc := time.UTC
		if sc.Loc != nil {
			loc = sc.Loc
		}
		parts = append(parts, "This report was sent "+time.Unix(st.LastReportAt, 0).In(loc).Format(layout)+".")
	}
	return strings.Join(parts, " ")
}
