package main

import (
	"context"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var granted = []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}

const testNow = 1765460000

func fixClock(t *testing.T) {
	t.Helper()
	old := now
	now = func() time.Time { return time.Unix(testNow, 0) }
	t.Cleanup(func() { now = old })
}

func startActions(t *testing.T, config map[string]any, setup func(h *pluginsdktest.FakeHost)) *pluginsdktest.FakeHost {
	t.Helper()
	fixClock(t)
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	h := pluginsdktest.New(t, pluginID, granted, config)
	h.SetManifest(m)
	if setup != nil {
		setup(h)
	}
	h.Start(newPlugin())
	return h
}

func countReads(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	old := readError
	readError = func(p *pluginsdk.Plugin, id string) (protocol.ErrorDetail, error) {
		n.Add(1)
		return old(p, id)
	}
	t.Cleanup(func() { readError = old })
	return &n
}

func journalWith(d protocol.ErrorDetail) func(h *pluginsdktest.FakeHost) {
	return func(h *pluginsdktest.FakeHost) {
		h.SetJournalErrors(protocol.ErrorsResponse{Groups: []protocol.ErrorGroup{d.ErrorGroup}, Env: testEnv},
			map[string]protocol.ErrorDetail{d.ErrID: d})
	}
}

func invoke(t *testing.T, h *pluginsdktest.FakeHost, action, target string, params map[string]string) protocol.ActionResult {
	t.Helper()
	p := map[string]string{"target": target}
	for k, v := range params {
		p[k] = v
	}
	res, err := h.Invoke(protocol.ActionRequest{Action: action, Params: p})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func linkLabels(w protocol.Widget) []string {
	var out []string
	for _, l := range w.Link.Links {
		out = append(out, l.Label)
	}
	return out
}

func eq(a, b []string) bool { return strings.Join(a, "\x00") == strings.Join(b, "\x00") }

func TestDraftActionOneError(t *testing.T) {
	reads := countReads(t)
	d := realDetail()
	d.Message = "dial tcp web2:5432: connect: refused, after a retry on web1"
	h := startActions(t, nil, journalWith(d))
	h.RefuseMethod(protocol.MethodErrors)
	res := invoke(t, h, "draft", d.ErrID, map[string]string{"origin": "web1,web2"})
	if !res.OK || res.Message != "Nothing is sent by Trinetra: each button opens GitHub with the form filled in, and you submit it there." {
		t.Fatalf("result %+v", res)
	}
	if len(res.Widgets) != 1 || res.Widgets[0].Link == nil {
		t.Fatalf("widgets %+v", res.Widgets)
	}
	w := res.Widgets[0]
	if !eq(linkLabels(w), []string{"Draft Trinetra bug", "Search existing"}) {
		t.Errorf("labels %v", linkLabels(w))
	}
	if got := reads.Load(); got != 1 {
		t.Errorf("%d journal reads", got)
	}
	for _, l := range w.Link.Links {
		if err := hostLinkOK(l.URL); err != nil {
			t.Errorf("%s: %v", l.Label, err)
		}
	}
	body := parseDraft(t, w.Link.Links[0].URL)
	for _, name := range []string{"web1", "web2"} {
		if strings.Contains(body.body+body.title, name) {
			t.Errorf("draft names %s: %q", name, body.body)
		}
	}
}

func TestDraftActionOwnRepo(t *testing.T) {
	d := realDetail()
	h := startActions(t, map[string]any{"own_repo": "acme/infra"}, journalWith(d))
	res := invoke(t, h, "draft", d.ErrID, nil)
	if !res.OK || len(res.Widgets) != 1 || !eq(linkLabels(res.Widgets[0]), []string{"Draft Trinetra bug", "Draft in acme/infra", "Search existing"}) {
		t.Fatalf("result %+v", res)
	}
}

func TestDraftActionUnknownOrOddTarget(t *testing.T) {
	reads := countReads(t)
	d := realDetail()
	h := startActions(t, nil, journalWith(d))
	for _, target := range []string{"", "zz", strings.Repeat("a", 200), "../x", d.ErrID + "&labels=x", " " + d.ErrID, strings.ToUpper(d.ErrID)} {
		res := invoke(t, h, "draft", target, nil)
		if res.OK || res.Message != "That error is no longer in the journal." || len(res.Widgets) != 0 {
			t.Errorf("%q: %+v", target, res)
		}
	}
	if got := reads.Load(); got != 0 {
		t.Errorf("%d journal reads for malformed targets", got)
	}
	res := invoke(t, h, "draft", "0123456789ab", nil)
	if res.OK || res.Message != "That error is no longer in the journal." || len(res.Widgets) != 0 {
		t.Errorf("unknown id: %+v", res)
	}
	if got := reads.Load(); got != 1 {
		t.Errorf("%d journal reads for one lookup", got)
	}
}

func TestDraftActionOriginIsBounded(t *testing.T) {
	var origins []string
	for range 100 {
		origins = append(origins, strings.Repeat("h", 400))
	}
	got := withOrigins([]string{"web-1"}, strings.Join(origins, ",")+", ,web-1")
	if len(got) != 1 {
		t.Errorf("hosts %v", got)
	}
	many := withOrigins(nil, strings.Repeat("a,b,c,d,e,f,g,h,i,j,k,l,m,n,o,p,q,r,s,t,u,v,w,x,y,z,", 2))
	if len(many) > maxOrigins {
		t.Errorf("%d origin hosts", len(many))
	}
}

func TestOpenIssueNeedsRepo(t *testing.T) {
	h := startActions(t, nil, nil)
	res := invoke(t, h, "open-issue", "cpu:web-1", nil)
	if res.OK || res.Message != "Set your repository in this plugin's settings to open issues for alerts." {
		t.Fatalf("result %+v", res)
	}
	if len(res.Widgets) != 1 || res.Widgets[0].Link == nil || len(res.Widgets[0].Link.Links) != 1 || res.Widgets[0].Link.Links[0].URL != pluginsdk.RefSettings() {
		t.Fatalf("widgets %+v", res.Widgets)
	}
}

func TestOpenIssueSaysOwnRepoOff(t *testing.T) {
	h := startActions(t, map[string]any{"own_repo": "InfoDiveLabs/trinetra"}, nil)
	res := invoke(t, h, "open-issue", "cpu:web-1", nil)
	if res.OK || res.Message != wantOwnRepoOff {
		t.Fatalf("result %+v", res)
	}
}

func TestOpenIssueEscapesAlertKey(t *testing.T) {
	key := "disk /var full&x=1?#"
	h := startActions(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetAlertHistory([]protocol.AlertRecord{{Key: key, Severity: "warning", Kind: "disk", Source: "host", Time: testNow - 600, Title: "Disk full"}})
	})
	res := invoke(t, h, "open-issue", key, nil)
	if !res.OK || len(res.Widgets) != 1 || res.Widgets[0].Link == nil || len(res.Widgets[0].Link.Links) != 1 {
		t.Fatalf("result %+v", res)
	}
	l := res.Widgets[0].Link.Links[0]
	if l.Label != "Draft in acme/infra" {
		t.Errorf("label %q", l.Label)
	}
	if err := hostLinkOK(l.URL); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(l.URL)
	if err != nil || u.Host != "github.com" || u.Path != "/acme/infra/issues/new" {
		t.Fatalf("url %q: %v", l.URL, err)
	}
	if strings.Contains(u.RawQuery, " ") || strings.Contains(u.RawQuery, key) || strings.Contains(u.RawQuery, "&x=1") {
		t.Errorf("key not escaped: %q", u.RawQuery)
	}
	if !strings.Contains(parseDraft(t, l.URL).body, "alert: "+key) {
		t.Errorf("body %q", parseDraft(t, l.URL).body)
	}
}

