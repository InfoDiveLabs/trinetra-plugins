package main

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	maxRowMessage = 300
	maxErrorText  = 300
	maxAlertKey   = 200
	maxOrigins    = 20
	maxOriginLen  = 253
	replyMargin   = 300 * time.Millisecond
	alertWindow   = 30 * 24 * time.Hour
	sep           = " · "

	noticeLine    = "Nothing is sent by Trinetra: each button opens GitHub with the form filled in, and you submit it there."
	noRepoLine    = "Set your repository in this plugin's settings to open issues for alerts."
	noErrorLine   = "That error is no longer in the journal."
	noAlertLine   = "That alert is no longer in the history."
	lateErrorLine = "The error could not be read in time. Try again in a moment."
	lateAlertLine = "The alert could not be read in time. Try again in a moment."
)

var (
	now = time.Now

	readError  = func(p *pluginsdk.Plugin, id string) (protocol.ErrorDetail, error) { return p.JournalError(id) }
	readAlerts = func(p *pluginsdk.Plugin) ([]protocol.AlertRecord, error) {
		active, aerr := p.ActiveAlerts()
		hist, herr := p.AlertHistory(now().Add(-alertWindow).Unix(), 0, protocol.MaxAlertHistory)
		return append(active, hist...), cmp.Or(aerr, herr)
	}
)

func draftAction(ctx context.Context, p *pluginsdk.Plugin, req protocol.ActionRequest) (protocol.ActionResult, error) {
	id := req.Params["target"]
	if !errIDRe.MatchString(id) {
		return protocol.ActionResult{Message: noErrorLine}, nil
	}
	read := readError
	d, err, late := within(ctx, func() (protocol.ErrorDetail, error) { return read(p, id) })
	switch {
	case late:
		return protocol.ActionResult{Message: lateErrorLine}, nil
	case err != nil && strings.Contains(err.Error(), "no error with id"):
		return protocol.ActionResult{Message: noErrorLine}, nil
	case err != nil:
		return protocol.ActionResult{Message: "The error could not be read: " + errText(err) + ". Try again in a moment."}, nil
	case d.ErrID != id:
		return protocol.ActionResult{Message: noErrorLine}, nil
	}
	d.Hosts = withOrigins(d.Hosts, req.Params["origin"])
	s := readSettings(p.Config())
	hello := p.Hello()
	node := hello.NodeID
	env := protocol.ErrorEnv{Version: cmp.Or(d.Version, hello.TrinetraVersion), OS: runtime.GOOS, Arch: runtime.GOARCH}
	links := []protocol.Link{{Label: "Draft Trinetra bug", URL: trinetraDraft(d, env, node, s.labelsTrinetra)}}
	if s.ownRepo != "" {
		links = append(links, protocol.Link{Label: label("Draft in " + s.ownRepo), URL: ownErrorDraft(s.ownRepo, d, env, node, s.labelsOwn)})
	}
	links = append(links, protocol.Link{Label: "Search existing", URL: searchURL(searchID(d, newestOccurrence(d)))})
	w := linkRow(title(oneLine(d.Component)+sep+oneLine(d.ErrID)), errorText(d), d.ErrID, links...)
	return protocol.ActionResult{OK: true, Message: noticeLine, Widgets: []protocol.Widget{w}}, nil
}

func openIssueAction(ctx context.Context, p *pluginsdk.Plugin, req protocol.ActionRequest) (protocol.ActionResult, error) {
	s := readSettings(p.Config())
	if s.ownRepo == "" {
		msg := noRepoLine
		if s.ownRepoOff != "" {
			msg = s.ownRepoOff
		}
		link := protocol.Link{Label: "Open settings", URL: pluginsdk.RefSettings()}
		return protocol.ActionResult{Message: msg, Widgets: []protocol.Widget{pluginsdk.Link("Repository", "", link)}}, nil
	}
	key := req.Params["target"]
	if key == "" || len(key) > maxAlertKey || !utf8.ValidString(key) {
		return protocol.ActionResult{Message: noAlertLine}, nil
	}
	read := readAlerts
	recs, err, late := within(ctx, func() ([]protocol.AlertRecord, error) { return read(p) })
	if late {
		return protocol.ActionResult{Message: lateAlertLine}, nil
	}
	i := slices.IndexFunc(recs, func(a protocol.AlertRecord) bool { return a.Key == key })
	if i < 0 {
		if err != nil {
			return protocol.ActionResult{Message: "Alerts could not be read: " + errText(err) + ". Try again in a moment."}, nil
		}
		return protocol.ActionResult{Message: noAlertLine}, nil
	}
	a := recs[i]
	link := protocol.Link{Label: label("Draft in " + s.ownRepo), URL: alertDraft(s.ownRepo, a, p.Hello().NodeID, s.labelsOwn)}
	w := linkRow(title("Alert"+sep+oneLine(a.Key)), alertText(a), "", link)
	return protocol.ActionResult{OK: true, Message: noticeLine, Widgets: []protocol.Widget{w}}, nil
}

// within runs f and gives up shortly before ctx ends, so the reply always fits the action budget.
func within[T any](ctx context.Context, f func() (T, error)) (v T, err error, late bool) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{v, err}
	}()
	var timeout <-chan time.Time
	if dl, ok := ctx.Deadline(); ok {
		t := time.NewTimer(time.Until(dl) - replyMargin)
		defer t.Stop()
		timeout = t.C
	}
	select {
	case r := <-ch:
		return r.v, r.err, false
	case <-timeout:
	case <-ctx.Done():
	}
	return v, nil, true
}

func withOrigins(hosts []string, origin string) []string {
	out := slices.Clone(hosts)
	added := 0
	for _, h := range strings.Split(origin, ",") {
		h = strings.TrimSpace(h)
		if added == maxOrigins {
			break
		}
		if h == "" || len(h) > maxOriginLen || slices.Contains(out, h) {
			continue
		}
		out = append(out, h)
		added++
	}
	return out
}

func errorText(d protocol.ErrorDetail) string {
	first, _, _ := strings.Cut(strings.ReplaceAll(d.Message, "\r", "\n"), "\n")
	parts := []string{
		cutRunes(strings.TrimSpace(oneLine(first)), maxRowMessage),
		fmt.Sprintf("%d×", d.Count),
		"first " + when(d.First),
		"last " + when(d.Last),
	}
	return cutBytes(strings.Join(parts, sep), protocol.MaxWidgetString)
}

func alertText(a protocol.AlertRecord) string {
	name := cmp.Or(a.Title, a.Kind, a.Key)
	return cutBytes(oneLine(strings.Join([]string{name, a.Severity, when(a.Time)}, sep)), protocol.MaxWidgetString)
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
