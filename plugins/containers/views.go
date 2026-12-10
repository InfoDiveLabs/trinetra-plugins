package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var verbs = []string{"start", "stop", "restart"}

const noTargetsText = "No containers are selected for control. Choose them on the plugin's page."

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

func offered(s manifest.Scope, c protocol.ContainerView) []string {
	var out []string
	for _, v := range verbs {
		if allowed(s, c, v) {
			out = append(out, v)
		}
	}
	return out
}

// rowTarget reports whether name passes the host's row target check.
func rowTarget(name string) bool {
	if len(name) == 0 || len(name) > 200 || name[0] == ' ' || name[len(name)-1] == ' ' || strings.Contains(name, "  ") {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] > 0x7e {
			return false
		}
	}
	return true
}

const maxNameCell = 200

// cell cuts s to at most maxNameCell bytes on a rune boundary, ending in an ellipsis when cut.
func cell(s string) string {
	if len(s) <= maxNameCell {
		return s
	}
	cut := maxNameCell - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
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

func pageWidgets(cs []protocol.ContainerView, s manifest.Scope, role manifest.Role, recent []entry, ref time.Time) []protocol.Widget {
	cs = slices.Clone(cs)
	slices.SortStableFunc(cs, func(a, b protocol.ContainerView) int {
		if ra, rb := active(a.State), active(b.State); ra != rb {
			if ra {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	running, paused := 0, 0
	for _, c := range cs {
		switch {
		case c.State == "paused":
			paused++
		case active(c.State):
			running++
		}
	}
	status := fmt.Sprintf("%d running, %d stopped", running, len(cs)-running-paused)
	if paused > 0 {
		status += fmt.Sprintf(", %d paused", paused)
	}
	ws := []protocol.Widget{pluginsdk.Text("", status)}

	admin := role == manifest.RoleAdmin
	targeted := len(control(s).Targets) > 0
	if admin && !targeted {
		ws = append(ws, pluginsdk.Text("", noTargetsText))
	}
	total := len(cs)
	if len(cs) > protocol.MaxActionRows {
		cs = cs[:protocol.MaxActionRows]
	}
	t := &protocol.TableWidget{Columns: []string{"Name", "State", "Health", "Image", "Project", "Restarts", "Started"}, Rows: [][]string{}}
	withActions := admin && targeted
	for _, c := range cs {
		started := ""
		if active(c.State) && c.StartedAt > 0 {
			started = ago(time.Unix(c.StartedAt, 0), ref)
		}
		t.Rows = append(t.Rows, []string{cell(c.Name), c.State, c.Health, c.Image, c.ComposeProject, strconv.Itoa(c.Restarts), started})
		if !withActions {
			continue
		}
		if rowTarget(c.Name) {
			t.RowActions = append(t.RowActions, offered(s, c))
			t.RowTargets = append(t.RowTargets, c.Name)
		} else {
			t.RowActions = append(t.RowActions, nil)
			t.RowTargets = append(t.RowTargets, "-")
		}
	}
	ws = append(ws, protocol.Widget{Kind: protocol.WidgetTable, Title: "Containers", Table: t})
	if total > len(cs) {
		ws = append(ws, pluginsdk.Text("", fmt.Sprintf("Showing %d of %d containers.", len(cs), total)))
	}
	if len(recent) == 0 {
		ws = append(ws, pluginsdk.Text("Recent actions", "No container actions since the plugin started."))
		return ws
	}
	rt := &protocol.TableWidget{Columns: []string{"Time", "Container", "Verb", "User", "Result"}}
	for i := len(recent) - 1; i >= 0; i-- {
		e := recent[i]
		user := e.user
		if e.plugin != "" && e.plugin != pluginID {
			user += " (plugin " + e.plugin + ")"
		}
		rt.Rows = append(rt.Rows, []string{ago(e.at, ref), e.container, e.verb, user, e.result})
	}
	return append(ws, protocol.Widget{Kind: protocol.WidgetTable, Title: "Recent actions", Table: rt})
}
