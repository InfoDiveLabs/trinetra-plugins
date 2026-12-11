package main

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

type checkView = Row

func baseURL(publicURL, listen string) string {
	if u := strings.TrimRight(strings.TrimSpace(publicURL), "/"); u != "" {
		return u
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://HOST:9470"
	}
	return "http://HOST:" + port
}

func pingURL(base, token string) string { return base + "/ping/" + token }

var pageNow = time.Now

func spanText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d d", int(d.Hours()/24))
}

func dueCell(t time.Time) pluginsdk.Cell {
	if t.IsZero() {
		return pluginsdk.EmptyCell()
	}
	if d := pageNow().Sub(t); d > 0 {
		c := pluginsdk.TextCell("overdue " + spanText(d))
		c.Tone = "crit"
		return c
	}
	return pluginsdk.TextCell("in " + spanText(t.Sub(pageNow())))
}

func timeCell(t time.Time) pluginsdk.Cell {
	if t.IsZero() {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(t.UTC().Format("2006-01-02 15:04 UTC"))
}

func stateCell(status string) pluginsdk.Cell {
	switch status {
	case "up":
		return pluginsdk.BadgeCell("up", "ok")
	case "late":
		return pluginsdk.BadgeCell("late", "crit")
	case "failed":
		return pluginsdk.BadgeCell("failed", "crit")
	}
	return pluginsdk.BadgeCell("waiting", "muted")
}

func outputCell(s string) pluginsdk.Cell {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 120 {
		s = strings.ToValidUTF8(s[:117], "") + "…"
	}
	if s == "" {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(s)
}

// checkID is the name when it is a valid link parameter value, else "n<index>".
func checkID(name string, i int) string {
	if protocol.ValidPageParam("check", name) {
		return name
	}
	return fmt.Sprintf("n%d", i)
}

// pageWidgets returns the check table and the snippets of the selected check (the first when selected is unknown); without a token secret or checks it returns nothing and state "unconfigured".
func pageWidgets(checks []checkView, base string, configured bool, selected string) (ws []pluginsdk.Widget, state string) {
	if !configured || len(checks) == 0 {
		return nil, "unconfigured"
	}
	cols := []pluginsdk.Column{
		{Label: "Check", Priority: "title"},
		{Label: "State"},
		{Label: "Last ping", Align: "end"},
		{Label: "Next due", Align: "end"},
		{Label: "Last output", Wrap: true, Mono: true, Priority: "low"},
		{Label: "Set up"},
	}
	cells := make([][]pluginsdk.Cell, 0, len(checks))
	pickIdx := 0
	for i, r := range checks {
		if checkID(r.Name, i) == selected {
			pickIdx = i
			break
		}
	}
	pick := checks[pickIdx]
	for i, r := range checks {
		id := checkID(r.Name, i)
		link := pluginsdk.LinkCell("Show setup", pluginsdk.RefPageParam("checks", "check", id))
		if i == pickIdx {
			link = pluginsdk.TextCell("Showing")
			link.Tone = "muted"
		}
		cells = append(cells, []pluginsdk.Cell{pluginsdk.TextCell(r.Name), stateCell(r.Status), timeCell(r.LastPing), dueCell(r.NextDue), outputCell(r.Output), link})
	}
	if strings.Contains(base, "://HOST:") {
		ws = append(ws, pluginsdk.Compact(pluginsdk.Text("Ping address", "Replace HOST in these snippets with this server's address, or set Public URL in Heartbeat settings so they are ready to paste.")))
	}
	ws = append(ws, pluginsdk.TypedTable("Checks", cols, cells))
	ws = append(ws, pluginsdk.Grouped("setup", Snippets(pingURL(base, pick.Token), pick.Name)...)...)
	return ws, ""
}

// Snippets returns the ping URL and copy-paste integrations for check name, as code widgets.
func Snippets(u, name string) []pluginsdk.Widget {
	curl := "curl -fsS -m 10 --retry 3 "
	return []pluginsdk.Widget{
		pluginsdk.Code(name+" ping URL", u),
		pluginsdk.Code("curl", strings.Join([]string{
			"# success",
			curl + u,
			"# signal the start, then report the exit code and the last output",
			curl + u + "/start",
			"./job.sh > /tmp/job.log 2>&1",
			curl + "--data-binary @/tmp/job.log " + u + "/$?",
		}, "\n")),
		pluginsdk.Code("restic", "restic backup /data && "+curl+u),
		pluginsdk.Code("borgmatic", "# in the borgmatic configuration\nhealthchecks:\n    ping_url: "+u),
		pluginsdk.Code("Proxmox backup (vzdump hook script)", strings.Join([]string{
			"# /usr/local/bin/vzdump-hook.sh, then add: script: /usr/local/bin/vzdump-hook.sh to /etc/vzdump.conf",
			"#!/bin/bash",
			`case "$1" in`,
			"  job-start) " + curl + u + "/start ;;",
			"  job-end) " + curl + u + " ;;",
			"  job-abort) " + curl + u + "/fail ;;",
			"esac",
			"exit 0",
		}, "\n")),
	}
}
