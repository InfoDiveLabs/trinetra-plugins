package main

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	maxAlertRows = 7
	pageWidgets  = protocol.MaxWidgetsPerSlot

	renderBudget = 1500 * time.Millisecond
	replyMargin  = 300 * time.Millisecond

	maxRowMessage = 300
	maxErrorText  = 300
	sep           = " · "
	noticeLine    = "Nothing is sent by Trinetra: each button opens GitHub with the form filled in, and you submit it there."
	noRepoLine    = "Set your repository in this plugin's settings to draft issues there and to list alerts."
)

var now = time.Now

func page(ctx context.Context, p *pluginsdk.Plugin) ([]protocol.Widget, error) {
	start := now()
	s := readSettings(p.Config())
	node := p.Hello().NodeID
	var lines []string

	resp, jerr := p.JournalErrors(protocol.ErrorsQuery{Limit: protocol.MaxErrorGroups})

	var alertRows []protocol.Widget
	if s.ownRepo != "" {
		var aerr string
		alertRows, aerr = alertWidgets(p, node, s)
		if aerr != "" {
			lines = append(lines, aerr)
		}
	}

	var rows []protocol.Widget
	if jerr != nil {
		lines = append([]string{"The error journal could not be read: " + errText(jerr) + "."}, lines...)
	} else {
		groups := slices.Clone(resp.Groups)
		slices.SortStableFunc(groups, func(a, b protocol.ErrorGroup) int { return cmp.Compare(b.Last, a.Last) })
		tried := min(len(groups), pageWidgets-1-len(alertRows))
		var c rowCounts
		rows, c = buildRows(ctx, p, groups[:tried], resp.Env, node, s, deadline(ctx, start))
		head := fmt.Sprintf("%d error groups, %d shown.", len(groups), len(rows))
		if c.unread > 0 {
			head += fmt.Sprintf(" %d could not be read.", c.unread)
		}
		if c.noDraft > 0 {
			head += fmt.Sprintf(" %d had no safe draft.", c.noDraft)
		}
		if c.late > 0 {
			head += fmt.Sprintf(" %d groups not drafted in time.", c.late)
		}
		if tried < len(groups) || resp.Truncated {
			head += " Older groups: run trinetra errors on the host."
		}
		lines = append([]string{head}, lines...)
	}

	switch {
	case s.ownRepo != "":
		lines = append(lines, "Drafts for your repository go to "+s.ownRepo+".")
	case s.ownRepoOff != "":
		lines = append(lines, s.ownRepoOff)
	default:
		lines = append(lines, noRepoLine)
	}
	lines = append(lines, noticeLine)

	out := []protocol.Widget{pluginsdk.Text("Issue drafts", cutBytes(strings.Join(lines, "\n"), protocol.MaxWidgetString))}
	out = append(out, alertRows...)
	return append(out, rows...), nil
}

func deadline(ctx context.Context, start time.Time) time.Time {
	d := start.Add(renderBudget)
	if dl, ok := ctx.Deadline(); ok && dl.Add(-replyMargin).Before(d) {
		d = dl.Add(-replyMargin)
	}
	return d
}

type rowCounts struct{ unread, noDraft, late int }

func buildRows(ctx context.Context, p *pluginsdk.Plugin, groups []protocol.ErrorGroup, env protocol.ErrorEnv, node string, s settings, deadline time.Time) ([]protocol.Widget, rowCounts) {
	var rows []protocol.Widget
	var c rowCounts
	for i, g := range groups {
		if ctx.Err() != nil || now().After(deadline) {
			c.late = len(groups) - i
			break
		}
		d, err := p.JournalError(g.ErrID)
		if err != nil {
			c.unread++
			continue
		}
		if w := errorRow(d, env, node, s); w.Kind != "" {
			rows = append(rows, w)
		} else {
			c.noDraft++
		}
	}
	return rows, c
}

func alertWidgets(p *pluginsdk.Plugin, node string, s settings) ([]protocol.Widget, string) {
	active, aerr := p.ActiveAlerts()
	hist, herr := p.AlertHistory(now().Add(-24*time.Hour).Unix(), 0, 20)
	var msg string
	if err := cmp.Or(aerr, herr); err != nil {
		msg = "Alerts could not be read: " + errText(err) + "."
	}
	newest := func(a, b protocol.AlertRecord) int { return cmp.Compare(b.Time, a.Time) }
	slices.SortStableFunc(active, newest)
	slices.SortStableFunc(hist, newest)
	seen := map[string]bool{}
	var rows []protocol.Widget
	add := func(recs []protocol.AlertRecord, isActive bool) {
		for _, a := range recs {
			if len(rows) == maxAlertRows || seen[a.Key] {
				continue
			}
			seen[a.Key] = true
			if w := alertRow(a, isActive, node, s); w.Kind != "" {
				rows = append(rows, w)
			}
		}
	}
	add(active, true)
	add(hist, false)
	return rows, msg
}

func errorRow(d protocol.ErrorDetail, env protocol.ErrorEnv, node string, s settings) protocol.Widget {
	first, _, _ := strings.Cut(strings.ReplaceAll(d.Message, "\r", "\n"), "\n")
	parts := []string{
		cutRunes(strings.TrimSpace(oneLine(first)), maxRowMessage),
		fmt.Sprintf("%d×", d.Count),
		"first " + when(d.First),
		"last " + when(d.Last),
	}
	if len(d.Hosts) > 0 {
		parts = append(parts, oneLine(strings.Join(d.Hosts, ", ")))
	}
	links := []protocol.Link{{Label: "Draft Trinetra bug", URL: trinetraDraft(d, env, node, s.labelsTrinetra)}}
	if s.ownRepo != "" {
		links = append(links, protocol.Link{Label: label("Draft issue in " + s.ownRepo), URL: ownErrorDraft(s.ownRepo, d, env, node, s.labelsOwn)})
	}
	links = append(links, protocol.Link{Label: "Search existing", URL: searchURL(searchID(d, newestOccurrence(d)))})
	w, ok := linkRow(title(oneLine(d.Component)+sep+oneLine(d.ErrID)), cutBytes(strings.Join(parts, sep), protocol.MaxWidgetString), d.ErrID, links...)
	if !ok {
		return protocol.Widget{}
	}
	return w
}

func alertRow(a protocol.AlertRecord, active bool, node string, s settings) protocol.Widget {
	name := cmp.Or(a.Title, a.Kind, a.Key)
	state := when(a.Time)
	if active {
		state = "active"
	}
	text := cutBytes(oneLine(strings.Join([]string{name, a.Severity, state}, sep)), protocol.MaxWidgetString)
	link := protocol.Link{Label: label("Draft issue in " + s.ownRepo), URL: alertDraft(s.ownRepo, a, node, s.labelsOwn)}
	w, ok := linkRow(title("Alert"+sep+oneLine(a.Key)), text, "", link)
	if !ok {
		return protocol.Widget{}
	}
	return w
}

func when(t int64) string {
	return time.Unix(t, 0).UTC().Format("2006-01-02 15:04 UTC")
}

func title(s string) string { return cutBytes(s, protocol.MaxWidgetString) }

func label(s string) string {
	s = oneLine(s)
	if len(s) <= protocol.MaxLinkLabel {
		return s
	}
	return cutBytes(s, protocol.MaxLinkLabel-len("…")) + "…"
}

func errText(err error) string {
	return cutRunes(strings.TrimSpace(oneLine(err.Error())), maxErrorText)
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
