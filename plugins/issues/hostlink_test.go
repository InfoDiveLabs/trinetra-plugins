package main

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const realStack = `goroutine 214 [running]:
runtime/debug.Stack()
	/usr/local/go/src/runtime/debug/stack.go:26 +0x5e
github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).recoverSlot(0xc0001a2000, {0xc0002b4f30, 0xa})
	/home/runner/go/pkg/mod/github.com/!info!dive!labs/trinetra/sdk@v0.3.0/pluginsdk/server.go:412 +0x8d
panic({0x9c3a20?, 0xc00041e0f0?})
	/usr/local/go/src/runtime/panic.go:785 +0x132
github.com/InfoDiveLabs/trinetra-plugins/plugins/containers.(*compose).up(0xc000180240, {0xd2e1c8, 0xc0003e2a50}, {0xc00002a0f0, 0x4})
	/home/runner/work/trinetra-plugins/trinetra-plugins/plugins/containers/compose.go:188 +0x2f4
github.com/InfoDiveLabs/trinetra-plugins/plugins/containers.newPlugin.func3({0xd2e1c8, 0xc0003e2a50}, {{0xc00002a0f0, 0x4}, {0xc0001b6000, 0x12}})
	/home/runner/work/trinetra-plugins/trinetra-plugins/plugins/containers/main.go:97 +0x1c5
github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).dispatch(0xc0001a2000, {0xd2e1c8, 0xc0003e2a50}, 0xc000210000)
	/home/runner/go/pkg/mod/github.com/!info!dive!labs/trinetra/sdk@v0.3.0/pluginsdk/server.go:301 +0x4a7
created by github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).Run in goroutine 1
	/home/runner/go/pkg/mod/github.com/!info!dive!labs/trinetra/sdk@v0.3.0/pluginsdk/server.go:188 +0x2a5
`

func realDetail() protocol.ErrorDetail {
	return protocol.ErrorDetail{
		ErrorGroup: protocol.ErrorGroup{ErrID: "9c2e41a07b3d", Component: "plugin:containers", Level: "error", Panic: true,
			Message: "panic: runtime error: index out of range [4] with length 4 while running docker compose up for project shop (exit code 1 after 3 restarts in 30s)",
			Hosts:   []string{"web-1"}, Count: 7, First: 1765400000, Last: 1765450000},
		Stack: realStack, Version: "0.8.0-beta.2", PluginVersion: "0.4.1",
		Occurrences: []protocol.ErrorOccurrence{{Time: 1765450000, Host: "web-1", Count: 7, Fields: map[string]string{
			"kind": "compose", "verb": "up", "exit_code": "1", "restarts": "3", "elapsed_ms": "30012", "timeout_ms": "30000",
			"project": "shop", "container": "shop-web-1", "image": "nginx:1.27", "call": "Slot.Render", "error": "exit status 1",
		}}},
	}
}

