package main

import (
	"strings"
	"testing"
	"time"
)

const (
	hex64     = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	base64Key = "q3Yx9F2b+Kd7Lm0Pz8Wv1Rt5Ns4Hj6Gc2Ae9Bf0Xy8="
)

var (
	ghToken = fakeToken("Z2hwXw==") + fakeToken("MTZDN2U0MkYyOTJjNjkxMkU3NzEwYzgzODM0N0FlMTc4QjRh")
)

func tableRedactor() *redactor {
	return newRedactor([]string{"web-1", "db.lan"}, []string{"billing-api"})
}

var redactTable = []struct{ in, want string }{
	{"token " + ghToken + " end", "token [token] end"},
	{fakeToken("Z2l0aHViX3BhdF8=") + fakeToken("MTFBQkNERUZHMGFiY2RlZmdoaWprbF9tbm9wcXJzdHV2d3h5ejAxMjM0NTY3ODlBQkNERUZHSElKS0xNTk9QUVJTVFVWV1hZWmFiY2RlZg=="), "[token]"},
	{fakeToken("eG94Yi0=") + fakeToken("MjA0OC0zNTIwLWFiY0RFRmdoaUpLTG1ub1BRUnN0dVZXWA=="), "[token]"},
	{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk", "[token]"},
	{"Authorization: Bearer abc.def-ghi", "Authorization: Bearer [token]"},
	{"Authorization: Basic ZGVwbG95Omh1bnRlcjI=", "Authorization: Basic [token]"},
	{"key " + fakeToken("QUtJQQ==") + fakeToken("SU9TRk9ETk43RVhBTVBMRQ==") + " used", "key [token] used"},
	{"digest " + hex64, "digest [token]"},
	{"secret " + base64Key + " loaded", "secret [token] loaded"},
	{"password=hunter2 rejected", "password=[token] rejected"},
	{"x-api-key: abcdef123", "x-api-key: [token]"},
	{"Cookie: session=abc123def", "Cookie: [token]"},
	{fakeToken("LS0tLS1CRUdJTiA=") + fakeToken("UlNBIFBSSVZBVEUgS0VZLS0tLS0=") + "\nMIIEpAIBAAKCAQEA\nabc\n-----END RSA PRIVATE KEY-----", "[token]"},
	{"postgres://u:p@db.lan:5432/app?sslmode=disable", "postgres://[host]/app?sslmode=disable"},

	{"https://deploy:hunter2@registry.acme.internal:5000/v2/app", "https://[host]/v2/app"},
	{"http://10.0.0.5:9090/metrics", "http://[host]/metrics"},
	{"https://github.com/InfoDiveLabs/trinetra/issues/1", "https://github.com/InfoDiveLabs/trinetra/issues/1"},
	{"see https://github.com.evil.example/x", "see https://[host]/x"},
	{"get http://[fe80::1]:8080/x", "get http://[host]/x"},

	{"mail ops@acme.example now", "mail [email] now"},
	{"OPS@ACME.EXAMPLE", "[email]"},

	{"mac 52:54:00:ab:cd:ef up", "mac [mac] up"},
	{"52-54-00-AB-CD-EF", "[mac]"},

	{"from 192.168.1.20 ok", "from [ip] ok"},
	{"dial 10.0.0.5:8080", "dial [ip]"},
	{"net 172.17.0.0/16", "net [ip]"},
	{"link fe80::1%eth0 down", "link [ip] down"},
	{"2001:db8::8a2e:370:7334", "[ip]"},
	{"dial [2001:db8::1]:443 failed", "dial [ip] failed"},
	{"connect ::1 refused", "connect [ip] refused"},
	{"ssh [10.0.0.5]:22", "ssh [ip]"},
	{"mapped ::ffff:10.0.0.5 seen", "mapped [ip] seen"},

	{"trinetra 1.27.5", "trinetra 1.27.5"},
	{"version 0.8.0-beta.2", "version 0.8.0-beta.2"},
	{"at 12:34:56 it stopped", "at 12:34:56 it stopped"},
	{"exit status 137", "exit status 137"},

	{"/home/suraj/app/config.yml owned by suraj", "~/app/config.yml owned by [user]"},
	{"/Users/suraj/x", "~/x"},
	{"/HOME/suraj/x", "~/x"},
	{"C:\\Users\\suraj\\x", "~\\x"},
	{"/root/.ssh/id", "~/.ssh/id"},
	{"sudo: deploy : a password is required", "sudo: [user] : a password is required"},
	{"uid=1000(suraj) gid=1000(staff)", "uid=1000([user]) gid=1000([user])"},
	{"user=suraj denied", "user=[user] denied"},

	{"pull nginx:1.27 failed", "pull [image] failed"},
	{"registry.acme.internal:5000/team/app@sha256:" + hex64, "[image]"},
	{"docker.io/library/redis", "[image]"},
	{"ghcr.io/infodivelabs/trinetra:0.8.0", "ghcr.io/infodivelabs/trinetra:0.8.0"},

	{"web-1 lost db.lan, WEB-1 retried", "host-1 lost host-2, host-1 retried"},
	{"billing-api is not a container this plugin may control", "name-1 is not a container this plugin may control"},
	{"web-1.lan answered", "host-1 answered"},
	{"host=web-9 port=22", "host=[host] port=22"},
	{`{"node_id":"n-7f3a"}`, `{"node_id":"[host]"}`},

	{"dial tcp: lookup vault.corp.acme.io: no such host", "dial tcp: lookup [host]: no such host"},
	{"lookup VAULT.CORP.ACME.IO.", "lookup [host]."},
	{"/tmp/vault.acme.io.lock", "/tmp/[host].lock"},
	{"open journal.jsonl", "open journal.jsonl"},
	{"main.go:42", "main.go:42"},
	{"trinetra.service", "trinetra.service"},
	{"broker errors.read refused", "broker errors.read refused"},
}

func TestRedactTable(t *testing.T) {
	for _, tc := range redactTable {
		if got := tableRedactor().text(tc.in); got != tc.want {
			t.Errorf("text(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestRedactKeepsDiagnosticText(t *testing.T) {
	for _, s := range []string{
		"plugin exited: signal: killed",
		"component fleet stopped after repeated panics",
		"3fa9c1d2e4b7",
		"github.com/InfoDiveLabs/trinetra/internal/trinetra.(*pluginSupervisor).Start",
		"timeout after 10000ms",
		"context.Canceled",
		"error reading token: permission denied",
		"95% full",
		"plugin issues@0.1.0 crashed",
		"open /etc/trinetra/trinetra.yml: permission denied",
		"runtime error: index out of range [5] with length 3",
		"build go1.27.5 linux/amd64",
		"time=2026-12-11T10:00:00Z level=ERROR msg=boom",
		"uptime 12d 03:04:05",
	} {
		if got := tableRedactor().text(s); got != s {
			t.Errorf("text(%q) = %q, want unchanged", s, got)
		}
	}
}

func TestRedactIsIdempotent(t *testing.T) {
	for _, tc := range redactTable {
		r := tableRedactor()
		once := r.text(tc.in)
		if twice := r.text(once); twice != once {
			t.Errorf("text(text(%q)) = %q, want %q", tc.in, twice, once)
		}
	}
}

func TestRedactAcrossLineBreaksAndQuotes(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"token":"` + ghToken + `"}`, `{"token":"[token]"}`},
		{`{"token": "plainsecretvalue"}`, `{"token": "[token]"}`},
		{"GET /cb?access_token=" + ghToken + "&x=1", "GET /cb?access_token=[token]&x=1"},
		{"GET /cb?access_token=opaque-value-77&x=1", "GET /cb?access_token=[token]&x=1"},
		{"peer 10.0.0.5\n12 retries", "peer [ip]\n12 retries"},
		{"key " + fakeToken("Z2hwXw==") + fakeToken("MTZDN2U0MkYyOTJj") + "\n    6912E7710c838347Ae178B4a done", "key [token] done"},
		{"owner billing-\napi gone", "owner name-1 gone"},
		{"peer 10.0.\n0.5 gone", "peer [ip] gone"},
	}
	for _, tc := range cases {
		if got := tableRedactor().text(tc.in); got != tc.want {
			t.Errorf("text(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

var seeded = []string{
	"web-1", "web-7", "db.lan", "vault", "acme", "10.0.0.5", "0.0.5", "fe80", "52:54:00", "ab:cd:ef",
	"suraj", "deploy", "hunter2", "16C7e42F", "Ae178B4a", "billing", "ops@", "s3cr3t", "bücher",
	"registry", "opaque", "6912E771",
}

func TestRedactHiddenForms(t *testing.T) {
	inputs := []string{
		"panic: dial tcp 10.0.0.5:5432: connect: connection refused [recovered]",
		`panic: runtime error: {"host":"web-7","addr":"[fe80::1%eth0]:22","token":"s3cr3tvalue"}`,
		`panic(main.T{Host:"web-1", User:"suraj"})`,
		"GET /api?access_token=opaque123&next=https://vault.corp.acme.io/x",
		"redirect https%3A%2F%2Fvault.corp.acme.io%2Fv1%3Ftoken%3Ds3cr3t99",
		"double %2531%2530.0.0.5",
		"addr １０.０.０.５ host w​eb-1",
		"mail ops＠acme.example and ops\\u0040acme.example",
		`path \/home\/suraj\/app`,
		"key " + fakeToken("Z2hwXw==") + fakeToken("MTZDN2U0MkYyOTJj") + "\n\t6912E7710c838347Ae178B4a",
		"key " + fakeToken("Z2hwXw==") + fakeToken("MTZDN2U0MkYyOTJj") + "\\n6912E7710c838347Ae178B4a",
		"WEB-1.LAN and Web-1 and web-1.",
		"lookup bücher.acme.example failed",
		"mac 52:54:00:AB:CD:EF and 5254.00ab.cdef",
		"https://deploy:hunter2@registry.acme.internal:5000/v2/app",
		"user: suraj@web-1",
		"login suraj ok",
		"BILLING-API crashed",
		"‮web-1‬",
	}
	r := tableRedactor()
	for _, in := range inputs {
		got := r.text(in)
		low := strings.ToLower(got)
		for _, s := range seeded {
			if strings.Contains(low, strings.ToLower(s)) {
				t.Errorf("text(%q) = %q still holds %q", in, got, s)
			}
		}
	}
}

const realTrace = `panic: dial 10.0.0.5: boom [recovered]
	panic: dial 10.0.0.5: boom

goroutine 42 [running]:
runtime/debug.Stack()
	/usr/local/go/src/runtime/debug/stack.go:26 +0x5e
github.com/InfoDiveLabs/trinetra/internal/trinetra.(*daemon).run(0xc0001a2000, {0x10203a0, 0xc000012345})
	/build/internal/trinetra/daemon.go:812 +0x1d
net/http.(*conn).serve(0xc0002b4000, {0x1029f50, 0xc0001c8000})
	/usr/local/go/src/net/http/server.go:2092 +0x5d0
github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).dispatch(0xc000120000, {0xc000014060, 0x9})
	/home/suraj/go/pkg/mod/github.com/!info!dive!labs/trinetra/sdk@v0.3.0/pluginsdk/server.go:120 +0x2c4
github.com/acme/private/vaultclient.Fetch(...)
	/home/suraj/go/pkg/mod/github.com/acme/private@v1.0.0/vaultclient/fetch.go:33 +0x11
created by net/http.(*Server).Serve in goroutine 1
	/usr/local/go/src/net/http/server.go:3285 +0x4b4
`

func TestStackKeepsOnlyTrinetraFrames(t *testing.T) {
	got := tableRedactor().stack(realTrace)
	want := "github.com/InfoDiveLabs/trinetra/internal/trinetra.(*daemon).run(...)\n" +
		"\tinternal/trinetra/daemon.go:812\n" +
		"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).dispatch(...)\n" +
		"\tsdk/pluginsdk/server.go:120"
	if got != want {
		t.Fatalf("stack:\n%s\nwant:\n%s", got, want)
	}
	for _, s := range []string{"suraj", "/build/", "+0x1d", "goroutine", "0xc0001a2000", "acme", "10.0.0.5", "runtime", "net/http"} {
		if strings.Contains(got, s) {
			t.Errorf("stack holds %q", s)
		}
	}
}

func TestStackPluginsAndCreatedBy(t *testing.T) {
	in := "goroutine 7 [chan receive]:\n" +
		"github.com/InfoDiveLabs/trinetra-plugins/plugins/issues.render(0x1)\n" +
		"\t/src/x/plugins/issues/page.go:40 +0x10\n" +
		"created by github.com/InfoDiveLabs/trinetra/internal/trinetra.(*sup).start in goroutine 1\n" +
		"\t/home/suraj/trinetra/internal/trinetra/sup.go:9 +0x20\n" +
		"github.com/InfoDiveLabs/trinetra/internal/evil.F\x00(0x1)\n" +
		"\t/build/internal/evil/f.go:1 +0x1\n"
	want := "github.com/InfoDiveLabs/trinetra-plugins/plugins/issues.render(...)\n" +
		"\tplugins/issues/page.go:40\n" +
		"created by github.com/InfoDiveLabs/trinetra/internal/trinetra.(*sup).start\n" +
		"\tinternal/trinetra/sup.go:9"
	if got := tableRedactor().stack(in); got != want {
		t.Fatalf("stack:\n%s\nwant:\n%s", got, want)
	}
}

func TestStackWithNoTrinetraFrames(t *testing.T) {
	in := "goroutine 1 [running]:\nmain.main()\n\t/home/suraj/x/main.go:5 +0x1\n"
	for _, s := range []string{in, "", "not a stack at all"} {
		if got := tableRedactor().stack(s); got != "(no Trinetra frames)" {
			t.Errorf("stack(%q) = %q", s, got)
		}
	}
}

func TestStackTeachesUserNames(t *testing.T) {
	r := tableRedactor()
	r.stack(realTrace)
	if got := r.text("owned by suraj"); got != "owned by [user]" {
		t.Errorf("got %q", got)
	}
}

func TestFieldAllowList(t *testing.T) {
	r := tableRedactor()
	cases := []struct{ k, v, want string }{
		{"verb", "stop", "stop"},
		{"exit_code", "137", "137"},
		{"signal", "killed", "killed"},
		{"plugin_version", "0.1.0", "0.1.0"},
		{"target", "billing-api", "[removed]"},
		{"plugin", "uptime", "[removed]"},
		{"kind", "<script>", "[removed]"},
		{"verb", strings.Repeat("a", 65), "[removed]"},
		{"verb", strings.Repeat("x", 64), strings.Repeat("x", 64)},
		{"verb", "", "[removed]"},
		{"call", "10.0.0.5", "[removed]"},
		{"call", "vault.corp.acme.io", "[removed]"},
		{"kind", "WEB-1", "[removed]"},
		{"kind", "Billing-API", "[removed]"},
		{"Verb", "stop", "[removed]"},
	}
	for _, tc := range cases {
		if got := r.field(tc.k, tc.v); got != tc.want {
			t.Errorf("field(%q, %q) = %q, want %q", tc.k, tc.v, got, tc.want)
		}
	}
}

func TestHostNumberingIsFirstSeen(t *testing.T) {
	r := newRedactor([]string{"db.lan", "web-1", "DB.LAN", "web-1.lan", "", "node-9"}, []string{"worker", "billing-api", "worker"})
	got := r.text("web-1 then db.lan then web-1.lan then node-9; worker and billing-api, worker")
	want := "host-2 then host-1 then host-2 then host-3; name-1 and name-2, name-1"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestShortNamesNotMatchedAsWords(t *testing.T) {
	r := newRedactor([]string{"h1"}, []string{"db"})
	in := "mounted sdb1, db is slow on h1"
	if got := r.text(in); got != in {
		t.Errorf("text = %q, want unchanged", got)
	}
	for _, v := range []string{"db", "DB", "h1"} {
		if got := r.field("kind", v); got != "[removed]" {
			t.Errorf("field(kind, %q) = %q", v, got)
		}
	}
}

func TestPlaceholderNamesDoNotRecurse(t *testing.T) {
	r := newRedactor([]string{"host", "token"}, []string{"name", "image"})
	got := r.text("host token name image [token] [host] [image]")
	want := "host-1 host-2 name-1 name-2 [token] [host] [image]"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if again := r.text(got); again != got {
		t.Errorf("second pass %q", again)
	}
}

func timeText(t *testing.T, name, s string, limit time.Duration) {
	t.Helper()
	r := tableRedactor()
	start := time.Now()
	r.text(s)
	r.stack(s)
	if d := time.Since(start); d > limit {
		t.Errorf("%s: %d bytes took %v, limit %v", name, len(s), d, limit)
	}
}

func TestRedactIsLinear(t *testing.T) {
	for _, p := range []string{"a.", "1.", "eyJ"} {
		timeText(t, p, strings.Repeat(p, 16<<10/len(p)), 100*time.Millisecond*raceSlowdown)
	}
}

func TestRedactBoundedOn64KiB(t *testing.T) {
	for _, p := range []string{"a.", "1.", "eyJ", ":", "a:", "a@", "%25", "\\u", "/home/", "a-", "a\n", "0x", "[", "Bearer ", "k=", "1.1.1.1:", "ab:", "x/y:"} {
		timeText(t, p, strings.Repeat(p, 64<<10/len(p)), time.Second*raceSlowdown)
	}
}
