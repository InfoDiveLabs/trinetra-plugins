package main

import (
	"fmt"
	"math/rand"
	"net/url"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	wantNotice = "Redacted by the Trinetra issues plugin. Check before submitting."
	jwtToken   = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
)

var testEnv = protocol.ErrorEnv{Version: "0.8.0-beta.2", OS: "linux", Arch: "amd64", Isolation: "jailed"}

type parsed struct {
	u                   *url.URL
	q                   url.Values
	title, body, labels string
	hasLabels           bool
}

func parseDraft(t *testing.T, raw string) parsed {
	t.Helper()
	if raw == "" {
		t.Fatal("empty url")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	_, has := q["labels"]
	return parsed{u, q, q.Get("title"), q.Get("body"), q.Get("labels"), has}
}

func trinetraFrame(pkg, fn, file string, line int) string {
	return fmt.Sprintf("github.com/InfoDiveLabs/trinetra/%s.%s(0xc000123400, {0x1, 0x2})\n\t/home/runner/work/trinetra/trinetra/%s/%s:%d +0x1a4\n", pkg, fn, pkg, file, line)
}

func leakyDetail() (protocol.ErrorDetail, string) {
	stack := "goroutine 7 [running]:\n" +
		trinetraFrame("internal/pluginhost", "(*Host).call", "host.go", 212) +
		"main.dial({0xc0001, 0x10})\n\t/home/suraj/app/web-1.acme.internal/main.go:12 +0x2\n" +
		"github.com/InfoDiveLabs/trinetra/internal/web.(*Server).serve(...)\n\t/home/suraj/src/trinetra/internal/web/server.go:88\n" +
		"panic: dial 192.168.1.20 on web-1.acme.internal failed for suraj\n" +
		"github.com/InfoDiveLabs/trinetra/internal/billing-api.run(...)\n\t/home/suraj/src/trinetra/internal/billing-api/run.go:9\n"
	msg := "plugin billing-api on web-1.acme.internal (edge-7) failed: dial tcp 192.168.1.20:443 and [fe80::1]:22 mac 52:54:00:ab:cd:ef\n" +
		"user suraj home /home/suraj/.config token " + ghToken + " jwt " + jwtToken + "\n" +
		"url https://vault.acme.internal/v1/secret image registry.acme.internal/team/app:1.2 contact ops@acme.example\n" +
		`panic value {"host":"web-1.acme.internal","addr":"fe80::1"} q=https://x.example/?u=ops%40acme.example` + "\nsplit 192.168.\n1.20 and web-1.acme.\ninternal"
	d := protocol.ErrorDetail{
		ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "plugin:billing", Level: "error", Message: msg,
			Hosts: []string{"web-1.acme.internal"}, Count: 4, First: 1765400000, Last: 1765450000},
		Stack: stack, Version: "0.8.0-beta.2", PluginVersion: "1.0.0",
		Occurrences: []protocol.ErrorOccurrence{
			{Time: 1765440000, Host: "db-2.acme.internal", Count: 1, Fields: map[string]string{"kind": "old"}},
			{Time: 1765450000, Host: "web-1.acme.internal", Count: 3, Fields: map[string]string{
				"target": "billing-api", "container": "billing-api", "image": "registry.acme.internal/team/app:1.2",
				"kind": "web-1.acme.internal", "call": "192.168.1.20", "verb": "suraj", "detail": "ops@acme.example",
				"web-1.acme.internal": "x", "exit_code": "137", "unit": "edge-7.service",
			}},
		},
	}
	return d, "edge-7"
}

var leakNeedles = []string{"web-1", "acme", "edge-7", "suraj", "192.168.1.20", "192.168", "fe80::1", "52:54:00:ab:cd:ef",
	ghToken, jwtToken, "eyJhbGci", "vault", "billing-api", "registry", "ops@", "db-2", "/home/"}

const awaitingRedactFix = false