func TestOpenIssueFindsActiveAlert(t *testing.T) {
	h := startActions(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetActiveAlerts([]protocol.AlertRecord{{Key: "cpu:web-1", Severity: "critical", Kind: "cpu", Source: "host", Time: testNow - 60, Title: "CPU high"}})
	})
	if res := invoke(t, h, "open-issue", "cpu:web-1", nil); !res.OK || len(res.Widgets) != 1 {
		t.Fatalf("result %+v", res)
	}
}

func TestOpenIssueUnknownAlert(t *testing.T) {
	h := startActions(t, map[string]any{"own_repo": "acme/infra"}, func(h *pluginsdktest.FakeHost) {
		h.SetAlertHistory([]protocol.AlertRecord{{Key: "cpu:web-1", Time: testNow - 60}})
	})
	for _, key := range []string{"", "cpu:web-2", strings.Repeat("k", 300), "cpu:web-1 ", "\xff\xfe"} {
		res := invoke(t, h, "open-issue", key, nil)
		if res.OK || res.Message != "That alert is no longer in the history." || len(res.Widgets) != 0 {
			t.Errorf("%q: %+v", key, res)
		}
	}
}

func TestOpenIssueReportsUnreadableAlerts(t *testing.T) {
	h := startActions(t, map[string]any{"own_repo": "acme/infra"}, nil)
	h.RefuseMethod(protocol.MethodActiveAlerts)
	h.RefuseMethod(protocol.MethodAlertHistory)
	res := invoke(t, h, "open-issue", "cpu:web-1", nil)
	if res.OK || !strings.HasPrefix(res.Message, "Alerts could not be read: ") {
		t.Fatalf("result %+v", res)
	}
}

