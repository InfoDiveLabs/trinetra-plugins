package main

import (
	"html"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	removedValue = "[removed]"
	noFrames     = "(no Trinetra frames)"
	minLooseWord = 4
	maxUsers     = 64
	maxDecode    = 4
	minWrapPart  = 8
)

var (
	pctRe     = regexp.MustCompile(`(?:%[0-9A-Fa-f]{2})+`)
	uEscRe    = regexp.MustCompile(`\\u([0-9A-Fa-f]{4})|\\U([0-9A-Fa-f]{8})|\\x([0-9A-Fa-f]{2})`)
	jsonEscRe = regexp.MustCompile(`\\[/"@]`)
	breakRe   = regexp.MustCompile(`(?:\r\n|\n|\r|\\r\\n|\\n|\\r)[ \t]*`)

	pemRe      = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|\z)`)
	webhookRe  = regexp.MustCompile(`(?i)((?:discord(?:app)?\.com/api/webhooks|hooks\.slack\.com/(?:services|workflows|triggers))/)[A-Za-z0-9/_-]+`)
	tokenRe    = regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[abposr]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|eyJ[A-Za-z0-9_-]{2,}\.[A-Za-z0-9_-]{2,}\.[A-Za-z0-9_-]*|\b\d{8,10}:[A-Za-z0-9_-]{35}\b|glpat-[A-Za-z0-9_-]{20,}|(?:sk|rk|pk)_(?:live|test)_[A-Za-z0-9]{16,}|ASIA[0-9A-Z]{16}`)
	flagRe     = regexp.MustCompile(`(?i)(--(?:password|passwd|pass|token|secret|api-key|apikey|auth-token)(?:[ \t]+|=))([^\s"'-][^\s"']*)`)
	gitSSHRe   = regexp.MustCompile(`(?i)\bgit@github\.com:([^\s"'<>]+)`)
	hostOpRe   = regexp.MustCompile(`(?i)\b(lookup|connect to host|dial (?:tcp|udp|ip)[46]?)([ \t]+)([A-Za-z0-9_][A-Za-z0-9_.-]*)`)
	ipPrefixRe = regexp.MustCompile(`\[ip\]/\d{1,2}\b`)
	searchQRe  = regexp.MustCompile(`^q=[0-9a-f]{12}$`)
	authzRe    = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization"?[ \t]*[:=][ \t]*"?)(?:(bearer|basic|token|digest|negotiate|apikey|key|bot)([ \t]+))?([^\s"'<>,]+)`)
	authRe     = regexp.MustCompile(`(?i)\b(bearer|basic)((?:[ \t]|%20|\+)+)([A-Za-z0-9._~+/-]+=*)`)
	headerRe   = regexp.MustCompile(`(?i)\b(x-[a-z0-9-]*(?:key|token|secret|auth|signature|session)[a-z0-9-]*|cookie|set-cookie)(:[ \t]*)([^\r\n]+)`)
	secretKVRe = regexp.MustCompile(`(?i)((?:password|passwd|passphrase|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credentials?|session[_-]?id|cookie)[A-Za-z0-9_.-]*|(?:\b|_)(?:pass|pwd|auth)\b)(["']?[ \t]*[:=][ \t]*)("[^"\r\n]*"|'[^'\r\n]*'|[^\s"'&<>]+)`)
	queryRe    = regexp.MustCompile(`(?i)([?&;](?:code|sig|signature|key|token|secret|auth|state|apikey|api_key|access_token|client_secret|password|pass|pwd)=)([^&\s"'#<>]+)`)
	userinfoRe = regexp.MustCompile(`([A-Za-z0-9._~-]+):([^\s@/"'<>]+)@`)
	hexRe      = regexp.MustCompile(`[0-9A-Fa-f]{32,}`)
	b64Re      = regexp.MustCompile(`[A-Za-z0-9+/_-]{40,}=*`)

	urlRe   = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]{0,30})://([^/\s?#"'<>]*)([^\s"'<>]*)`)
	emailRe = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*`)
	macRe   = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}(?::[0-9a-f]{2}){5}|[0-9a-f]{2}(?:-[0-9a-f]{2}){5}|[0-9a-f]{4}\.[0-9a-f]{4}\.[0-9a-f]{4})\b`)
	ip6BrRe = regexp.MustCompile(`\[((?:[0-9A-Fa-f]{1,4}|:)(?::[0-9A-Fa-f]{0,4}){1,7}(?:\.\d{1,3}){0,3})(?:%[0-9A-Za-z._~-]+)?\](?::\d{1,5})?`)
	ip6Re   = regexp.MustCompile(`((?:[0-9A-Fa-f]{1,4}|:)(?::[0-9A-Fa-f]{0,4}){1,7}(?:\.\d{1,3}){0,3})(%[0-9A-Za-z_~-]+)?`)
	ip4BrRe = regexp.MustCompile(`\[\d{1,3}(?:\.\d{1,3}){3}\](?::\d{1,5})?`)
	ip4Re   = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5}\b)?`)

	homeRe      = regexp.MustCompile(`(^|[^A-Za-z0-9_.~-])((?:/var)?/[Hh][Oo][Mm][Ee]|/Users)/([^/\s"'<>:;,()\[\]]+)(/?)`)
	rootRe      = regexp.MustCompile(`(^|[^A-Za-z0-9_.~/-])/root\b(/?)`)
	winHomeRe   = regexp.MustCompile(`(?i)\b[a-z]:\\{1,2}users\\{1,2}([^\\\s"'<>]+)(\\{0,2})`)
	userKVRe    = regexp.MustCompile(`(?i)\b(user(?:_?name)?|logname)(=)([^\s"'&,;)}<>\[\]]+)`)
	userQuoteRe = regexp.MustCompile(`(?i)\b(user(?:_?name)?|logname)("?\s*[:=]\s*")([^"]*)"`)
	uidRe       = regexp.MustCompile(`\b(uid|gid|euid|egid)=(\d+)\(([^)\s]+)\)`)
	sudoRe      = regexp.MustCompile(`\bsudo: ([^\s:]+) :`)
	userProseRe = regexp.MustCompile(`(?i)(?:failed password for (?:invalid user )?|for user |~)([a-z_][a-z0-9_.-]{2,31})|/var/mail/([a-z_][a-z0-9_.-]{2,31})`)

	imageRe   = regexp.MustCompile(`(?i)((?:[a-z0-9-]+(?:\.[a-z0-9-]+)+|localhost)(?::\d{1,5})?/)?([a-z0-9]+(?:[._-]+[a-z0-9]+)*(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)*)(:[a-z0-9_][a-z0-9_.-]{0,127})?(@sha256:(?:[0-9a-f]{64}|\[token\]))?`)
	kwImageRe = regexp.MustCompile(`(?i)\b(pull|image|for|from|manifest|repository)(:?[ \t]+"?|:"?)([a-z0-9][a-z0-9._-]*(?:/[a-z0-9][a-z0-9._-]*)+(?::[a-z0-9_][a-z0-9_.-]{0,127})?(?:@sha256:(?:[0-9a-f]{64}|\[token\]))?)`)

	hostKVRe    = regexp.MustCompile(`(?i)\b(host(?:name)?|node(?:_?(?:id|name))?|server|peer|remote(?:_?addr)?|addr(?:ess)?|container(?:_?name)?|image|project|unit|target|instance)(=|:[ \t]*)([^\s"'&,;)}<>\[\]]+)`)
	hostQuoteRe = regexp.MustCompile(`(?i)\b(host(?:name)?|node(?:_?(?:id|name))?|server|peer|remote(?:_?addr)?|addr(?:ess)?|container(?:_?name)?|image|project|unit|target|instance)("?\s*[:=]\s*")([^"]*)"`)
	placeTokRe  = regexp.MustCompile(`^(?:host|name)-\d+$`)
	placeholdRe = regexp.MustCompile(`^(?:(?:host|name)-\d+(?::\d+)?|\[[a-z]+\](?::\d+)?)$`)
	plainValRe  = regexp.MustCompile(`^(?::?\d[\d.]*|v\d[\d.]*|.{1,2})$`)

	fqdnRe       = regexp.MustCompile(`[\p{L}\p{N}_][\p{L}\p{N}_-]*(?:\.[\p{L}\p{N}_][\p{L}\p{N}_-]*)*\.\p{L}{2,24}`)
	goIdentRe    = regexp.MustCompile(`^[a-z][a-z0-9]*\.(?:[A-Z][A-Za-z0-9]*[a-z][A-Za-z0-9]*|[A-Z][A-Z0-9]+)$`)
	methodRe     = regexp.MustCompile(`^[A-Z][A-Za-z]{0,40}\.[A-Z][A-Za-z]{1,40}$`)
	versionRe    = regexp.MustCompile(`^v?\d+(?:\.\d+)*$`)
	fieldValueRe = regexp.MustCompile(`^[A-Za-z0-9._ -]{1,64}$`)

	frameFuncRe = regexp.MustCompile(`^github\.com/InfoDiveLabs/trinetra(?:-plugins)?/[A-Za-z0-9_./()*\[\]-]+$`)
	framePkgRe  = regexp.MustCompile(`^(?:internal|sdk|cmd|plugins)(?:/[A-Za-z0-9_.-]+)*$`)
	frameFileRe = regexp.MustCompile(`^\t\S*?([A-Za-z0-9_.-]+\.go):(\d+)(?: \+0x[0-9a-f]+)?\s*$`)
)

var notTLD = wordSet("go json jsonl sock service yml yaml toml conf log txt md sh pid lock db tmp html js css mod sum")

var fileExt = wordSet("go json jsonl sock service yml yaml toml conf log txt md sh pid lock db tmp html js css mod sum " +
	"py rs ts tsx jsx c h cc cpp hpp java rb php swift kt cs tmpl tpl ini cfg env xml csv sql proto")

var vocabulary = wordSet("alerts.deliver alerts.raise alerts.read config.write docker.control docker.prune docker.read " +
	"docker.socket docker.update errors.read files.read files.write fleet.control fleet.read hw.gpu logs.files logs.read " +
	"metrics.publish metrics.read net.icmp net.listen net.outbound net.unix notify.send plugins.manage resources.raise nav.page")

var protected = wordSet("trinetra infodivelabs trinetra-plugins trinetra-plugin trinetra-web trinetra-ctl trinetra-registry " +
	"trinetra-release trinetra-broker trinetra-agent github.com ghcr.io docker.io library latest localhost " +
	"host name token user image email removed path mac " +
	"internal cmd sdk plugins capability manifest pack plugincheck pluginsdk pluginsdktest protocol " +
	"config control core fleet hostlog icmpecho plugin pluginhost pluginrt pluginsandbox registry releasebuild rollout " +
	"telegram update version web daemon broker journal errlog safego supervisor " +
	"assets channels containers correlate digest forecast heartbeat issues logwatch noise prometheus proxmox uptime " +
	"archive bufio builtin bytes compress container context crypto database debug embed encoding errors expvar flag " +
	"hash html image index iter maps math mime path plugin reflect regexp runtime slices sort strconv strings structs " +
	"sync syscall testing text time unicode unique unsafe http json exec signal filepath atomic netip x509 rand " +
	"main root admin home")

var never = wordSet("trinetra infodivelabs ghcr.io")

var tagKeys = wordSet("plugin version go sdk state tcp udp unix http https status code exit line port step attempt retry time v api")

var fieldKeys = wordSet("kind verb exit_code signal elapsed_ms timeout_ms restarts plugin_version call")

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

type rule struct {
	re *regexp.Regexp
	fn func(s string, m []int) (string, bool)
}

var prefilter = map[*regexp.Regexp]func(string) bool{
	pemRe:       has("-----BEGIN"),
	webhookRe:   hasFold("discord", "hooks.slack.com"),
	tokenRe:     has("gh", "xox", "AKIA", "eyJ", "glpat-", "_live_", "_test_", "ASIA", ":"),
	flagRe:      has("--"),
	gitSSHRe:    hasFold("git@github.com:"),
	hostOpRe:    hasFold("lookup", "connect to host", "dial "),
	ipPrefixRe:  has("[ip]/"),
	authzRe:     hasFold("authorization"),
	authRe:      hasFold("bearer", "basic"),
	headerRe:    hasFold("x-", "cookie"),
	secretKVRe:  hasFold("pass", "secret", "token", "key", "credential", "session", "cookie", "pwd", "auth"),
	queryRe:     has("="),
	userinfoRe:  has("@"),
	urlRe:       has("://"),
	emailRe:     has("@"),
	ip6BrRe:     has("["),
	ip6Re:       has(":"),
	ip4BrRe:     has("["),
	ip4Re:       has("."),
	homeRe:      hasFold("/home/", "/users/"),
	rootRe:      has("/root"),
	winHomeRe:   has(":\\"),
	uidRe:       has("id="),
	sudoRe:      has("sudo: "),
	userKVRe:    hasFold("user", "logname"),
	userQuoteRe: hasFold("user", "logname"),
	userProseRe: hasFold("password for", "for user", "~", "/var/mail/"),
	kwImageRe:   has("/"),
	imageRe:     has("/", ":", "@"),
	hostKVRe:    hostKeys,
	hostQuoteRe: hostKeys,
	fqdnRe:      has("."),
}

var hostKeys = hasFold("host", "node", "server", "peer", "remote", "addr", "container", "image", "project", "unit", "target", "instance")

func has(subs ...string) func(string) bool {
	return func(s string) bool {
		for _, x := range subs {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
}

func hasFold(subs ...string) func(string) bool {
	f := has(subs...)
	return func(s string) bool { return f(strings.ToLower(s)) }
}

func (r *redactor) findAll(re *regexp.Regexp, s string) [][]int {
	if pre := prefilter[re]; pre != nil && !pre(s) {
		return nil
	}
	if re == r.known && !r.anyWord(s) {
		return nil
	}
	return re.FindAllStringSubmatchIndex(s, -1)
}

type redactor struct {
	place map[string]string
	exact map[string]bool
	words []string
	known *regexp.Regexp
}

func newRedactor(hosts, names []string, inputs ...string) *redactor {
	b := &builder{r: &redactor{place: map[string]string{}, exact: map[string]bool{}}}
	for _, h := range hosts {
		b.host(h)
	}
	for _, n := range names {
		b.name(n)
	}
	users := 0
	for _, in := range inputs {
		for _, u := range harvestUsers(normalize(in)) {
			if users < maxUsers && len(u) >= 2 && b.add(u, "[user]", false) {
				users++
			}
		}
	}
	r := b.r
	for k := range r.place {
		r.words = append(r.words, k)
	}
	sort.Slice(r.words, func(i, j int) bool {
		if len(r.words[i]) != len(r.words[j]) {
			return len(r.words[i]) > len(r.words[j])
		}
		return r.words[i] < r.words[j]
	})
	if len(r.words) > 0 {
		q := make([]string, len(r.words))
		for i, w := range r.words {
			q[i] = regexp.QuoteMeta(w)
		}
		r.known = regexp.MustCompile(`(?i)[\p{L}\p{N}_.-]*(?:` + strings.Join(q, "|") + `)[\p{L}\p{N}_.-]*`)
	}
	return r
}

type builder struct {
	r            *redactor
	nHost, nName int
}

func nameKey(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

func (b *builder) add(k, p string, operator bool) bool {
	k = nameKey(k)
	if k == "" || never[k] || (!operator && protected[k]) || placeTokRe.MatchString(k) || strings.ContainsAny(k, "[]~ \t") {
		return false
	}
	b.r.exact[k] = true
	if b.r.place[k] != "" {
		return false
	}
	b.r.place[k] = p
	return true
}

func (b *builder) host(h string) {
	k := nameKey(h)
	if k == "" || never[k] || b.r.place[k] != "" {
		b.r.exact[k] = k != "" && !never[k]
		return
	}
	first, _, dotted := strings.Cut(k, ".")
	p := ""
	if dotted && strings.HasPrefix(b.r.place[first], "host-") {
		p = b.r.place[first]
	}
	for w, q := range b.r.place {
		if f, _, ok := strings.Cut(w, "."); p == "" && ok && f == k && strings.HasPrefix(q, "host-") {
			p = q
		}
	}
	if p == "" {
		b.nHost++
		p = "host-" + strconv.Itoa(b.nHost)
	}
	b.add(k, p, true)
	if dotted && strings.IndexFunc(first, unicode.IsLetter) >= 0 {
		b.add(first, p, true)
	}
}

func (b *builder) name(n string) {
	k := nameKey(n)
	if k == "" || never[k] || b.r.place[k] != "" {
		b.r.exact[k] = k != "" && !never[k]
		return
	}
	if strings.HasPrefix(k, "ghcr.io/infodivelabs/") {
		return
	}
	b.nName++
	p := "name-" + strconv.Itoa(b.nName)
	b.add(k, p, true)
	for _, suf := range []string{".service", ".timer", ".mount", ".socket", ".path", ".target", ".slice", ".scope"} {
		if base, ok := strings.CutSuffix(k, suf); ok {
			b.add(base, p, true)
		}
	}
	if !strings.ContainsAny(k, "/:@") {
		return
	}
	ref, _, _ := strings.Cut(k, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	parts := strings.Split(ref, "/")
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		reg, _, _ := strings.Cut(parts[0], ":")
		b.add(reg, p, false)
		if first, _, ok := strings.Cut(reg, "."); ok {
			b.add(first, p, false)
		}
		parts = parts[1:]
	}
	b.add(strings.Join(parts, "/"), p, false)
	for _, c := range parts {
		b.add(c, p, false)
	}
}

func harvestUsers(s string) []string {
	var out []string
	for _, re := range []*regexp.Regexp{homeRe, winHomeRe, userKVRe, userQuoteRe, sudoRe, uidRe, userProseRe} {
		for _, ix := range (&redactor{}).findAll(re, s) {
			m := make([]string, len(ix)/2)
			for g := range m {
				m[g] = group(s, ix, g)
			}
			switch re {
			case homeRe, userKVRe, userQuoteRe:
				out = append(out, m[3])
			case uidRe:
				if m[1] == "uid" || m[1] == "euid" {
					out = append(out, m[3])
				}
			case userProseRe:
				out = append(out, m[1]+m[2])
			default:
				out = append(out, m[1])
			}
		}
	}
	return out
}

func (r *redactor) passes() [][]rule {
	return [][]rule{tokenRules, urlRules, emailRules, macRules, ipRules, userRules, r.imageRules(), r.nameRules(), fqdnRules}
}

func (r *redactor) text(s string) string {
	s = normalize(s)
	for _, pass := range r.passes() {
		for _, ru := range pass {
			s = r.replace(s, ru)
		}
	}
	return r.sweep(s)
}

func (r *redactor) stack(s string) string {
	s = strings.ToValidUTF8(s, "�")
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	var out []string
	for i := 0; i+1 < len(lines); i++ {
		fn, created, ok := frameFunc(lines[i])
		if !ok || !frameFuncRe.MatchString(fn) {
			continue
		}
		path, ok := framePath(fn, lines[i+1])
		if !ok || r.unsafeFrame(fn, path) {
			continue
		}
		if created {
			out = append(out, "created by "+fn)
		} else {
			out = append(out, fn+"(...)")
		}
		out = append(out, "\t"+path)
		i++
	}
	if len(out) == 0 {
		return noFrames
	}
	return strings.Join(out, "\n")
}

func (r *redactor) unsafeFrame(fn, path string) bool {
	last := fn[strings.LastIndex(fn, "/")+1:]
	base := path[strings.LastIndex(path, "/")+1:]
	s := last + " " + base
	for _, pass := range [][]rule{tokenRules, emailRules, macRules, ipRules} {
		for _, ru := range pass {
			if r.replace(s, ru) != s {
				return true
			}
		}
	}
	if r.known != nil {
		for _, tok := range r.known.FindAllString(s, -1) {
			if r.findIn(strings.Trim(tok, "._-"), true) != "" {
				return true
			}
		}
	}
	return false
}

func (r *redactor) field(key, value string) string {
	if !fieldKeys[key] || !fieldValueRe.MatchString(value) {
		return removedValue
	}
	if key == "call" && methodRe.MatchString(value) {
		return value
	}
	if r.exact[nameKey(value)] || r.text(value) != value {
		return removedValue
	}
	return value
}

func frameFunc(line string) (string, bool, bool) {
	if line == "" || line[0] == '\t' || line[0] == ' ' {
		return "", false, false
	}
	if rest, ok := strings.CutPrefix(line, "created by "); ok {
		fn, _, _ := strings.Cut(rest, " in goroutine ")
		return fn, true, fn != ""
	}
	if !strings.HasSuffix(line, ")") {
		return "", false, false
	}
	depth := 0
	for i := len(line) - 1; i >= 0; i-- {
		switch line[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return line[:i], false, i > 0
			}
		}
	}
	return "", false, false
}

func framePath(fn, line string) (string, bool) {
	m := frameFileRe.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	rest := strings.TrimPrefix(fn, "github.com/InfoDiveLabs/trinetra-plugins/")
	if rest == fn {
		rest = strings.TrimPrefix(fn, "github.com/InfoDiveLabs/trinetra/")
	}
	if i := strings.IndexAny(rest, "(["); i >= 0 {
		rest = rest[:i]
	}
	slash := strings.LastIndex(rest, "/")
	dot := strings.Index(rest[slash+1:], ".")
	if dot < 0 {
		return "", false
	}
	pkg := rest[:slash+1+dot]
	if !framePkgRe.MatchString(pkg) {
		return "", false
	}
	return pkg + "/" + m[1] + ":" + m[2], true
}

func normalize(s string) string {
	s = foldRunes(strings.ToValidUTF8(s, "�"))
	for range maxDecode {
		t := uEscRe.ReplaceAllStringFunc(s, func(m string) string {
			n, _ := strconv.ParseUint(m[2:], 16, 32)
			if !utf8.ValidRune(rune(n)) {
				return m
			}
			return string(rune(n))
		})
		t = jsonEscRe.ReplaceAllStringFunc(t, func(m string) string { return m[1:] })
		if strings.Contains(t, "&") {
			t = html.UnescapeString(t)
		}
		t = pctRe.ReplaceAllStringFunc(t, func(m string) string {
			b := make([]byte, 0, len(m)/3)
			for i := 0; i+2 < len(m); i += 3 {
				n, _ := strconv.ParseUint(m[i+1:i+3], 16, 8)
				b = append(b, byte(n))
			}
			if !utf8.Valid(b) {
				return m
			}
			return string(b)
		})
		t = foldRunes(strings.ToValidUTF8(t, "�"))
		if t == s {
			break
		}
		s = t
	}
	return s
}

func foldRunes(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c >= 0xFF01 && c <= 0xFF5E:
			return c - 0xFEE0
		case c == 0x3002 || c == 0xFF61:
			return '.'
		case c >= 0x2010 && c <= 0x2015 || c == 0x2212 || c == 0xFE58 || c == 0xFE63:
			return '-'
		case c == 0x2028 || c == 0x2029:
			return '\n'
		case c == '\t' || c == '\n' || c == '\r':
			return c
		case unicode.Is(unicode.Cf, c) || unicode.IsControl(c):
			return -1
		case unicode.IsSpace(c):
			return ' '
		}
		return c
	}, s)
}