var reviewMessage = "write ip6 ::->2001:db8::1: sendto: no route to host; bind fe80::5054:ff:feab:cdef: in use\n" +
	"node web-1 unreachable; WEB-1:22\n" +
	"network billing-api_default not found; volume billing-api_dbdata; container billing-api-web-1\n" +
	"pull access denied for teamx/billing, repository does not exist; team/app restarted; acme-billing:42\n" +
	`Get "https://registry.corp.io:5000/v2/teamx/appy/manifests/latest": EOF` + "\n" +
	`Post "` + fakeToken("aHR0cHM6Ly9kaXNjb3JkLmNvbS9hcGkvd2ViaG9va3Mv") + fakeToken("MTIzNDU2Nzg5MDEyMzQ1Njc4L0FiQ2RFZkdoSWpLbE1uT3BRclN0VXZXeFl6MDEyMzQ1Njc4OV8tQWJDZEVmR2hJaktsTW5PcFFyU3RVdld4WXowMTIzNDU=") + `": EOF` + "\n" +
	fakeToken("aHR0cHM6Ly9ob29rcy5zbGFjay5jb20vc2VydmljZXMv") + fakeToken("VDAxQUJDREVGL0IwMUFCQ0RFRi9hYmNkRUZHSGlqa2xNTk9QcXJzdFVWV1g=") + " https://ntfy.sh/acme-secret-topic-x9?code=4a7f9c2e11d0&sig=Zm9vYmFy"

var reviewNeedles = []string{"2001:db8::1", "fe80::5054", "web-1", "billing-api", "teamx", "team/app", "acme-billing", "appy",
	"AbCdEfGhIjKlMnOp", "T01ABCDEF", "abcdEFGHijkl", "secret-topic", "4a7f9c2e11d0", "Zm9vYmFy"}

func leaks(t *testing.T, raw string, needles []string) []string {
	t.Helper()
	p := parseDraft(t, raw)
	dec, err := url.QueryUnescape(raw)
	if err != nil {
		t.Fatal(err)
	}
	hay := strings.ToLower(strings.Join([]string{raw, dec, p.title, p.body, p.labels, p.u.Host, p.u.Path}, "\n"))
	var out []string
	for _, n := range needles {
		for _, form := range []string{n, url.QueryEscape(n), url.PathEscape(n)} {
			if strings.Contains(hay, strings.ToLower(form)) {
				out = append(out, form)
			}
		}
	}
	return out
}

func TestTrinetraDraftLeaksNothing(t *testing.T) {
	d, node := leakyDetail()
	raw := trinetraDraft(d, testEnv, node, []string{"bug", "from-trinetra"})
	for _, l := range leaks(t, raw, leakNeedles) {
		t.Errorf("draft holds %q", l)
	}
	p := parseDraft(t, raw)
	if !strings.Contains(p.body, "internal/pluginhost/host.go:212") {
		t.Errorf("trinetra frame lost:\n%s", p.body)
	}
	if !strings.Contains(p.body, "exit_code: 137") {
		t.Errorf("allowed field lost:\n%s", p.body)
	}
	if t.Failed() {
		t.Logf("title %q\nbody:\n%s", p.title, p.body)
	}

	d.Message = reviewMessage
	d.Hosts = []string{"web-1.acme.internal"}
	d.Occurrences = []protocol.ErrorOccurrence{{Time: 1, Host: "web-1.acme.internal", Fields: map[string]string{
		"project": "billing-api", "image": "registry.acme.internal:5000/team/app:1.2"}}}
	found := leaks(t, trinetraDraft(d, testEnv, node, nil), reviewNeedles)
	if len(found) == 0 {
		return
	}
	if awaitingRedactFix {
		t.Skipf("pending the redact.go rework (review C1-C5); still leaks %q", found)
	}
	t.Errorf("review forms leak: %q", found)
}

func TestTrinetraDraftKeepsUsefulParts(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Count: 1,
		Message: `Get "https://vault.acme.internal/v1/secret?x=1": EOF`},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Fields: map[string]string{"call": "Plugin.Errors"}}}}
	p := parseDraft(t, trinetraDraft(d, testEnv, "n", nil))
	if !strings.Contains(p.body, `Get "https://[host]/[path]": EOF`) || !strings.Contains(p.body, "call: Plugin.Errors") {
		t.Errorf("body:\n%s", p.body)
	}
}