func TestDraftStaysInBudget(t *testing.T) {
	release := make(chan struct{})
	old := readError
	readError = func(*pluginsdk.Plugin, string) (protocol.ErrorDetail, error) {
		<-release
		return protocol.ErrorDetail{}, nil
	}
	t.Cleanup(func() { close(release); readError = old })
	p := pluginsdk.New(pluginsdk.Options{Manifest: manifestJSON})
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	start := time.Now()
	res, err := draftAction(ctx, p, protocol.ActionRequest{Params: map[string]string{"target": realDetail().ErrID}})
	if err != nil || res.OK || res.Message != "The error could not be read in time. Try again in a moment." {
		t.Fatalf("result %+v, %v", res, err)
	}
	if took := time.Since(start); took >= 1200*time.Millisecond {
		t.Errorf("took %v", took)
	}
}

func TestAlertReadStaysInBudget(t *testing.T) {
	release := make(chan struct{})
	old := readAlerts
	readAlerts = func(*pluginsdk.Plugin) ([]protocol.AlertRecord, error) {
		<-release
		return nil, nil
	}
	t.Cleanup(func() { close(release); readAlerts = old })
	h := pluginsdktest.New(t, pluginID, granted, map[string]any{"own_repo": "acme/infra"})
	p := newPlugin()
	h.Start(p)
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	start := time.Now()
	res, _ := openIssueAction(ctx, p, protocol.ActionRequest{Params: map[string]string{"target": "k"}})
	if res.OK || res.Message != "The alert could not be read in time. Try again in a moment." {
		t.Errorf("result %+v", res)
	}
	if took := time.Since(start); took >= 800*time.Millisecond {
		t.Errorf("took %v", took)
	}
}

func TestViewerCannotInvoke(t *testing.T) {
	d := realDetail()
	h := startActions(t, nil, journalWith(d))
	for _, a := range []string{"draft", "open-issue"} {
		_, err := h.Invoke(protocol.ActionRequest{Action: a, Params: map[string]string{"target": d.ErrID},
			User: protocol.UserContext{Name: "v", Role: manifest.RoleViewer}})
		if err == nil {
			t.Errorf("%s: viewer allowed", a)
		}
	}
}

func TestRedactionInDraftAction(t *testing.T) {
	d := realDetail()
	d.Message = "push failed with token " + ghToken + " on web-1"
	h := startActions(t, nil, journalWith(d))
	res := invoke(t, h, "draft", d.ErrID, nil)
	if len(res.Widgets) != 1 {
		t.Fatalf("result %+v", res)
	}
	for _, l := range res.Widgets[0].Link.Links {
		if strings.Contains(l.URL, ghToken) || strings.Contains(l.URL, url.QueryEscape(ghToken)) {
			t.Errorf("%s leaks the token", l.Label)
		}
	}
	if b := parseDraft(t, res.Widgets[0].Link.Links[0].URL).body; strings.Contains(b, ghToken) || strings.Contains(b, "web-1") {
		t.Errorf("body %q", b)
	}
}

func TestDraftActionReportsUnreadableJournal(t *testing.T) {
	d := realDetail()
	h := startActions(t, nil, journalWith(d))
	h.RefuseMethod(protocol.MethodError)
	res := invoke(t, h, "draft", d.ErrID, nil)
	if res.OK || !strings.HasPrefix(res.Message, "The error could not be read: ") || strings.Contains(res.Message, "no longer") {
		t.Fatalf("result %+v", res)
	}
}