func (r *redactor) anyWord(s string) bool {
	low := strings.ToLower(s)
	for _, w := range r.words {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

func (r *redactor) replace(s string, ru rule) string {
	if ru.re == nil {
		return s
	}
	ms := r.findAll(ru.re, s)
	if ms == nil {
		return s
	}
	var b strings.Builder
	last, changed := 0, false
	for _, m := range ms {
		rep, ok := ru.fn(s, m)
		if !ok {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(rep)
		last, changed = m[1], true
	}
	if !changed {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func (r *redactor) sweep(s string) string {
	breaks := breakRe.FindAllStringIndex(s, -1)
	if breaks == nil {
		return s
	}
	var j strings.Builder
	pos := make([]int, 0, len(s))
	last := 0
	for _, br := range append(breaks, []int{len(s), len(s)}) {
		j.WriteString(s[last:br[0]])
		for i := last; i < br[0]; i++ {
			pos = append(pos, i)
		}
		last = br[1]
	}
	joined := j.String()
	type edit struct {
		a, b int
		rep  string
	}
	var edits []edit
	var rules []rule
	for _, pass := range [][]rule{tokenRules, emailRules, macRules, ipRules, userRules, r.nameRules()[:1]} {
		rules = append(rules, pass...)
	}
	for _, ru := range rules {
		if ru.re == nil {
			continue
		}
		generic := ru.re == hexRe || ru.re == b64Re
		for _, m := range r.findAll(ru.re, joined) {
			a, b := m[0], m[1]-1
			if pos[b]-pos[a] == b-a || (generic && shortWrap(pos, a, b)) {
				continue
			}
			if rep, ok := ru.fn(joined, m); ok {
				edits = append(edits, edit{pos[a], pos[b] + 1, rep})
			}
		}
	}
	if len(edits) == 0 {
		return s
	}
	sort.Slice(edits, func(i, k int) bool { return edits[i].a < edits[k].a })
	var out strings.Builder
	last = 0
	for _, e := range edits {
		if e.a < last {
			continue
		}
		out.WriteString(s[last:e.a])
		out.WriteString(e.rep)
		last = e.b
	}
	out.WriteString(s[last:])
	return out.String()
}

func shortWrap(pos []int, a, b int) bool {
	start := a
	for i := a + 1; i <= b+1; i++ {
		if i == b+1 || pos[i]-pos[i-1] != 1 {
			if i-start < minWrapPart {
				return true
			}
			start = i
		}
	}
	return false
}

func fixed(rep string) func(string, []int) (string, bool) {
	return func(string, []int) (string, bool) { return rep, true }
}

func group(s string, m []int, g int) string {
	if m[2*g] < 0 {
		return ""
	}
	return s[m[2*g]:m[2*g+1]]
}

func runeBefore(s string, i int) rune {
	if i <= 0 {
		return ' '
	}
	c, _ := utf8.DecodeLastRuneInString(s[:i])
	return c
}

func runeAfter(s string, i int) rune {
	if i >= len(s) {
		return ' '
	}
	c, _ := utf8.DecodeRuneInString(s[i:])
	return c
}

func isWord(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || c == '-'
}

func isAlnumRune(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_'
}

func keepValue(s string, m []int, g int, prefix string) (string, bool) {
	v := group(s, m, g)
	if v == "" || strings.Trim(v, `"'`) == "[token]" {
		return "", false
	}
	q := ""
	if v[0] == '"' || v[0] == '\'' {
		q = v[:1]
	}
	return prefix + q + "[token]" + q, true
}

var tokenRules = []rule{
	{pemRe, fixed("[token]")},
	{webhookRe, func(s string, m []int) (string, bool) { return group(s, m, 1) + "[token]", true }},
	{tokenRe, fixed("[token]")},
	{authzRe, func(s string, m []int) (string, bool) {
		return keepValue(s, m, 4, group(s, m, 1)+group(s, m, 2)+group(s, m, 3))
	}},
	{authRe, func(s string, m []int) (string, bool) {
		v := group(s, m, 3)
		if len(v) < 8 || (strings.EqualFold(group(s, m, 1), "basic") && !mixedCase(v)) {
			return "", false
		}
		return group(s, m, 1) + group(s, m, 2) + "[token]", true
	}},
	{headerRe, func(s string, m []int) (string, bool) {
		return group(s, m, 1) + group(s, m, 2) + "[token]", group(s, m, 3) != "[token]"
	}},
	{secretKVRe, func(s string, m []int) (string, bool) {
		return keepValue(s, m, 3, group(s, m, 1)+group(s, m, 2))
	}},
	{queryRe, func(s string, m []int) (string, bool) { return keepValue(s, m, 2, group(s, m, 1)) }},
	{flagRe, func(s string, m []int) (string, bool) { return keepValue(s, m, 2, group(s, m, 1)) }},
	{gitSSHRe, func(s string, m []int) (string, bool) {
		p := strings.ToLower(group(s, m, 1))
		return "git@github.com:[path]", p != "[path]" && (!strings.HasPrefix(p, "infodivelabs/") || strings.Contains(p, ".."))
	}},
	{userinfoRe, func(s string, m []int) (string, bool) {
		return "[user]:[token]@", !strings.EqualFold(s[m[1]:min(len(s), m[1]+7)], "sha256:")
	}},
	{hexRe, fixed("[token]")},
	{b64Re, func(s string, m []int) (string, bool) { return keyRun(s[m[0]:m[1]]) }},
}

func mixedCase(v string) bool {
	var upper, lower, other int
	for i, c := range v {
		switch {
		case c >= 'A' && c <= 'Z':
			if i > 0 {
				upper++
			}
		case c >= 'a' && c <= 'z':
			lower++
		default:
			other++
		}
	}
	return other > 0 || (upper > 0 && lower > 0)
}

func keyRun(v string) (string, bool) {
	if !strings.Contains(v, "/") {
		return "[token]", looksLikeKey(v, 40)
	}
	segs := strings.Split(v, "/")
	changed := false
	for i, seg := range segs {
		if looksLikeKey(seg, 16) || caseNoise(seg) {
			segs[i], changed = "[token]", true
		}
	}
	return strings.Join(segs, "/"), changed
}

func looksLikeKey(v string, min int) bool {
	v = strings.TrimRight(v, "=")
	return len(v) >= min && strings.ContainsAny(v, "0123456789") && strings.IndexFunc(v, unicode.IsLetter) >= 0
}

func caseNoise(v string) bool {
	if len(v) < 12 {
		return false
	}
	var upper, lower int
	for i, c := range v {
		switch {
		case c >= 'A' && c <= 'Z' && i > 0:
			upper++
		case c >= 'a' && c <= 'z':
			lower++
		}
	}
	return upper >= 4 && lower >= 3
}

var urlRules = []rule{{urlRe, func(s string, m []int) (string, bool) {
	scheme, auth, path := group(s, m, 1), group(s, m, 2), group(s, m, 3)
	tail := ""
	for path != "" && strings.ContainsRune(".,;:)", rune(path[len(path)-1])) {
		tail = path[len(path)-1:] + tail
		path = path[:len(path)-1]
	}
	low := strings.ToLower(auth)
	if auth == "" || strings.HasPrefix(auth, "~") {
		return "", false
	}
	rp := ""
	if path != "" {
		rp = "/[path]"
	}
	if low == "github.com" {
		if path == "" || path == "/[path]" {
			return "", false
		}
		p, q, hasQ := strings.Cut(path, "?")
		lp := strings.ToLower(p)
		if (lp != "/infodivelabs" && !strings.HasPrefix(lp, "/infodivelabs/")) || strings.Contains(p, "..") {
			return scheme + "://" + auth + rp + tail, true
		}
		if !hasQ || q == "[query]" || searchQRe.MatchString(q) {
			return "", false
		}
		return scheme + "://" + auth + p + "?[query]" + tail, true
	}
	if auth == "[host]" && (path == "" || path == "/[path]") {
		return "", false
	}
	return scheme + "://[host]" + rp + tail, true
}}}

var emailRules = []rule{{emailRe, func(s string, m []int) (string, bool) {
	local, domain, _ := strings.Cut(s[m[0]:m[1]], "@")
	if local == "git" && strings.EqualFold(domain, "github.com") && strings.HasPrefix(s[m[1]:], ":") {
		return "", false
	}
	first, _, _ := strings.Cut(strings.ToLower(domain), ".")
	if strings.HasPrefix(first, "sha") && len(first) > 3 && strings.Trim(first[3:], "0123456789") == "" {
		return "", false
	}
	if versionRe.MatchString(strings.ToLower(domain)) {
		return "", false
	}
	return "[email]", true
}}}

var macRules = []rule{{macRe, fixed("[mac]")}}

var ipRules = []rule{
	{ip6BrRe, func(s string, m []int) (string, bool) { return "[ip]", isIPv6(group(s, m, 1)) }},
	{ip6Re, func(s string, m []int) (string, bool) {
		if isAlnumRune(runeBefore(s, m[0])) {
			return "", false
		}
		core, zone := group(s, m, 1), group(s, m, 2)
		if isIPv6(core) {
			if isAlnumRune(runeAfter(s, m[1])) {
				return "", false
			}
			return "[ip]", true
		}
		for cut := strings.LastIndex(core, ":"); cut > 0; cut = strings.LastIndex(core[:cut], ":") {
			if isIPv6(core[:cut]) {
				return "[ip]" + core[cut:] + zone, true
			}
		}
		return "", false
	}},
	{ip4BrRe, fixed("[ip]")},
	{ip4Re, func(s string, m []int) (string, bool) {
		p, n := runeBefore(s, m[0]), runeAfter(s, m[1])
		return "[ip]", !unicode.IsDigit(p) && !unicode.IsDigit(n)
	}},
	{ipPrefixRe, func(s string, m []int) (string, bool) { return "[ip]", runeAfter(s, m[1]) != '.' }},
}

func isIPv6(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is6()
}

var userRules = []rule{
	{homeRe, func(s string, m []int) (string, bool) { return group(s, m, 1) + "~" + group(s, m, 4), true }},
	{rootRe, func(s string, m []int) (string, bool) { return group(s, m, 1) + "~" + group(s, m, 2), true }},
	{winHomeRe, func(s string, m []int) (string, bool) { return "~" + group(s, m, 2), true }},
	{uidRe, func(s string, m []int) (string, bool) {
		return group(s, m, 1) + "=" + group(s, m, 2) + "([user])", group(s, m, 3) != "[user]"
	}},
	{sudoRe, func(s string, m []int) (string, bool) { return "sudo: [user] :", group(s, m, 1) != "[user]" }},
	{userKVRe, func(s string, m []int) (string, bool) { return group(s, m, 1) + group(s, m, 2) + "[user]", true }},
	{userQuoteRe, func(s string, m []int) (string, bool) {
		v := group(s, m, 3)
		return group(s, m, 1) + group(s, m, 2) + "[user]\"", v != "" && v != "[user]"
	}},
}

func protectedRef(ref string) bool {
	ref = strings.ToLower(ref)
	for _, p := range []string{"ghcr.io/infodivelabs/", "github.com/infodivelabs/", "internal/", "sdk/", "cmd/", "plugins/"} {
		if strings.HasPrefix(ref, p) {
			return true
		}
	}
	return false
}

func (r *redactor) imageRules() []rule {
	return []rule{
		{kwImageRe, func(s string, m []int) (string, bool) {
			ref := group(s, m, 3)
			if protectedRef(ref) || fileRef(ref) {
				return "", false
			}
			return group(s, m, 1) + group(s, m, 2) + "[image]", true
		}},
		{imageRe, func(s string, m []int) (string, bool) {
			p := runeBefore(s, m[0])
			if isWord(p) || strings.ContainsRune("./:@~[", p) || protectedRef(s[m[0]:m[1]]) {
				return "", false
			}
			reg, path, tag, digest := group(s, m, 1), group(s, m, 2), group(s, m, 3), group(s, m, 4)
			lp := strings.ToLower(path)
			switch {
			case digest != "":
				return "[image]", true
			case tag != "" && fileRef(path+tag):
				return "", false
			case reg != "":
				return "[image]", true
			case strings.Contains(path, "/"):
				return "[image]", tag != ""
			case tag == "" || r.place[lp] != "" || placeTokRe.MatchString(lp) || tagKeys[lp] || strings.HasPrefix(lp, "trinetra") || !unicode.IsLetter(rune(lp[0])):
				return "", false
			}
			t := strings.ToLower(tag[1:])
			if t == "latest" {
				return "[image]", true
			}
			numeric := strings.Trim(t, "0123456789") == ""
			return "[image]", t[0] >= '0' && t[0] <= '9' && (!numeric || strings.ContainsAny(path, "-."))
		}},
	}
}

func fileRef(ref string) bool {
	ref, tag, _ := strings.Cut(ref, ":")
	if tag != "" && strings.Trim(tag, "0123456789") != "" {
		return false
	}
	last := ref[strings.LastIndex(ref, "/")+1:]
	i := strings.LastIndex(last, ".")
	return i >= 0 && fileExt[strings.ToLower(last[i+1:])]
}

func (r *redactor) nameRules() []rule {
	known := rule{r.known, func(s string, m []int) (string, bool) {
		tok := s[m[0]:m[1]]
		trimmed := strings.TrimLeft(tok, "._-")
		lead := tok[:len(tok)-len(trimmed)]
		core := strings.TrimRight(trimmed, "._-")
		trail := trimmed[len(core):]
		if core == "" || placeTokRe.MatchString(core) || (runeBefore(s, m[0]) == '[' && runeAfter(s, m[1]) == ']') {
			return "", false
		}
		if r.insideProtectedRef(s, m[0]) {
			return "", false
		}
		p := r.findIn(core, false)
		if p == "" {
			return "", false
		}
		return lead + p + trail, true
	}}
	kv := func(rep string) func(string, []int) (string, bool) {
		return func(s string, m []int) (string, bool) {
			v := group(s, m, 3)
			if v == "" || placeholdRe.MatchString(v) || strings.HasPrefix(v, "~") || plainValRe.MatchString(v) || protectedRef(v) {
				return "", false
			}
			if strings.ContainsAny(group(s, m, 2), " \t") && !strings.ContainsAny(v, "0123456789.-_") {
				return "", false
			}
			return group(s, m, 1) + group(s, m, 2) + rep + s[m[7]:m[1]], true
		}
	}
	host, name := kv("[host]"), kv("[name]")
	kind := func(s string, m []int) (string, bool) {
		k := strings.ToLower(group(s, m, 1))
		for _, w := range []string{"container", "image", "project", "unit", "target"} {
			if strings.HasPrefix(k, w) {
				return name(s, m)
			}
		}
		return host(s, m)
	}
	op := func(s string, m []int) (string, bool) {
		v := group(s, m, 3)
		core := strings.TrimRight(v, ".")
		if core == "" || placeTokRe.MatchString(core) || never[strings.ToLower(core)] {
			return "", false
		}
		after := strings.ToLower(s[m[1]:min(len(s), m[1]+6)])
		port := len(after) > 1 && after[0] == ':' && after[1] >= '0' && after[1] <= '9'
		if !strings.Contains(core, ".") && !port && !strings.HasPrefix(after, " on ") && !strings.HasPrefix(after, " port ") {
			return "", false
		}
		return group(s, m, 1) + group(s, m, 2) + "[host]" + v[len(core):], true
	}
	return []rule{known, {hostKVRe, kind}, {hostQuoteRe, kind}, {hostOpRe, op}}
}

func (r *redactor) insideProtectedRef(s string, at int) bool {
	start := max(0, at-256)
	i := strings.LastIndexAny(s[start:at], " \t\n\"'(<=,")
	word := strings.ToLower(s[start+i+1 : at])
	return strings.Contains(word, "github.com/infodivelabs/") || strings.Contains(word, "ghcr.io/infodivelabs/")
}

func (r *redactor) findIn(tok string, stack bool) string {
	low := strings.ToLower(tok)
	for _, w := range r.words {
		if stack && protected[w] {
			continue
		}
		for off := 0; off < len(low); {
			i := strings.Index(low[off:], w)
			if i < 0 {
				break
			}
			a, b := off+i, off+i+len(w)
			off = a + 1
			if a > 0 && !strings.ContainsRune("._-", rune(low[a-1])) {
				continue
			}
			if b < len(low) {
				c := rune(low[b])
				loose := len(w) >= minLooseWord && !(w[len(w)-1] >= '0' && w[len(w)-1] <= '9')
				if !strings.ContainsRune("._-", c) && !(c >= '0' && c <= '9' && loose) {
					continue
				}
			}
			return r.place[w]
		}
	}
	return ""
}

var fqdnRules = []rule{{fqdnRe, func(s string, m []int) (string, bool) {
	if isWord(runeAfter(s, m[1])) {
		return "", false
	}
	name := s[m[0]:m[1]]
	low := strings.ToLower(name)
	if low == "ghcr.io" && strings.HasPrefix(strings.ToLower(s[m[1]:min(len(s), m[1]+14)]), "/infodivelabs/") {
		return "", false
	}
	keep := ""
	for {
		i := strings.LastIndex(low, ".")
		if i < 0 {
			return "", false
		}
		tld := low[i+1:]
		if notTLD[tld] {
			keep = name[i:] + keep
			name, low = name[:i], low[:i]
			continue
		}
		if n := utf8.RuneCountInString(tld); n < 2 || n > 24 || strings.IndexFunc(tld, func(c rune) bool { return !unicode.IsLetter(c) }) >= 0 {
			return "", false
		}
		break
	}
	if low == "github.com" || vocabulary[low] || strings.HasPrefix(low, "trinetra") || goIdentRe.MatchString(name) || methodRe.MatchString(name) {
		return "", false
	}
	return "[host]" + keep, true
}}}