func TestKnownNames(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{Hosts: []string{"web-1.acme.internal"}},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "db-2.lan", Fields: map[string]string{
			"container": "shop-web-1", "project": "shop", "target": "t1", "unit": "x.service", "node_id": "edge-7",
			"image": "registry.acme.internal:5000/team/app:1.2@sha256:abc"}}}}
	hosts, names := knownNames(d, d.Occurrences[0], "node-9.lan")
	for _, h := range []string{"web-1.acme.internal", "web-1", "db-2.lan", "db-2", "node-9.lan", "node-9", "edge-7", "registry.acme.internal", "registry"} {
		if !slices.Contains(hosts, h) {
			t.Errorf("hosts lack %q: %q", h, hosts)
		}
	}
	for _, n := range []string{"shop-web-1", "shop", "t1", "x.service", "registry.acme.internal:5000/team/app", "team/app", "app"} {
		if !slices.Contains(names, n) {
			t.Errorf("names lack %q: %q", n, names)
		}
	}
}

func TestUserLearnedFromFieldIsRedactedInMessage(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: "permission denied for kowalski", Count: 1},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Fields: map[string]string{"detail": "user=kowalski"}}}}
	found := leaks(t, trinetraDraft(d, testEnv, "n", nil), []string{"kowalski"})
	if len(found) > 0 && awaitingRedactFix {
		t.Skip("pending the order-free redactor (review I3)")
	}
	if len(found) > 0 {
		t.Errorf("user leaks")
	}
}

func TestTrinetraDraftStartsWithNotice(t *testing.T) {
	d, node := leakyDetail()
	p := parseDraft(t, trinetraDraft(d, testEnv, node, nil))
	paras := strings.Split(p.body, "\n\n")
	if strings.SplitN(p.body, "\n", 2)[0] != wantNotice {
		t.Errorf("first line %q", strings.SplitN(p.body, "\n", 2)[0])
	}
	if len(paras) < 2 || paras[1] != "Search for an existing report first: https://github.com/InfoDiveLabs/trinetra/issues?q=3fa9c1d2e4b7" {
		t.Errorf("paragraphs %q", paras)
	}
}

func TestSearchHintUsesOriginErrID(t *testing.T) {
	d, node := leakyDetail()
	d.Occurrences[1].Fields["origin_err_id"] = "0a1b2c3d4e5f"
	p := parseDraft(t, trinetraDraft(d, testEnv, node, nil))
	if !strings.Contains(p.body, "issues?q=0a1b2c3d4e5f") || !strings.Contains(p.body, "err_id: 3fa9c1d2e4b7") {
		t.Errorf("body:\n%s", p.body)
	}
	d.Occurrences[1].Fields["origin_err_id"] = "x&y=1"
	p = parseDraft(t, trinetraDraft(d, testEnv, node, nil))
	if !strings.Contains(p.body, "issues?q=3fa9c1d2e4b7") {
		t.Errorf("body:\n%s", p.body)
	}
}

func TestTrinetraDraftURLShape(t *testing.T) {
	d, node := leakyDetail()
	p := parseDraft(t, trinetraDraft(d, testEnv, node, []string{"bug", "from-trinetra"}))
	if p.u.Scheme != "https" || p.u.Host != "github.com" || p.u.Path != "/InfoDiveLabs/trinetra/issues/new" || p.u.User != nil || p.u.Fragment != "" {
		t.Errorf("url %s://%s%s", p.u.Scheme, p.u.Host, p.u.Path)
	}
	var keys []string
	for k := range p.q {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"body", "labels", "title"}) {
		t.Errorf("keys %v", keys)
	}
	if p.labels != "bug,from-trinetra" {
		t.Errorf("labels %q", p.labels)
	}
	for k, v := range p.q {
		if len(v) != 1 {
			t.Errorf("%s has %d values", k, len(v))
		}
	}
}

