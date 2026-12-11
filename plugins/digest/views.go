package main

import (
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
		out = append(out, pluginsdk.Compact(pluginsdk.StatTone(pluginsdk.Stat("Settings problem", cfgErr, ""), "warn")))
	}
	if lastErr != "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("Last send failed", lastErr)))
	}
	if st.LastReport == "" {
		out = append(out, pluginsdk.Compact(pluginsdk.Text("", noReport)))
	} else {
		out = append(out, pluginsdk.Code("", st.LastReport))
	}
	return append(out, pluginsdk.Compact(pluginsdk.Action("send-now", nil))), ""
}
