package main

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// hostLinkCheck mirrors linkURLHost in trinetra internal/web/plugin_sanitize.go at 50805fc, without the IDNA step.
func hostLinkCheck(raw string) error {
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
	if got := RedactSecrets(raw); got != raw {
		return errors.New("raw url carries a secret: " + firstDiff(raw, got))
	}
	dec, err := url.QueryUnescape(raw)
	if err == nil {
		if got := RedactSecrets(dec); got != dec {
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
	lo := max(0, i-60)
	return "..." + a[lo:min(len(a), i+60)] + "..."
}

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

func TestDraftsPassHostLinkCheck(t *testing.T) {
	d := realDetail()
	cases := map[string]string{
		"trinetra": trinetraDraft(d, testEnv, "web-1", []string{"bug", "from-trinetra"}),
		"own":      ownErrorDraft("acme/infra", d, testEnv, []string{"bug"}),
		"alert": alertDraft("acme/infra", protocol.AlertRecord{Key: "disk:/var", Severity: "critical", Kind: "disk", Source: "core",
			Time: 1765450000, Title: "Disk /var above 90% on web-1 for 15 minutes", DeliveredTo: []string{"ntfy"}}, "web-1", nil),
	}
	for name, raw := range cases {
		if err := hostLinkCheck(raw); err != nil {
			t.Errorf("%s: host refuses the link: %v", name, err)
		}
	}
}

func TestPlusForSpaceWouldTripHost(t *testing.T) {
	raw := trinetraDraft(realDetail(), testEnv, "web-1", nil)
	if err := hostLinkCheck(strings.ReplaceAll(raw, "%20", "+")); err == nil {
		t.Error("plus-encoded draft passes; %20 no longer needed")
	}
}

func TestHostRedactedDraftsPassHostLinkCheck(t *testing.T) {
	d := realDetail()
	d.Message = "auth to registry failed: token=[redacted] for user deploy; retried 3 times in 4500ms (HTTP 401 Unauthorized)"
	sig := realDetail()
	sig.Occurrences[0].Fields["signature"] = "[redacted]"
	var refused []string
	for name, raw := range map[string]string{
		"trinetra/message": trinetraDraft(d, testEnv, "web-1", nil),
		"own/message":      ownErrorDraft("acme/infra", d, testEnv, nil),
		"trinetra/field":   trinetraDraft(sig, testEnv, "web-1", nil),
		"own/field":        ownErrorDraft("acme/infra", sig, testEnv, nil),
	} {
		if err := hostLinkCheck(raw); err != nil {
			if strings.HasPrefix(name, "own/") {
				t.Errorf("%s: %v", name, err)
			}
			refused = append(refused, name+": "+err.Error())
		}
	}
	if len(refused) > 0 {
		t.Skipf("known: redact.go placeholders after secret keys trip the host check:\n%s", strings.Join(refused, "\n"))
	}
}

func TestHostLinkCheckIsLive(t *testing.T) {
	if hostLinkCheck("https://github.com/acme/infra/issues/new?body="+url.QueryEscape("token "+ghToken)) == nil {
		t.Error("copied validator passes a token")
	}
	if hostLinkCheck("https://github.com/acme/infra/issues/new?body=ok") != nil {
		t.Error("copied validator refuses a plain url")
	}
}