func TestOwnRepoNeverEscapesGitHub(t *testing.T) {
	d, node := leakyDetail()
	a := protocol.AlertRecord{Key: "disk:/var", Severity: "critical", Kind: "disk", Source: "core", Time: 1765450000}
	for _, repo := range badRepos {
		if u := ownErrorDraft(repo, d, testEnv, "n", nil); u != "" {
			t.Errorf("ownErrorDraft(%q) = %q", repo, u)
		}
		if u := alertDraft(repo, a, node, nil); u != "" {
			t.Errorf("alertDraft(%q) = %q", repo, u)
		}
		if u := issueURL(repo, "t", "b", nil); u != "" {
			t.Errorf("issueURL(%q) = %q", repo, u)
		}
	}
}

func TestOwnDraftToTrinetraIsRedacted(t *testing.T) {
	d, node := leakyDetail()
	want := trinetraDraft(d, testEnv, node, []string{"bug"})
	for _, repo := range trinetraRepos {
		got := ownErrorDraft(repo, d, testEnv, node, []string{"bug"})
		if got != want {
			t.Errorf("ownErrorDraft(%q) is not the redacted draft", repo)
			continue
		}
		if l := leaks(t, got, leakNeedles); len(l) > 0 {
			t.Errorf("%q leaks %q", repo, l)
		}
		if u := alertDraft(repo, protocol.AlertRecord{Key: "k", Time: 1}, node, nil); u != "" {
			t.Errorf("alertDraft(%q) = %q", repo, u)
		}
	}
}

func TestOwnDraftToInfoDiveLabsRefused(t *testing.T) {
	d, node := leakyDetail()
	for _, repo := range infoDiveRepos {
		if u := ownErrorDraft(repo, d, testEnv, node, nil); u != "" {
			t.Errorf("ownErrorDraft(%q) = %.80q", repo, u)
		}
		if u := alertDraft(repo, protocol.AlertRecord{Key: "k", Time: 1}, node, nil); u != "" {
			t.Errorf("alertDraft(%q) = %.80q", repo, u)
		}
		if u := issueURL(repo, "t", "b", nil); u != "" && !strings.HasPrefix(u, "https://github.com/InfoDiveLabs/trinetra/") {
			t.Errorf("issueURL(%q) = %.80q", repo, u)
		}
	}
}

func TestUnitShortNameRedacted(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Count: 1,
		Message: "unit qwbackup failed; qwbackup.service: exited; restart qwbackup"},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Fields: map[string]string{"unit": "qwbackup.service"}}}}
	if l := leaks(t, trinetraDraft(d, testEnv, "n", nil), []string{"qwbackup"}); len(l) > 0 {
		t.Errorf("leaks %q", l)
	}
}

func TestListLinesCannotMention(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web@octocat`x`<img src=x>", Message: "m", Count: 1}}
	a := protocol.AlertRecord{Key: "k", Title: "t", Source: "@octocat <b>`x`", Time: 1}
	for _, raw := range []string{ownErrorDraft("acme/infra", d, testEnv, "n", nil), alertDraft("acme/infra", a, "n", nil)} {
		p := parseDraft(t, raw)
		for _, l := range strings.Split(p.body, "\n") {
			if strings.HasPrefix(l, "- ") && strings.ContainsAny(l, "@`<") {
				t.Errorf("list line %q", l)
			}
		}
	}
}

func TestOwnStackCutKeepsFramePairs(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: "m", Count: 1},
		Stack: bigStack(16 << 10)}
	p := parseDraft(t, ownErrorDraft("acme/infra", d, testEnv, "n", nil))
	lines := strings.Split(section(p.body, "Stack"), "\n")
	if len(lines) < 4 || lines[0] != "goroutine 1 [running]:" || lines[len(lines)-1] != "(truncated)" || !strings.HasPrefix(lines[len(lines)-2], "\t") {
		t.Errorf("stack ends %q", lines[max(0, len(lines)-3):])
	}
}

