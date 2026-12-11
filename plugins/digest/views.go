package main

import (
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
)

const noReport = "No report has been sent yet."

// page returns the last report as code with a Send now button, or no widgets and state unconfigured while the settings are invalid.
func (a *app) page() ([]pluginsdk.Widget, string) {
	a.mu.Lock()
	st, lastErr, cfgErr := a.st, a.err, a.cfgErr
	a.mu.Unlock()
	if cfgErr != "" {
		return nil, "unconfigured"
	}
	var out []pluginsdk.Widget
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
