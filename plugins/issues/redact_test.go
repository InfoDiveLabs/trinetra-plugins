package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	hex64     = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	base64Key = "q3Yx9F2b+Kd7Lm0Pz8Wv1Rt5Ns4Hj6Gc2Ae9Bf0Xy8="
)

var (
	ghToken    = fakeToken("Z2hwXw==") + fakeToken("MTZDN2U0MkYyOTJjNjkxMkU3NzEwYzgzODM0N0FlMTc4QjRh")
	discordURL = fakeToken("aHR0cHM6Ly9kaXNjb3JkLmNvbS9hcGkvd2ViaG9va3Mv") + fakeToken("MTIzNDU2Nzg5MDEyMzQ1Njc4L0FiQ2RFZkdoSWpLbE1uT3BRclN0VXZXeFl6MDEyMzQ1Njc4OV8tQWJDZEVmR2hJaktsTW5PcFFyU3RVdld4WXowMTIzNDU=")
)

func tableRedactor(inputs ...string) *redactor {
	return newRedactor([]string{"web-1", "db.lan"}, []string{"billing-api"}, inputs...)
}

var redactTable = []struct{ in, want string }{
	{"token " + ghToken + " end", "token [token] end"},
	{fakeToken("Z2l0aHViX3BhdF8=") + fakeToken("MTFBQkNERUZHMGFiY2RlZmdoaWprbF9tbm9wcXJzdHV2d3h5ejAxMjM0NTY3ODlBQkNERUZHSElKS0xNTk9QUVJTVFVWV1hZWmFiY2RlZg=="), "[token]"},
	{fakeToken("eG94Yi0=") + fakeToken("MjA0OC0zNTIwLWFiY0RFRmdoaUpLTG1ub1BRUnN0dVZXWA=="), "[token]"},
	{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk", "[token]"},
	{"Authorization: Bearer abc.def-ghi", "Authorization: Bearer [token]"},
	{"Authorization: Basic ZGVwbG95Omh1bnRlcjI=", "Authorization: Basic [token]"},
	{"Authorization: Token 9944b09199c62bcf9418", "Authorization: Token [token]"},
	{"Authorization: 9944b09199c62bcf9418", "Authorization: [token]"},
	{"key " + fakeToken("QUtJQQ==") + fakeToken("SU9TRk9ETk43RVhBTVBMRQ==") + " used", "key [token] used"},
	{"digest " + hex64, "digest [token]"},
	{"secret " + base64Key + " loaded", "secret [token] loaded"},
	{"password=hunter2 rejected", "password=[token] rejected"},
	{"password: hunter2", "password: [token]"},
	{"token: s3cr3tvalue", "token: [token]"},
	{`password="correct horse battery" set`, `password="[token]" set`},
	{`{"password": "correct horse"}`, `{"password": "[token]"}`},
	{"password=hunt,er2secret&x=1", "password=[token]&x=1"},
	{"pwd=abc pass=abc auth=abc", "pwd=[token] pass=[token] auth=[token]"},
	{"x-api-key: abcdef123", "x-api-key: [token]"},
	{"Cookie: session=abc123def", "Cookie: [token]"},
	{fakeToken("LS0tLS1CRUdJTiA=") + fakeToken("UlNBIFBSSVZBVEUgS0VZLS0tLS0=") + "\nMIIEpAIBAAKCAQEA\nabc\n-----END RSA PRIVATE KEY-----", "[token]"},
	{"GET /cb?code=4a7f9c2e11d0&sig=Zm9vYmFy&key=AIzaSyA1b2C3d4", "GET /cb?code=[token]&sig=[token]&key=[token]"},

	{"https://deploy:hunter2@registry.acme.internal:5000/v2/app", "https://[host]/[path]"},
	{"http://10.0.0.5:9090/metrics", "http://[host]/[path]"},
	{"postgres://u:p@db.lan:5432/app?sslmode=disable", "postgres://[host]/[path]"},
	{"https://github.com/InfoDiveLabs/trinetra/issues/1", "https://github.com/InfoDiveLabs/trinetra/issues/1"},
	{"https://github.com/acme-corp/infra-secrets.git", "https://github.com/[path]"},
	{"see https://github.com.evil.example/x.", "see https://[host]/[path]."},
	{"get http://[fe80::1]:8080/x", "get http://[host]/[path]"},
	{`Post "` + discordURL + `": EOF`, `Post "https://[host]/[path]": EOF`},
	{`Get "https://registry.corp.io:5000/v2/teamx/appy/manifests/latest": EOF`, `Get "https://[host]/[path]": EOF`},
	{"unix:///home/suraj/s.sock", "unix://~/s.sock"},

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
	{"mapped ::ffff:10.0.0.5 seen", "mapped [ip] seen"},
	{"ssh [10.0.0.5]:22", "ssh [ip]"},
	{"write ip6 ::->2001:db8::1: sendto: no route to host", "write ip6 [ip]->[ip]: sendto: no route to host"},
	{"ping fe80::5054:ff:feab:cdef: timeout", "ping [ip]: timeout"},
	{"lookup x on fe80::1: no route", "lookup [host] on [ip]: no route"},
	{"bind ::1: in use", "bind [ip]: in use"},
	{"error:2001:db8::1 bad", "error:[ip] bad"},
	{"zone fe80::1%ab12 down", "zone [ip] down"},

	{"trinetra 1.27.5", "trinetra 1.27.5"},
	{"version 0.8.0-beta.2", "version 0.8.0-beta.2"},
	{"at 12:34:56 it stopped", "at 12:34:56 it stopped"},
	{"exit status 137", "exit status 137"},

	{"/home/suraj/app/config.yml owned by suraj", "~/app/config.yml owned by [user]"},
	{"owned by suraj, see /home/suraj/x", "owned by [user], see ~/x"},
	{"/Users/suraj/x", "~/x"},
	{"/HOME/suraj/x", "~/x"},
	{"C:\\Users\\suraj\\x", "~\\x"},
	{"/root/.ssh/id", "~/.ssh/id"},
	{"sudo: deploy : a password is required", "sudo: [user] : a password is required"},
	{"uid=1000(suraj) gid=1000(staff)", "uid=1000([user]) gid=1000([user])"},
	{"user=suraj denied", "user=[user] denied"},
	{"Failed password for suraj from x", "Failed password for [user] from x"},

	{"pull nginx:1.27 failed", "pull [image] failed"},
	{"registry.acme.internal:5000/team/app@sha256:" + hex64, "[image]"},
	{"docker.io/library/redis", "[image]"},
	{"ghcr.io/infodivelabs/trinetra:0.8.0", "ghcr.io/infodivelabs/trinetra:0.8.0"},
	{"pull access denied for teamx/billing, repository does not exist", "pull access denied for [image], repository does not exist"},
	{"zeta-billing:42 exited", "[image] exited"},
	{"myorg/my.app:2", "[image]"},

	{"web-1 lost db.lan, WEB-1 retried", "host-1 lost host-2, host-1 retried"},
	{"billing-api is not a container this plugin may control", "name-1 is not a container this plugin may control"},
	{"web-1.lan answered", "host-1 answered"},
	{"web-1_data billing-api-db billing-api2 svc.web-1 x.billing-api", "host-1 name-1 name-1 host-1 name-1"},
	{"web-10 is another host", "web-10 is another host"},
	{"web-1:8080 up", "host-1:8080 up"},
	{"host=web-9 port=22", "host=[host] port=22"},
	{`{"node_id":"n-7f3a"}`, `{"node_id":"[host]"}`},

	{"dial tcp: lookup vault.corp.acme.io: no such host", "dial tcp: lookup [host]: no such host"},
	{"lookup VAULT.CORP.ACME.IO.", "lookup [host]."},
	{"/tmp/vault.acme.io.lock", "/tmp/[host].lock"},
	{"open journal.jsonl", "open journal.jsonl"},
	{"main.go:42", "main.go:42"},
	{"trinetra.service", "trinetra.service"},
	{"broker errors.read refused", "broker errors.read refused"},
	{"rpc Plugin.Errors: rate limited", "rpc Plugin.Errors: rate limited"},

	{"dial tcp: lookup qwdb on 10.9.8.1:53: no such host", "dial tcp: lookup [host] on [ip]: no such host"},
	{"hostname: qwbox3", "hostname: [host]"},
	{"server: qwbox5", "server: [host]"},
	{"dial tcp qwbox7:5432: connect: connection refused", "dial tcp [host]:5432: connect: connection refused"},
	{"ssh: connect to host qwbox9 port 22", "ssh: connect to host [host] port 22"},
	{"lookup failed: timeout; server: closed; image: not found; hostname: not set", "lookup failed: timeout; server: closed; image: not found; hostname: not set"},
	{"dial tcp backend: refused; connect to host later", "dial tcp backend: refused; connect to host later"},
	{"component plugin:error-journal failed", "component plugin:error-journal failed"},
	{"version:0.8.0-beta.2 go:1.27.5 sdk:v0.3.0 state:in-progress tcp:connection-refused", "version:0.8.0-beta.2 go:1.27.5 sdk:v0.3.0 state:in-progress tcp:connection-refused"},
	{"route 10.9.8.7/10.9.8.6", "route [ip]/[ip]"},
	{"bot " + fakeToken("MTIzNDU2Nzg5Og==") + fakeToken("QUFIZHFUY3ZDSDF2R1dKeGZTZW9mU0FzMEs1UEFMRHNhdzA=") + " rejected", "bot [token] rejected"},
	{"SMTP_PASS=x1 REDIS_AUTH=x2 PG_PWD=x3", "SMTP_PASS=[token] REDIS_AUTH=[token] PG_PWD=[token]"},
	{"run --password hunter2 now", "run --password [token] now"},
	{"keys " + fakeToken("Z2xwYXQt") + fakeToken("YWJjZGVmZ2hpajAxMjM0NTY3ODk=") + " " + fakeToken("c2tfbGl2ZV8=") + fakeToken("YWJjZGVmZ2hpajAxMjM0NTY3ODlhYmNk") + " " + fakeToken("QVNJQQ==") + fakeToken("SU9TRk9ETk43RVhBTVBMRQ=="), "keys [token] [token] [token]"},
	{"Pulling from qwuser/qwrepo", "Pulling from [image]"},
	{"No such image: qwuser/qwrepo", "No such image: [image]"},
	{"image:registry.qwcorp.io/qwteam/qwapp:1.2", "image:[image]"},
	{"https://github.com/InfoDiveLabs/trinetra/issues/1?x=qwsecretvalue99", "https://github.com/InfoDiveLabs/trinetra/issues/1?[query]"},
	{"https://github.com/InfoDiveLabs/trinetra/issues?q=3fa9c1d2e4b7", "https://github.com/InfoDiveLabs/trinetra/issues?q=3fa9c1d2e4b7"},
	{"https://github.com/InfoDiveLabs/../qwcorp/repo", "https://github.com/[path]"},
	{"git@github.com:qwcorp/infra.git", "git@github.com:[path]"},
	{"read io.EOF from trinetra_0.8.0_linux_amd64.tar.gz", "read io.EOF from trinetra_0.8.0_linux_amd64.tar.gz"},
	{"50%ab done", "50%ab done"},
	{"addr 192&#46;168&#46;1&#46;20", "addr [ip]"},
	{"addr 10\\x2e0\\x2e0\\x2e5", "addr [ip]"},
	{"WEB\u20111 down", "host-1 down"},
	{"errors:\n3fa9c1d2e4b7\n8bc19f00aa12\n77de01c3b9f4\nend", "errors:\n3fa9c1d2e4b7\n8bc19f00aa12\n77de01c3b9f4\nend"},
	{"/proc/1/root/etc", "/proc/1/root/etc"},
	{"POST /users/invite failed: invite expired; resend the invite", "POST /users/invite failed: invite expired; resend the invite"},
	{"login:failed after failed attempt; owner=InfoDiveLabs github.com/InfoDiveLabs/trinetra/sdk", "login:failed after failed attempt; owner=InfoDiveLabs github.com/InfoDiveLabs/trinetra/sdk"},
	{"pulled ghcr.io/infodivelabs/trinetra:0.8.0@sha256:" + hex64 + " then trinetra restarted; github.com/InfoDiveLabs/trinetra/internal/trinetra.Run",
		"pulled ghcr.io/infodivelabs/trinetra:0.8.0@sha256:[token] then trinetra restarted; github.com/InfoDiveLabs/trinetra/internal/trinetra.Run"},
}

func TestRedactTable(t *testing.T) {
	for _, tc := range redactTable {
		if got := tableRedactor(tc.in).text(tc.in); got != tc.want {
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
		"call Page.Render failed",
		"95% full",
		"plugin issues@0.1.0 crashed",
		"open /etc/trinetra/trinetra.yml: permission denied",
		"runtime error: index out of range [5] with length 3",
		"build go1.27.5 linux/amd64",
		"time=2026-12-11T10:00:00Z level=ERROR msg=boom",
		"uptime 12d 03:04:05",
	} {
		if got := tableRedactor(s).text(s); got != s {
			t.Errorf("text(%q) = %q, want unchanged", s, got)
		}
	}
}

func idempotenceFixtures() []string {
	var all []string
	for _, tc := range redactTable {
		all = append(all, tc.in)
	}
	for _, p := range leakProbes {
		all = append(all, p.in)
	}
	return append(all, hiddenInputs...)
}

func TestRedactIsIdempotent(t *testing.T) {
	for _, in := range idempotenceFixtures() {
		r := probeRedactor(in)
		once := r.text(in)
		if twice := r.text(once); twice != once {
			t.Errorf("text(text(%q)) = %q, want %q", in, twice, once)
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
		if got := tableRedactor(tc.in).text(tc.in); got != tc.want {
			t.Errorf("text(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

var seeded = []string{
	"web-1", "web-7", "db.lan", "vault", "acme", "10.0.0.5", "0.0.5", "fe80", "52:54:00", "ab:cd:ef",
	"suraj", "deploy", "hunter2", "16C7e42F", "Ae178B4a", "billing", "ops@", "s3cr3t", "bücher",
	"registry", "opaque", "6912E771",
}

var hiddenInputs = []string{
	"panic: dial tcp 10.0.0.5:5432: connect: connection refused [recovered]",
	`panic: runtime error: {"host":"web-7","addr":"[fe80::1%eth0]:22","token":"s3cr3tvalue"}`,
	`panic(main.T{Host:"web-1", User:"suraj"})`,
	"GET /api?access_token=opaque123&next=https://vault.corp.acme.io/x",
	"redirect https%3A%2F%2Fvault.corp.acme.io%2Fv1%3Ftoken%3Ds3cr3t99",
	"double %2531%2530.0.0.5",
	"addr \uff11\uff10.\uff10.\uff10.\uff15 host w\u200beb-1",
	"mail ops\uff20acme.example and ops\\u0040acme.example",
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
	"\u202eweb-1\u202c",
	"addr \uff05\uff12\uff25 10&#x2e;0&#x2e;0&#x2e;5",
}

func TestRedactHiddenForms(t *testing.T) {
	r := tableRedactor(hiddenInputs...)
	for _, in := range hiddenInputs {
		got := r.text(in)
		low := strings.ToLower(got)
		for _, s := range seeded {
			if strings.Contains(low, strings.ToLower(s)) {
				t.Errorf("text(%q) = %q still holds %q", in, got, s)
			}
		}
	}
}

func probeRedactor(inputs ...string) *redactor {
	return newRedactor([]string{"edge.acme.internal", "web-1"},
		[]string{"acme", "billing-api", "registry.acme.internal:5000/team/app:1.2"}, inputs...)
}

var leakProbes = []struct {
	in    string
	leaks []string
}{
	{"node edge unreachable; edge:22; EDGE", []string{"edge"}},
	{"network acme_default not found; volume acme_dbdata; container acme-web-1", []string{"acme", "web-1"}},
	{"web-1_data billing-api-db billing-api2 svc.web-1 x.billing-api", []string{"web-1", "billing"}},
	{"team/app restarted; app team/app:2.0 pulled", []string{"team/app"}},
	{"pull access denied for teamx/billing, repository does not exist", []string{"teamx", "billing"}},
	{"acme-billing:42 and myorg/my.app:2", []string{"acme", "billing", "myorg", "my.app"}},
	{`Get "https://registry.corp.io:5000/v2/teamx/appy/manifests/latest": EOF`, []string{"teamx", "appy", "corp"}},
	{`Post "` + discordURL + `": EOF`, []string{"123456789012345678", "AbCdEfGh"}},
	{fakeToken("ZGlzY29yZC5jb20vYXBpL3dlYmhvb2tzLw==") + fakeToken("MTIzNDU2Nzg5MDEyMzQ1Njc4L0FiQ2RFZkdoSWpLbE1uT3BRclN0VXZXeFl6MDEyMzQ1Njc4OV8tQWJDZEVmR2hJaktsTW5PcFFyU3RVdld4WXowMTIzNDU="), []string{"AbCdEfGh"}},
	{"post " + fakeToken("aHR0cHM6Ly9ob29rcy5zbGFjay5jb20vc2VydmljZXMv") + fakeToken("VDAxQUJDREVGL0IwMUFCQ0RFRi9hYmNkRUZHSGlqa2xNTk9QcXJzdFVWV1g=") + " failed", []string{"T01ABCDEF", "abcdEFGH"}},
	{fakeToken("aG9va3Muc2xhY2suY29tL3NlcnZpY2VzLw==") + fakeToken("VDAxQUJDREVGL0IwMUFCQ0RFRi9hYmNkRUZHSGlqa2xNTk9QcXJzdFVWV1g="), []string{"T01ABCDEF", "abcdEFGH"}},
	{"post https://ntfy.sh/acme-secret-topic-x9 failed", []string{"secret-topic"}},
	{"key wJalrXUtnFEMI/abcd/bPxRfiCY3XAMPLEK5Yxyzq", []string{"wJalrXUtnFEMI", "bPxRfiCY3"}},
	{"write ip6 ::->2001:db8::1: sendto: no route to host", []string{"2001", "db8"}},
	{"ping fe80::5054:ff:feab:cdef: timeout", []string{"fe80", "5054"}},
	{"error:2001:db8::1 bad", []string{"db8"}},
	{"title: deploy failed for suraj", []string{"suraj"}},
	{"msg: open /home/suraj/x: denied", []string{"suraj"}},
}

func TestReviewLeakProbes(t *testing.T) {
	all := make([]string, len(leakProbes))
	for i, p := range leakProbes {
		all[i] = p.in
	}
	r := probeRedactor(all...)
	for _, p := range leakProbes {
		got := strings.ToLower(r.text(p.in))
		for _, l := range p.leaks {
			if strings.Contains(got, strings.ToLower(l)) {
				t.Errorf("text(%q) = %q still holds %q", p.in, got, l)
			}
		}
	}
}

func TestRedactionIsOrderFree(t *testing.T) {
	parts := []string{"title: deploy failed for suraj", "msg: open /home/suraj/x: denied", realTrace}
	r := tableRedactor(parts...)
	a := []string{r.field("call", "suraj"), r.text(parts[0]), r.stack(parts[2]), r.text(parts[1]), r.field("call", "suraj")}
	r2 := tableRedactor(parts[2], parts[1], parts[0])
	b := []string{r2.field("call", "suraj"), r2.text(parts[0]), r2.stack(parts[2]), r2.text(parts[1]), r2.field("call", "suraj")}
	if fmt.Sprint(a) != fmt.Sprint(b) || a[0] != a[4] || a[0] != "[removed]" || strings.Contains(a[1], "suraj") {
		t.Errorf("order changed output:\n%q\n%q", a, b)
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

const wantTrace = "github.com/InfoDiveLabs/trinetra/internal/trinetra.(*daemon).run(...)\n" +
	"\tinternal/trinetra/daemon.go:812\n" +
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk.(*Plugin).dispatch(...)\n" +
	"\tsdk/pluginsdk/server.go:120"

func TestStackKeepsOnlyTrinetraFrames(t *testing.T) {
	got := tableRedactor(realTrace).stack(realTrace)
	if got != wantTrace {
		t.Fatalf("stack:\n%s\nwant:\n%s", got, wantTrace)
	}
	for _, s := range []string{"suraj", "/build/", "+0x1d", "goroutine", "0xc0001a2000", "acme", "10.0.0.5", "runtime", "net/http"} {
		if strings.Contains(got, s) {
			t.Errorf("stack holds %q", s)
		}
	}
}

func TestStackSurvivesTrinetraNamedHost(t *testing.T) {
	r := newRedactor([]string{"trinetra", "daemon"}, []string{"trinetra", "infodivelabs", "pluginsdk"}, realTrace)
	if got := r.stack(realTrace); got != wantTrace {
		t.Fatalf("stack:\n%s\nwant:\n%s", got, wantTrace)
	}
	in := "pulled ghcr.io/infodivelabs/trinetra:0.8.0 then trinetra restarted; github.com/InfoDiveLabs/trinetra/sdk"
	if got := r.text(in); got != in {
		t.Errorf("text = %q", got)
	}
}

func TestStackPluginsAndCreatedBy(t *testing.T) {
	in := "goroutine 7 [chan receive]:\n" +
		"github.com/InfoDiveLabs/trinetra-plugins/plugins/issues.render(0x1)\n" +
		"\t/src/x/plugins/issues/page.go:40 +0x10\n" +
		"created by github.com/InfoDiveLabs/trinetra/internal/trinetra.(*sup).start in goroutine 1\n" +
		"\t/home/suraj/trinetra/internal/trinetra/sup.go:9 +0x20\n" +
		"github.com/InfoDiveLabs/trinetra/internal/evil.F\x00(0x1)\n" +
		"\t/build/internal/evil/f.go:1 +0x1\n" +
		"github.com/InfoDiveLabs/trinetra/internal/x.F10.0.0.5.acme.internal(0x1)\n" +
		"\t/build/internal/x/f.go:1 +0x1\n" +
		"github.com/InfoDiveLabs/trinetra/internal/x.G(0x1)\n" +
		"\t/build/internal/x/web-1.go:1 +0x1\n"
	want := "github.com/InfoDiveLabs/trinetra-plugins/plugins/issues.render(...)\n" +
		"\tplugins/issues/page.go:40\n" +
		"created by github.com/InfoDiveLabs/trinetra/internal/trinetra.(*sup).start\n" +
		"\tinternal/trinetra/sup.go:9"
	if got := tableRedactor(in).stack(in); got != want {
		t.Fatalf("stack:\n%s\nwant:\n%s", got, want)
	}
}

func TestStackWithNoTrinetraFrames(t *testing.T) {
	in := "goroutine 1 [running]:\nmain.main()\n\t/home/suraj/x/main.go:5 +0x1\n"
	for _, s := range []string{in, "", "not a stack at all"} {
		if got := tableRedactor(s).stack(s); got != "(no Trinetra frames)" {
			t.Errorf("stack(%q) = %q", s, got)
		}
	}
}

func TestFieldAllowList(t *testing.T) {
	r := tableRedactor()
	cases := []struct{ k, v, want string }{
		{"verb", "stop", "stop"},
		{"exit_code", "137", "137"},
		{"signal", "killed", "killed"},
		{"plugin_version", "0.1.0", "0.1.0"},
		{"call", "Plugin.Errors", "Plugin.Errors"},
		{"call", "Page.Render", "Page.Render"},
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
	r := newRedactor([]string{"db.lan", "web-1", "DB.LAN", "web-1.lan", "", "node-9", "edge.acme.internal"}, []string{"worker", "billing-api", "worker"})
	got := r.text("web-1 then db.lan then web-1.lan then node-9; worker and billing-api, worker; edge")
	want := "host-2 then host-1 then host-2 then host-3; name-1 and name-2, name-1; host-4"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestOperatorNamesAlwaysRedacted(t *testing.T) {
	inputs := []string{"/home/bob/x: bob has no access; /home/pi/.ssh: pi denied", "/home/admin/x"}
	r := newRedactor([]string{"pve", "nas", "proxmox", "registry", "core", "home.lan", "trinetra", "daemon"},
		[]string{"db", "app", "qwbackup.service", "infodivelabs"}, inputs...)
	cases := []struct{ in, want string }{
		{"node pve unreachable; nas:445 timeout; container db exited; app restarted", "node host-1 unreachable; host-2:445 timeout; container name-1 exited; name-2 restarted"},
		{inputs[0], "~/x: [user] has no access; ~/.ssh: [user] denied"},
		{"host proxmox down; registry unreachable; ssh home; core:22", "host host-3 down; host-4 unreachable; ssh host-6; host-5:22"},
		{"mounted sdb1, db is slow; PVE and Nas", "mounted sdb1, name-1 is slow; host-1 and host-2"},
		{"unit qwbackup failed; qwbackup.service: exited; restart qwbackup", "unit name-3 failed; name-3: exited; restart name-3"},
		{"trinetra restarted by infodivelabs; admin logged in", "trinetra restarted by infodivelabs; admin logged in"},
	}
	for _, tc := range cases {
		if got := r.text(tc.in); got != tc.want {
			t.Errorf("text(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
		if got := r.text(r.text(tc.in)); got != r.text(tc.in) {
			t.Errorf("not idempotent: %q", got)
		}
	}
	for _, v := range []string{"db", "DB", "pve", "app", "bob"} {
		if got := r.field("kind", v); got != "[removed]" {
			t.Errorf("field(kind, %q) = %q", v, got)
		}
	}
	if got := r.stack(realTrace); got != wantTrace {
		t.Errorf("stack:\n%s", got)
	}
}

func TestPlaceholderWordsStayStable(t *testing.T) {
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
	hosts := make([]string, 50)
	for i := range hosts {
		hosts[i] = fmt.Sprintf("node-%02d.acme.internal", i)
	}
	r := newRedactor(hosts, []string{"billing-api", "acme", "registry.acme.internal:5000/team/app:1.2"}, "/home/suraj/x")
	start := time.Now()
	r.text(s)
	r.stack(s)
	r.field("call", s)
	if d := time.Since(start); d > limit {
		t.Errorf("%q: %d bytes took %v, limit %v", name, len(s), d, limit)
	}
}

func TestRedactIsLinear(t *testing.T) {
	for _, p := range []string{"a.", "1.", "eyJ"} {
		timeText(t, p, strings.Repeat(p, 16<<10/len(p)), 100*time.Millisecond*raceSlowdown)
	}
}

func TestRedactBoundedOn64KiB(t *testing.T) {
	classes := []string{
		"ghp_", "eyJ", "eyJa.", "Bearer ", "Authorization: ", "password=", "password: ", "x-key: ", "?code=", "a", "aB3/", "aB3", fakeToken("LS0tLS1CRUdJTiA=") + fakeToken("UFJJVkFURSBLRVktLS0tLQ=="),
		"a://", "https://a/", "a@", "a@b.", "ab:", "ab-", "a:", "::", "1:", "[", "[::1", "1.", "1.1.1.1:",
		"/home/", "/Users/a/", "uid=1(", "sudo: a :", "user=", "suraj ",
		"a.b/c:1@", "x/y:", "for a/", "a-1:", "web-1_", "acme_", "node-01.", "host=", "\"host\":\"",
		"a.", "a.b.", "GHCR.IO ", "ghcr.io ", "Plugin.", "%25", "%ab", "&#46;", "&amp;", "\\u", "\\x2e", "\uff0e",
		"a\n", "\\n", "a\n\t", "github.com/InfoDiveLabs/trinetra/internal/x.F()\n\t/x.go:1\n",
	}
	for _, p := range classes {
		timeText(t, p, strings.Repeat(p, 64<<10/len(p)), time.Second*raceSlowdown)
	}
}