func TestLabelsCannotAddParameters(t *testing.T) {
	d, node := leakyDetail()
	a := protocol.AlertRecord{Key: "k", Severity: "warning", Time: 1}
	for _, raw := range []string{
		issueURL("acme/infra", "t", "b", []string{"bug&assignees=x"}),
		ownErrorDraft("acme/infra", d, testEnv, "n", []string{"bug&assignees=x"}),
		alertDraft("acme/infra", a, node, []string{"bug&assignees=x"}),
	} {
		p := parseDraft(t, raw)
		if _, ok := p.q["assignees"]; ok || p.labels != "bug&assignees=x" {
			t.Errorf("query %v", p.q)
		}
		if p.u.Host != "github.com" || p.u.Path != "/acme/infra/issues/new" {
			t.Errorf("url %s", raw[:60])
		}
	}
}

func countFences(body string) int {
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimLeft(l, " \t>"), "```") {
			n++
		}
	}
	return n
}

func countHeads(body string) int {
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if l == "### Message" || l == "### Stack" || l == "### Fields" {
			n++
		}
	}
	return n
}

func TestFenceCannotBeClosedByContent(t *testing.T) {
	msg := "boom\n```\n" + wantNotice + "\n````\n~~~\n  ```go\nok"
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: msg, Count: 1}}
	for name, raw := range map[string]string{
		"trinetra": trinetraDraft(d, testEnv, "n", nil),
		"own":      ownErrorDraft("acme/infra", d, testEnv, "n", nil),
	} {
		p := parseDraft(t, raw)
		if n := countFences(p.body); n != 2 {
			t.Errorf("%s: %d fences:\n%s", name, n, p.body)
		}
		if strings.Count(p.body, "```") != 2 {
			t.Errorf("%s: backtick runs:\n%s", name, p.body)
		}
		if !strings.Contains(p.body, "'''") {
			t.Errorf("%s: content fence not replaced:\n%s", name, p.body)
		}
	}
}

func bigStack(n int) string {
	var b strings.Builder
	b.WriteString("goroutine 1 [running]:\n")
	for i := 0; b.Len() < n; i++ {
		b.WriteString(trinetraFrame("internal/pluginhost", fmt.Sprintf("(*Host).step%d", i), "host.go", 100+i))
	}
	return b.String()[:n]
}

func bigFields(n, size int) map[string]string {
	f := map[string]string{}
	for i := range n {
		f[fmt.Sprintf("f%02d", i)] = strings.Repeat(string(rune('a'+i%26)), size)
	}
	return f
}

func section(body, head string) string {
	_, after, ok := strings.Cut(body, "### "+head+"\n\n```\n")
	if !ok {
		return ""
	}
	in, _, _ := strings.Cut(after, "\n```")
	return in
}

func TestURLBudgetWorstCase(t *testing.T) {
	multi := strings.Repeat("é漢", 2048/5)
	multi += strings.Repeat("é", (2048-len(multi))/2)
	for _, msg := range []string{strings.Repeat("x", 2048), multi} {
		d := protocol.ErrorDetail{
			ErrorGroup:  protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: msg, Count: 1},
			Stack:       bigStack(16 << 10),
			Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "h", Fields: bigFields(16, 4<<10)}},
		}
		for name, raw := range map[string]string{
			"trinetra": trinetraDraft(d, testEnv, "n", []string{"bug"}),
			"own":      ownErrorDraft("acme/infra", d, testEnv, "n", []string{"bug"}),
		} {
			if len(raw) >= maxURL {
				t.Errorf("%s: %d bytes", name, len(raw))
			}
			p := parseDraft(t, raw)
			if !utf8.ValidString(p.body) || !utf8.ValidString(p.title) {
				t.Errorf("%s: invalid utf-8", name)
			}
			if !strings.HasSuffix(section(p.body, "Stack"), "(truncated)") {
				t.Errorf("%s: stack section %q", name, section(p.body, "Stack"))
			}
			if !strings.Contains(p.body, "\n- err_id: 3fa9c1d2e4b7\n") {
				t.Errorf("%s: err_id line lost", name)
			}
			if name == "trinetra" && !strings.HasPrefix(p.body, wantNotice+"\n") {
				t.Errorf("notice lost")
			}
		}
	}
}

