package main

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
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
		s = strings.ToValidUTF8(s[:117], "") + "..."
	}
	if s == "" {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(s)
}

// groupID derives a valid, unique group id for check number i.
func groupID(i int) string { return fmt.Sprintf("c%d", i+1) }

// pageWidgets returns the check table and, per check, its copyable snippets; without a token secret or checks it returns nothing and state "unconfigured".
func pageWidgets(checks []checkView, base string, configured bool) (ws []pluginsdk.Widget, state string) {
	if !configured || len(checks) == 0 {
		return nil, "unconfigured"
	}
	cols := []pluginsdk.Column{
		{Label: "Check", Priority: "title"},
		{Label: "State"},
		{Label: "Last ping", Align: "end"},
		{Label: "Next due", Align: "end"},
		{Label: "Last output", Wrap: true, Mono: true, Priority: "low"},
	}
	cells := make([][]pluginsdk.Cell, 0, len(checks))
	for _, r := range checks {
		cells = append(cells, []pluginsdk.Cell{pluginsdk.TextCell(r.Name), stateCell(r.Status), timeCell(r.LastPing), timeCell(r.NextDue), outputCell(r.Output)})
	}
	ws = append(ws, pluginsdk.TypedTable("Checks", cols, cells))
	for i, r := range checks {
		ws = append(ws, pluginsdk.Grouped(groupID(i), Snippets(pingURL(base, r.Token), r.Name)...)...)
	}
	return ws, ""
}

// Snippets returns the ping URL and copy-paste integrations for check name, as code widgets.
func Snippets(url, name string) []pluginsdk.Widget {
	curl := "curl -fsS -m 10 --retry 3 "
	return []pluginsdk.Widget{
		pluginsdk.Code(name+" ping URL", url),
		pluginsdk.Code("curl", strings.Join([]string{
			"# success",
			curl + url,
			"# signal the start, then report the exit code and the last output",
			curl + url + "/start",
			"./job.sh > /tmp/job.log 2>&1",
			curl + "--data-binary @/tmp/job.log " + url + "/$?",
		}, "\n")),
		pluginsdk.Code("restic", "restic backup /data && "+curl+url),
		pluginsdk.Code("borgmatic", "# in the borgmatic configuration\nhealthchecks:\n    ping_url: "+url),
		pluginsdk.Code("Proxmox backup (vzdump hook script)", strings.Join([]string{
			"# /usr/local/bin/vzdump-hook.sh, then add: script: /usr/local/bin/vzdump-hook.sh to /etc/vzdump.conf",
			"#!/bin/bash",
			`case "$1" in`,
			"  job-start) " + curl + url + "/start ;;",
			"  job-end) " + curl + url + " ;;",
			"  job-abort) " + curl + url + "/fail ;;",
			"esac",
			"exit 0",
		}, "\n")),
	}
}
