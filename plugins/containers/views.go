package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var verbs = []string{"start", "stop", "restart"}

func active(state string) bool {
	return state == "running" || state == "restarting" || state == "paused"
}

func control(s manifest.Scope) manifest.PermScope {
	return s.Perms[manifest.PermDockerControl]
}

// allowed reports whether verb may be offered on c: granted, within the admin's targets, and fitting the container's state.
func allowed(s manifest.Scope, c protocol.ContainerView, verb string) bool {
	g := control(s)
	if !g.AllowsVerb(verb) || !manifest.TargetMatch(g.Targets, c.Name, c.Labels["trinetra.control"] == "true") {
		return false
	}
	if verb == "start" {
		return !active(c.State)
	}
	return active(c.State)
}

func ago(t, ref time.Time) string {
	d := ref.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func resultCell(r string) protocol.Cell {
	switch r {
	case "ok":
		return pluginsdk.BadgeCell("Done", "ok")
	case protocol.JobRunning:
		return pluginsdk.BadgeCell(sentence(r), "warn")
	}
	return pluginsdk.BadgeCell(sentence(r), "crit")
}

// sectionWidgets lists the recent actions on container, newest first; none when it has no history.
func sectionWidgets(container string, recent []entry, ref time.Time) []protocol.Widget {
	cols := []protocol.Column{pluginsdk.Col("Time"), {Label: "Verb", Priority: "title"}, pluginsdk.Col("User"), pluginsdk.Col("Result")}
	var cells [][]protocol.Cell
	for i := len(recent) - 1; i >= 0; i-- {
		e := recent[i]
		if e.container != container {
			continue
		}
		user := pluginsdk.EmptyCell()
		if e.user != "" || (e.plugin != "" && e.plugin != pluginID) {
			text := e.user
			if e.plugin != "" && e.plugin != pluginID {
				text += " (plugin " + e.plugin + ")"
			}
			user = pluginsdk.TextCell(text)
		}
		cells = append(cells, []protocol.Cell{pluginsdk.TextCell(ago(e.at, ref)), pluginsdk.TextCell(sentence(e.verb)), user, resultCell(e.result)})
	}
	if len(cells) == 0 {
		return nil
	}
	return []protocol.Widget{pluginsdk.TypedTable("", cols, cells)}
}