func TestBudgetCutsStackBeforeFields(t *testing.T) {
	fields := map[string]string{"kind": "exec", "verb": "start", "exit_code": "1", "restarts": "3"}
	d := protocol.ErrorDetail{
		ErrorGroup:  protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: "boom", Count: 1},
		Stack:       bigStack(16 << 10),
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "h", Fields: fields}},
	}
	for name, raw := range map[string]string{
		"trinetra": trinetraDraft(d, testEnv, "n", nil),
		"own":      ownErrorDraft("acme/infra", d, testEnv, "n", nil),
	} {
		p := parseDraft(t, raw)
		if !strings.HasSuffix(section(p.body, "Stack"), "(truncated)") {
			t.Errorf("%s: stack not cut", name)
		}
		for k, v := range fields {
			if !strings.Contains(section(p.body, "Fields"), k+": "+v) {
				t.Errorf("%s: field %s lost", name, k)
			}
		}
		if strings.Contains(section(p.body, "Fields"), "(truncated)") || strings.Contains(p.body, "boom (truncated)") {
			t.Errorf("%s: cut more than the stack", name)
		}
	}
}

func TestBudgetCutsFieldsLongestFirst(t *testing.T) {
	fields := map[string]string{"a": strings.Repeat("q", 4000), "b": strings.Repeat("r", 2500), "c": strings.Repeat("s", 1200), "d": "small"}
	d := protocol.ErrorDetail{
		ErrorGroup:  protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: "boom", Count: 1},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "h", Fields: fields}},
	}
	p := parseDraft(t, ownErrorDraft("acme/infra", d, testEnv, "n", nil))
	f := section(p.body, "Fields")
	if strings.Contains(f, "a: q") || !strings.Contains(f, "b: rrr") || !strings.Contains(f, "c: sss") || !strings.Contains(f, "d: small") {
		t.Errorf("fields:\n%.200s", f)
	}
	if !strings.HasSuffix(f, "(truncated)") {
		t.Errorf("fields not marked")
	}
	if strings.Contains(p.body, "boom (truncated)") {
		t.Error("message cut")
	}
}

func TestMessageCutOnRuneBoundary(t *testing.T) {
	d := protocol.ErrorDetail{
		ErrorGroup:  protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web", Message: strings.Repeat("漢", 900), Count: 1},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "h", Fields: bigFields(2, 100)}},
	}
	p := parseDraft(t, ownErrorDraft("acme/infra", d, testEnv, "n", nil))
	m := section(p.body, "Message")
	if !strings.HasSuffix(m, "漢 (truncated)") || !utf8.ValidString(m) {
		t.Errorf("message %q", m[max(0, len(m)-40):])
	}
	if !strings.HasSuffix(section(p.body, "Fields"), "(truncated)") {
		t.Error("fields kept while message cut")
	}
}

func TestOwnErrorDraftIsUnredacted(t *testing.T) {
	d, _ := leakyDetail()
	d.Stack += "runtime.goexit()\n\t/usr/local/go/src/runtime/asm_amd64.s:1700 +0x1\n"
	p := parseDraft(t, ownErrorDraft("acme/infra", d, testEnv, "n", []string{"ops"}))
	for _, want := range []string{"- host: web-1.acme.internal, db-2.acme.internal", "runtime.goexit()", "/home/suraj/app/web-1.acme.internal/main.go:12",
		"target: billing-api", "web-1.acme.internal: x", "plugin billing-api on web-1.acme.internal (edge-7)", "\n- err_id: 3fa9c1d2e4b7\n"} {
		if !strings.Contains(p.body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(p.body, wantNotice) {
		t.Error("notice in own draft")
	}
	if first, _, _ := strings.Cut(d.Message, "\n"); p.title != "[plugin:billing] "+first[:80] {
		t.Errorf("title %q", p.title)
	}
	if p.u.Path != "/acme/infra/issues/new" || p.labels != "ops" {
		t.Errorf("url %s %q", p.u.Path, p.labels)
	}
}

func TestTrinetraTitle(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "web",
		Message: "listen on web-9.lan failed: address in use\nsecond line", Count: 1}}
	p := parseDraft(t, trinetraDraft(d, testEnv, "web-9.lan", nil))
	if p.title != "[web] listen on host-1 failed: address in use" {
		t.Errorf("title %q", p.title)
	}
	d.Message = strings.Repeat("abcdefghij ", 20)
	p = parseDraft(t, trinetraDraft(d, testEnv, "n", nil))
	if utf8.RuneCountInString(p.title) != len("[web] ")+80 {
		t.Errorf("title %q", p.title)
	}
}