// hostLinkOK mirrors linkURLHost in trinetra internal/web/plugin_sanitize.go at 50805fc, without the IDNA step.
func hostLinkOK(raw string) error {
	if len(raw) > protocol.MaxLinkURL {
		return errors.New("url too long")
	}
	if !strings.HasPrefix(raw, "https://") {
		return errors.New("not https")
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c <= ' ' || c == 0x7f || c == '\\' {
			return errors.New("space, backslash or control character")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Host == "" || u.Hostname() == "" || u.User != nil {
		return errors.New("not an absolute https url")
	}
	if h := u.Hostname(); strings.Contains(h, ":") || net.ParseIP(h) != nil || len(h) > 253 {
		return errors.New("bad host")
	}
	if got := hostRedactSecrets(raw); got != raw {
		return errors.New("raw url carries a secret: " + firstDiff(raw, got))
	}
	if dec, err := url.QueryUnescape(raw); err == nil {
		if got := hostRedactSecrets(dec); got != dec {
			return errors.New("decoded url carries a secret: " + firstDiff(dec, got))
		}
	}
	return nil
}

func firstDiff(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return "..." + a[max(0, i-60):min(len(a), i+60)] + "..."
}

func TestDraftsPassHostLinkCheck(t *testing.T) {
	d := realDetail()
	cases := map[string]string{
		"trinetra": trinetraDraft(d, testEnv, "web-1", []string{"bug", "from-trinetra"}),
		"own":      ownErrorDraft("acme/infra", d, testEnv, "web-1", []string{"bug"}),
		"alert": alertDraft("acme/infra", protocol.AlertRecord{Key: "disk:/var", Severity: "critical", Kind: "disk", Source: "core",
			Time: 1765450000, Title: "Disk /var above 90% on web-1 for 15 minutes", DeliveredTo: []string{"ntfy"}}, "web-1", nil),
	}
	for name, raw := range cases {
		if err := hostLinkOK(raw); err != nil {
			t.Errorf("%s: host refuses the link: %v", name, err)
		}
		if _, ok := safeLink("x", raw); !ok {
			t.Errorf("%s: safeLink refuses the link", name)
		}
	}
}

func TestPlusForSpaceWouldTripHost(t *testing.T) {
	raw := trinetraDraft(realDetail(), testEnv, "web-1", nil)
	if err := hostLinkOK(strings.ReplaceAll(raw, "%20", "+")); err == nil {
		t.Error("plus-encoded draft passes; %20 no longer needed")
	}
}

func TestHostRedactedDraftsPassHostLinkCheck(t *testing.T) {
	d := realDetail()
	d.Message = "auth to registry failed: token=[redacted] for user deploy; retried 3 times in 4500ms (HTTP 401 Unauthorized)"
	sig := realDetail()
	sig.Occurrences[0].Fields["signature"] = "[redacted]"
	for name, raw := range map[string]string{
		"trinetra/message": trinetraDraft(d, testEnv, "web-1", nil),
		"own/message":      ownErrorDraft("acme/infra", d, testEnv, "web-1", nil),
		"trinetra/field":   trinetraDraft(sig, testEnv, "web-1", nil),
		"own/field":        ownErrorDraft("acme/infra", sig, testEnv, "web-1", nil),
	} {
		if err := hostLinkOK(raw); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if raw := trinetraDraft(d, testEnv, "web-1", nil); !strings.Contains(raw, "token%3D%5Btoken%5D") {
		t.Errorf("draft no longer carries token=[token]; the case is not exercised")
	}
}

func TestHostLinkCheckIsLive(t *testing.T) {
	if hostLinkOK("https://github.com/acme/infra/issues/new?body="+url.QueryEscape("token "+ghToken)) == nil {
		t.Error("copied validator passes a token")
	}
	if hostLinkOK("https://github.com/acme/infra/issues/new?body=ok") != nil {
		t.Error("copied validator refuses a plain url")
	}
}

func TestOneRefusedDraftLeavesPageIntact(t *testing.T) {
	bad := realDetail()
	bad.ErrID = "0a1b2c3d4e5f"
	bad.Message = "unexpected payload " + strings.Repeat("x", 60)
	var page []protocol.Widget
	for _, d := range []protocol.ErrorDetail{realDetail(), bad, realDetail()} {
		w := linkRow(d.Component, d.Message[:20], d.ErrID,
			protocol.Link{Label: "Draft Trinetra bug", URL: trinetraDraft(d, testEnv, "web-1", nil)},
			protocol.Link{Label: "Draft issue in acme/infra", URL: ownErrorDraft("acme/infra", d, testEnv, "web-1", nil)},
			protocol.Link{Label: "Search existing", URL: searchURL(d.ErrID)})
		page = append(page, w)
	}
	for i, w := range page {
		want := 3
		if i == 1 {
			want = 1
		}
		if len(w.Link.Links) != want {
			t.Errorf("widget %d: %d links", i, len(w.Link.Links))
		}
		for _, l := range w.Link.Links {
			if err := hostLinkOK(l.URL); err != nil {
				t.Errorf("widget %d %s: %v", i, l.Label, err)
			}
		}
		note := strings.Contains(w.Link.Text, "Not available for this error: Draft Trinetra bug, Draft issue in acme/infra. Run trinetra errors show 0a1b2c3d4e5f on the host for the details.")
		if note != (i == 1) {
			t.Errorf("widget %d text %q", i, w.Link.Text)
		}
	}
	if page[1].Link.Links[0].Label != "Search existing" {
		t.Errorf("links %+v", page[1].Link.Links)
	}
}

func TestRefusedNoteNamesTheDroppedLink(t *testing.T) {
	refused := "https://github.com/acme/infra/issues/new?body=" + strings.Repeat("a", 60)
	w := linkRow("web", "boom", "0a1b2c3d4e5f",
		protocol.Link{Label: "Draft Trinetra bug", URL: "https://github.com/InfoDiveLabs/trinetra/issues/new?body=ok"},
		protocol.Link{Label: "Draft issue in acme/infra", URL: refused})
	if w.Link == nil || len(w.Link.Links) != 1 {
		t.Fatalf("widget %+v", w)
	}
	if strings.Contains(w.Link.Text, "Trinetra bug") || !strings.Contains(w.Link.Text, "Not available for this error: Draft issue in acme/infra.") {
		t.Errorf("text %q", w.Link.Text)
	}
}

func TestEmptyDraftAddsNoNote(t *testing.T) {
	w := linkRow("web", "boom", "0a1b2c3d4e5f",
		protocol.Link{Label: "Draft Trinetra bug", URL: ""},
		protocol.Link{Label: "Search existing", URL: searchURL("0a1b2c3d4e5f")})
	if w.Link == nil || len(w.Link.Links) != 1 || w.Link.Text != "boom" {
		t.Errorf("widget %+v", w)
	}
}

func TestRowWithNoSafeLinkIsText(t *testing.T) {
	w := linkRow("web", "boom", "0a1b2c3d4e5f", protocol.Link{Label: "Draft Trinetra bug", URL: "https://github.com/x/y/issues/new?body=" + strings.Repeat("a", 40)})
	want := "boom\nNot available for this error: Draft Trinetra bug. Run trinetra errors show 0a1b2c3d4e5f on the host for the details."
	if w.Kind != protocol.WidgetText || w.Title != "web" || w.Text.Text != want || w.Text.Format != "plain" {
		t.Errorf("widget %+v", w)
	}
	w = linkRow("Alert · k", "cpu · warning · active", "", protocol.Link{Label: "Draft issue in acme/infra", URL: "https://github.com/x/y/issues/new?body=" + strings.Repeat("a", 40)})
	if w.Kind != protocol.WidgetText || w.Text.Text != "cpu · warning · active\nNot available for this alert: Draft issue in acme/infra." {
		t.Errorf("widget %+v", w)
	}
}

const containerID = "75fb5c07d2a94e1b8c3f6a0e9d4b7c21f5e8a3d6b9c2e7f0a4d1b8e5c2f9a6d3"

func TestShortHex(t *testing.T) {
	for in, want := range map[string]string{
		"docker:" + containerID:               "docker:75fb5c07d2a9…",
		strings.ToUpper(containerID) + " end": "75FB5C07D2A9… end",
		strings.Repeat("a", 31):               strings.Repeat("a", 31),
		strings.Repeat("f", 32):               "ffffffffffff…",
		"0a1b2c3d4e5f web-1":                  "0a1b2c3d4e5f web-1",
	} {
		if got := shortHex(in); got != want {
			t.Errorf("shortHex(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAlertWithContainerIDPassesHostCheck(t *testing.T) {
	a := protocol.AlertRecord{Key: "docker:" + containerID, Severity: "critical", Kind: "docker", Source: "core", Time: 1765450000,
		Title: "Container shop-web-1 (" + containerID + ") restarting on web-1", DeliveredTo: []string{"ntfy"}}
	if hostLinkOK(issueURL("acme/infra", a.Title, a.Key, nil)) == nil {
		t.Fatal("full container id passes the host check; the case is not exercised")
	}
	raw := alertDraft("acme/infra", a, "web-1", nil)
	if err := hostLinkOK(raw); err != nil {
		t.Fatalf("host refuses: %v", err)
	}
	p := parseDraft(t, raw)
	if strings.Contains(p.body+p.title, containerID[:13]) || !strings.Contains(p.body, "alert: docker:75fb5c07d2a9…") || !strings.Contains(p.title, "shop-web-1 (75fb5c07d2a9…) restarting on web-1") {
		t.Errorf("title %q body %q", p.title, p.body)
	}
}

func TestOwnErrorDraftShortensHexOnly(t *testing.T) {
	d := realDetail()
	d.Message = "container " + containerID + " exited on web-1"
	d.Stack = "goroutine 1 [running]:\nmain.run(" + containerID + ")\n\t/src/main.go:10 +0x1f\n"
	d.Occurrences[0].Fields["container_id"] = containerID
	raw := ownErrorDraft("acme/infra", d, testEnv, "web-1", nil)
	if err := hostLinkOK(raw); err != nil {
		t.Fatalf("host refuses: %v", err)
	}
	p := parseDraft(t, raw)
	if strings.Contains(p.body+p.title, containerID[:13]) {
		t.Errorf("full id kept: %q", p.body)
	}
	for _, want := range []string{"container 75fb5c07d2a9… exited on web-1", "main.run(75fb5c07d2a9…)", "container_id: 75fb5c07d2a9…", "host: web-1", "shop-web-1"} {
		if !strings.Contains(p.body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
}

func TestSafeLink(t *testing.T) {
	if _, ok := safeLink("x", "https://github.com/acme/infra/issues/new?body=ok"); !ok {
		t.Error("plain link refused")
	}
	for _, raw := range []string{"", "http://github.com/x", "https://1.2.3.4/x", "https://github.com.evil.example/x", "https://evil.example/https://github.com/", "https://u@github.com/x", "https://github.com/x?body=" + url.QueryEscape("token "+ghToken)} {
		if _, ok := safeLink("x", raw); ok {
			t.Errorf("safeLink(%q) accepted", raw)
		}
	}
	if _, ok := safeLink(strings.Repeat("l", protocol.MaxLinkLabel+1), "https://github.com/x"); ok {
		t.Error("long label accepted")
	}
}