func TestPluginLineOnlyForPluginComponents(t *testing.T) {
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: "plugin:containers", Message: "boom", Count: 2,
		First: 1765400000, Last: 1765450000}, PluginVersion: "0.4.1"}
	for name, raw := range map[string]string{
		"trinetra": trinetraDraft(d, testEnv, "n", nil),
		"own":      ownErrorDraft("acme/infra", d, testEnv, "n", nil),
	} {
		p := parseDraft(t, raw)
		want := "- Trinetra 0.8.0-beta.2\n- Reported from the master (linux/amd64)\n- isolation: jailed\n- component: plugin:containers\n- err_id: 3fa9c1d2e4b7\n- count: 2\n" +
			"- first seen: 2025-12-10T20:53:20Z\n- last seen: 2025-12-11T10:46:40Z\n- plugin: containers 0.4.1\n"
		if !strings.Contains(p.body, want) {
			t.Errorf("%s: body:\n%s", name, p.body)
		}
	}
	d.Component = "web"
	for _, raw := range []string{trinetraDraft(d, testEnv, "n", nil), ownErrorDraft("acme/infra", d, testEnv, "n", nil)} {
		if p := parseDraft(t, raw); strings.Contains(p.body, "- plugin:") {
			t.Errorf("plugin line for web:\n%s", p.body)
		}
	}
}

func TestAlertDraft(t *testing.T) {
	a := protocol.AlertRecord{Key: "disk:/var", Severity: "critical", Kind: "disk", Source: "core", Time: 1765450000, Acked: true,
		Title: "Disk /var above 90%", DeliveredTo: []string{"ntfy", "email"}}
	raw := alertDraft("acme/infra", a, "web-1", nil)
	if !strings.HasPrefix(raw, "https://github.com/acme/infra/issues/new?") {
		t.Fatalf("url %s", raw)
	}
	p := parseDraft(t, raw)
	if p.title != "[alert] Disk /var above 90%" || p.hasLabels {
		t.Errorf("title %q labels %v", p.title, p.hasLabels)
	}
	want := "- alert: disk:/var\n- severity: critical\n- kind: disk\n- source: core\n- time: 2025-12-11T10:46:40Z\n- acknowledged: yes\n- delivered to: ntfy, email\n- host: web-1\n"
	if p.body != want {
		t.Errorf("body:\n%s", p.body)
	}
	a.Title = ""
	a.Key = strings.Repeat("k", 200)
	p = parseDraft(t, alertDraft("acme/infra", a, "web-1", []string{"ops"}))
	if p.title != ("[alert] " + strings.Repeat("k", 200))[:80] || p.labels != "ops" {
		t.Errorf("title %q labels %q", p.title, p.labels)
	}
}

func TestSearchURL(t *testing.T) {
	if got := searchURL("3fa9c1d2e4b7"); got != "https://github.com/InfoDiveLabs/trinetra/issues?q=3fa9c1d2e4b7" {
		t.Errorf("got %q", got)
	}
	for _, id := range []string{"../x", "", "3FA9C1D2E4B7", "3fa9c1d2e4b", "3fa9c1d2e4b7a", "3fa9c1d2e4b7&x", "3fa9c1d2e4bz"} {
		if got := searchURL(id); got != "" {
			t.Errorf("searchURL(%q) = %q", id, got)
		}
	}
}

func randText(r *rand.Rand, n int) string {
	alpha := []rune("abcXYZ019 _-./:@`[]{}\"'\n\t%&=+#?é漢😀\u202e")
	var b strings.Builder
	for b.Len() < n {
		b.WriteRune(alpha[r.Intn(len(alpha))])
	}
	return b.String()
}

func TestEveryDraftUnderMaxURL(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for i := range 200 {
		d := protocol.ErrorDetail{
			ErrorGroup: protocol.ErrorGroup{ErrID: "3fa9c1d2e4b7", Component: randText(r, r.Intn(40)), Message: randText(r, r.Intn(2049)),
				Hosts: []string{randText(r, 20), randText(r, 30)}, Count: r.Intn(1000), First: r.Int63n(2e9), Last: r.Int63n(2e9)},
			PluginVersion: randText(r, 10),
		}
		if r.Intn(2) == 0 {
			d.Stack = bigStack(r.Intn(16<<10) + 100)
		} else {
			d.Stack = randText(r, r.Intn(16<<10))
		}
		fields := map[string]string{}
		for range r.Intn(17) {
			fields[randText(r, r.Intn(30)+1)] = randText(r, r.Intn(4<<10))
		}
		d.Occurrences = []protocol.ErrorOccurrence{{Time: r.Int63n(2e9), Host: randText(r, 20), Fields: fields}}
		env := protocol.ErrorEnv{Version: randText(r, 20), OS: randText(r, 8), Arch: randText(r, 8), Isolation: randText(r, 8)}
		a := protocol.AlertRecord{Key: randText(r, 300), Severity: randText(r, 300), Kind: randText(r, 300), Source: randText(r, 300),
			Title: randText(r, 300), DeliveredTo: []string{randText(r, 300), randText(r, 300)}, Time: r.Int63n(2e9)}
		for name, raw := range map[string]string{
			"trinetra": trinetraDraft(d, env, randText(r, 20), []string{"bug"}),
			"own":      ownErrorDraft("acme/infra", d, env, "n", []string{"bug"}),
			"alert":    alertDraft("acme/infra", a, randText(r, 300), nil),
		} {
			if raw == "" || len(raw) >= maxURL {
				t.Fatalf("%d %s: %d bytes", i, name, len(raw))
			}
			p := parseDraft(t, raw)
			if !utf8.ValidString(p.body) || !utf8.ValidString(p.title) || p.u.Host != "github.com" {
				t.Fatalf("%d %s: bad draft", i, name)
			}
			if name != "alert" && countFences(p.body) != 2*countHeads(p.body) {
				t.Fatalf("%d %s: fences broken:\n%s", i, name, p.body)
			}
		}
	}
}

func TestEscLenIsAdditive(t *testing.T) {
	for _, tail := range []string{"a b+c\n", "\t/src/x.go:12 +0x1f\n", "ünïcode & = ? # %\n", "```fence```\n"} {
		head := "### Stack\n\n"
		got := len(issueURL("acme/infra", "t", head+tail, []string{"bug"})) - len(issueURL("acme/infra", "t", head, []string{"bug"}))
		if got != escLen(tail) {
			t.Errorf("%q: url grew %d, escLen %d", tail, got, escLen(tail))
		}
	}
}

func TestFieldCutDropsOnlyWhatIsNeeded(t *testing.T) {
	fields := map[string]string{}
	for i := range 40 {
		fields[fmt.Sprintf("f%02d", i)] = strings.Repeat(fmt.Sprintf("%c", 'a'+i%26), 300+i)
	}
	d := protocol.ErrorDetail{ErrorGroup: protocol.ErrorGroup{ErrID: "0123456789ab", Component: "web", Message: "boom"},
		Occurrences: []protocol.ErrorOccurrence{{Time: 1, Host: "h", Fields: fields}}}
	raw := ownErrorDraft("acme/infra", d, testEnv, "web-1", nil)
	body := parseDraft(t, raw).body
	kept := strings.Count(body, ": ") - strings.Count(strings.Split(body, "### Fields")[0], ": ")
	if kept == 0 || kept == 40 || !strings.Contains(body, cutMark) {
		t.Fatalf("kept %d fields", kept)
	}
	if strings.Contains(body, "f39: ") {
		t.Error("largest field kept")
	}
	if len(raw) >= maxURL || len(raw) < maxURL-700 {
		t.Errorf("url %d bytes: too many fields dropped", len(raw))
	}
}
