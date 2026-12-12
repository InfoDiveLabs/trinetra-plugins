package main

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	maxURL = 8000

	draftNotice   = "Redacted by the Trinetra issues plugin. Check before submitting."
	cutMark       = "(truncated)"
	maxTitleRunes = 80
	cutTitleRunes = 40
	maxListRunes  = 200
	minListRunes  = 40
)

var (
	errIDRe = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

func shortHex(s string) string {
	var b strings.Builder
	last, run := 0, 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && isHexByte(s[i]) {
			run++
			continue
		}
		if run >= 32 {
			if b.Len() == 0 {
				b.Grow(len(s))
			}
			b.WriteString(s[last : i-run+12])
			b.WriteString("…")
			last = i
		}
		run = 0
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func isHexByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func shortDetail(d protocol.ErrorDetail) protocol.ErrorDetail {
	d.Message, d.Stack, d.Component = shortHex(d.Message), shortHex(d.Stack), shortHex(d.Component)
	d.Hosts = slices.Clone(d.Hosts)
	for i := range d.Hosts {
		d.Hosts[i] = shortHex(d.Hosts[i])
	}
	d.Occurrences = slices.Clone(d.Occurrences)
	for i := range d.Occurrences {
		d.Occurrences[i].Host = shortHex(d.Occurrences[i].Host)
	}
	return d
}

type kv struct{ k, v string }

type draft struct {
	repo      string
	labels    []string
	title     string
	head      []string
	list      []string
	listCap   int
	msg       string
	msgCut    bool
	hasStack  bool
	stack     []string
	stackCut  bool
	fields    []kv
	fieldsCut bool
}

func issueURL(repo, title, body string, labels []string) string {
	if !repoShape(repo) || isInfoDiveRepo(repo) && repo != trinetraRepo {
		return ""
	}
	q := url.Values{"title": {title}, "body": {body}}
	if len(labels) > 0 {
		q.Set("labels", strings.Join(labels, ","))
	}
	u := url.URL{Scheme: "https", Host: "github.com", Path: "/" + repo + "/issues/new", RawQuery: strings.ReplaceAll(q.Encode(), "+", "%20")}
	return u.String()
}

func searchURL(errID string) string {
	if !errIDRe.MatchString(errID) {
		return ""
	}
	u := url.URL{Scheme: "https", Host: "github.com", Path: "/" + trinetraRepo + "/issues", RawQuery: url.Values{"q": {errID}}.Encode()}
	return u.String()
}

func trinetraDraft(d protocol.ErrorDetail, env protocol.ErrorEnv, node string, labels []string) string {
	newest := newestOccurrence(d)
	h, n := knownNames(d, newest, node)
	inputs := []string{d.Stack, d.Message, d.Component, d.ErrID, d.PluginVersion, env.Version, env.OS + "/" + env.Arch, env.Isolation}
	for k, v := range newest.Fields {
		inputs = append(inputs, k, v)
	}
	r := newRedactor(h, n, append(inputs, labels...)...)
	dr := &draft{repo: trinetraRepo, hasStack: d.Stack != ""}
	if dr.hasStack {
		dr.stack = strings.Split(r.stack(d.Stack), "\n")
	}
	dr.msg = r.text(d.Message)
	comp := r.text(d.Component)
	dr.title = errorTitle(comp, dr.msg)
	dr.head = []string{draftNotice, searchLine(d, newest)}
	dr.list = errorList(d, env, comp, r.text)
	for _, k := range sortedKeys(newest.Fields) {
		dr.fields = append(dr.fields, kv{fieldKey(r, k), r.field(k, newest.Fields[k])})
	}
	for _, l := range labels {
		if r.text(l) == l {
			dr.labels = append(dr.labels, l)
		}
	}
	return dr.fit()
}

func ownErrorDraft(repo string, d protocol.ErrorDetail, env protocol.ErrorEnv, node string, labels []string) string {
	if isTrinetraRepo(repo) {
		return trinetraDraft(d, env, node, labels)
	}
	if !validRepo(repo) {
		return ""
	}
	d = shortDetail(d)
	newest := newestOccurrence(d)
	dr := &draft{repo: repo, labels: labels, msg: d.Message, hasStack: d.Stack != ""}
	if dr.hasStack {
		dr.stack = strings.Split(strings.TrimRight(d.Stack, "\n"), "\n")
	}
	dr.title = errorTitle(d.Component, d.Message)
	dr.head = []string{searchLine(d, newest)}
	dr.list = errorList(d, env, d.Component, shortHex)
	var hosts []string
	for _, h := range append(slices.Clone(d.Hosts), occurrenceHosts(d)...) {
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) > 0 {
		dr.list = append(dr.list, "host: "+strings.Join(hosts, ", "))
	}
	for _, k := range sortedKeys(newest.Fields) {
		dr.fields = append(dr.fields, kv{shortHex(k), shortHex(newest.Fields[k])})
	}
	return dr.fit()
}

func alertDraft(repo string, a protocol.AlertRecord, node string, labels []string) string {
	if !validRepo(repo) {
		return ""
	}
	a.Key, a.Title, a.Kind, a.Source, a.Severity, node = shortHex(a.Key), shortHex(a.Title), shortHex(a.Kind), shortHex(a.Source), shortHex(a.Severity), shortHex(node)
	t := a.Title
	if t == "" {
		t = a.Key
	}
	title := cutRunes(oneLine("[alert] "+t), maxTitleRunes)
	acked := "no"
	if a.Acked {
		acked = "yes"
	}
	delivered := "none"
	if len(a.DeliveredTo) > 0 {
		delivered = strings.Join(a.DeliveredTo, ", ")
	}
	list := []string{"alert: " + a.Key, "severity: " + a.Severity, "kind: " + a.Kind, "source: " + a.Source,
		"time: " + rfc3339(a.Time), "acknowledged: " + acked, "delivered to: " + delivered, "host: " + node}
	for _, limit := range []int{maxListRunes, minListRunes} {
		var b strings.Builder
		for _, l := range list {
			b.WriteString("- " + listValue(l, limit) + "\n")
		}
		if u := issueURL(repo, title, b.String(), labels); len(u) < maxURL {
			return u
		}
	}
	return ""
}

func knownNames(d protocol.ErrorDetail, newest protocol.ErrorOccurrence, node string) (hosts, names []string) {
	addHost := func(h string) {
		h = strings.TrimSpace(h)
		if h == "" {
			return
		}
		hosts = append(hosts, h)
		if short, _, ok := strings.Cut(h, "."); ok && short != "" {
			hosts = append(hosts, short)
		}
	}
	for _, h := range append(slices.Clone(d.Hosts), node, newest.Fields["node_id"]) {
		addHost(h)
	}
	for _, o := range d.Occurrences {
		addHost(o.Host)
	}
	for _, k := range []string{"target", "container", "project", "unit"} {
		if v := strings.TrimSpace(newest.Fields[k]); v != "" {
			names = append(names, v)
		}
	}
	for _, suf := range []string{".service", ".timer", ".mount", ".socket"} {
		if u, ok := strings.CutSuffix(strings.TrimSpace(newest.Fields["unit"]), suf); ok && u != "" {
			names = append(names, u)
		}
	}
	if img := strings.TrimSpace(newest.Fields["image"]); img != "" {
		names = append(names, imageNames(img)...)
		if reg, _, ok := strings.Cut(img, "/"); ok && strings.ContainsAny(reg, ".:") {
			addHost(strings.Split(reg, ":")[0])
		}
	}
	return hosts, names
}

func imageNames(img string) []string {
	out := []string{img}
	ref, _, _ := strings.Cut(img, "@")
	if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') {
		ref = ref[:i]
	}
	out = append(out, ref)
	parts := strings.Split(ref, "/")
	if len(parts) > 1 && strings.ContainsAny(parts[0], ".:") {
		parts = parts[1:]
	}
	if len(parts) > 1 {
		out = append(out, strings.Join(parts, "/"))
	}
	out = append(out, parts[len(parts)-1])
	return out
}

func newestOccurrence(d protocol.ErrorDetail) protocol.ErrorOccurrence {
	var n protocol.ErrorOccurrence
	for i, o := range d.Occurrences {
		if i == 0 || o.Time > n.Time {
			n = o
		}
	}
	return n
}

func occurrenceHosts(d protocol.ErrorDetail) []string {
	var hs []string
	for _, o := range d.Occurrences {
		hs = append(hs, o.Host)
	}
	return hs
}

func searchID(d protocol.ErrorDetail, newest protocol.ErrorOccurrence) string {
	if o := newest.Fields["origin_err_id"]; errIDRe.MatchString(o) {
		return o
	}
	return d.ErrID
}

func searchLine(d protocol.ErrorDetail, newest protocol.ErrorOccurrence) string {
	s := searchURL(searchID(d, newest))
	if s == "" {
		s = "https://github.com/" + trinetraRepo + "/issues"
	}
	return "Search for an existing report first: " + s
}

func errorTitle(component, msg string) string {
	first, _, _ := strings.Cut(strings.ReplaceAll(msg, "\r", "\n"), "\n")
	return oneLine("[" + component + "] " + cutRunes(strings.TrimSpace(first), maxTitleRunes))
}

func errorList(d protocol.ErrorDetail, env protocol.ErrorEnv, component string, clean func(string) string) []string {
	id := d.ErrID
	if !errIDRe.MatchString(id) {
		id = clean(id)
	}
	list := []string{"Trinetra " + clean(env.Version)}
	if env.OS != "" || env.Arch != "" {
		list = append(list, "Reported from the master ("+clean(env.OS+"/"+env.Arch)+")")
	}
	if env.Isolation != "" {
		list = append(list, "isolation: "+clean(env.Isolation))
	}
	list = append(list,
		"component: "+component,
		"err_id: "+id,
		"count: "+strconv.Itoa(d.Count),
		"first seen: "+rfc3339(d.First),
		"last seen: "+rfc3339(d.Last),
	)
	if strings.HasPrefix(d.Component, "plugin:") {
		v := d.PluginVersion
		if v == "" {
			v = newestOccurrence(d).Fields["plugin_version"]
		}
		list = append(list, "plugin: "+strings.TrimPrefix(component, "plugin:")+" "+clean(v))
	}
	return list
}

func fieldKey(r *redactor, k string) string {
	if fieldKeyRe.MatchString(k) && r.text(k) == k && r.field("kind", k) == k {
		return k
	}
	return "[key]"
}

var fieldKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func rfc3339(t int64) string {
	return time.Unix(t, 0).UTC().Format(time.RFC3339)
}

func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}

var listQuiet = strings.NewReplacer("`", "'", "@", "(at)", "<", "(")

func listValue(s string, limit int) string {
	s = listQuiet.Replace(oneLine(s))
	if utf8.RuneCountInString(s) > limit {
		return cutRunes(s, limit) + " " + cutMark
	}
	return s
}

func cutRunes(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

func fence(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "```", "'''")
}

func (d *draft) body(msg string) string {
	var b strings.Builder
	for _, p := range d.head {
		b.WriteString(p + "\n\n")
	}
	for _, l := range d.list {
		b.WriteString("- " + listValue(l, d.listCap) + "\n")
	}
	b.WriteString("\n### Message\n\n```\n" + msg + "\n```\n")
	if d.hasStack {
		b.WriteString("\n### Stack\n\n```\n")
		for _, l := range d.stack {
			b.WriteString(fence(l) + "\n")
		}
		if d.stackCut {
			b.WriteString(cutMark + "\n")
		}
		b.WriteString("```\n")
	}
	if len(d.fields) > 0 || d.fieldsCut {
		b.WriteString("\n### Fields\n\n```\n")
		for _, f := range d.fields {
			b.WriteString(fence(oneLine(f.k+": "+f.v)) + "\n")
		}
		if d.fieldsCut {
			b.WriteString(cutMark + "\n")
		}
		b.WriteString("```\n")
	}
	return b.String()
}

func (d *draft) url(msg string) string {
	return issueURL(d.repo, d.title, d.body(msg), d.labels)
}

func (d *draft) fit() string {
	d.listCap = maxListRunes
	msg := fence(d.msg)
	if u := d.url(msg); len(u) < maxURL {
		return u
	}
	if d.hasStack && len(d.stack) > 0 {
		full := d.stack
		d.stack, d.stackCut = nil, true
		base := len(d.url(msg))
		sum := make([]int, len(full)+1)
		for i, l := range full {
			sum[i+1] = sum[i] + escLen(fence(l)+"\n")
		}
		drop := smallest((len(full)+1)/2, func(n int) bool { return base+sum[max(0, len(full)-2*n)] < maxURL })
		k := max(0, len(full)-2*drop)
		if k > 0 && k < len(full) && !strings.HasPrefix(full[k-1], "\t") && strings.HasPrefix(full[k], "\t") {
			k--
		}
		d.stack = full[:k]
		if u := d.url(msg); len(u) < maxURL {
			return u
		}
	}
	if len(d.fields) > 0 {
		all := d.fields
		d.fields, d.fieldsCut = nil, true
		base := len(d.url(msg))
		size := make([]int, len(all))
		order := make([]int, len(all))
		total := 0
		for i, f := range all {
			size[i], order[i] = len(url.QueryEscape(f.v)), i
			total += escLen(fence(oneLine(f.k+": "+f.v)) + "\n")
		}
		slices.SortStableFunc(order, func(a, b int) int { return size[b] - size[a] })
		gone := make([]bool, len(all))
		for _, i := range order {
			gone[i] = true
			total -= escLen(fence(oneLine(all[i].k+": "+all[i].v)) + "\n")
			if base+total < maxURL {
				break
			}
		}
		for i, f := range all {
			if !gone[i] {
				d.fields = append(d.fields, f)
			}
		}
		if u := d.url(msg); len(u) < maxURL {
			return u
		}
	}
	if u := d.cutMessage(msg); u != "" {
		return u
	}
	d.title = cutRunes(d.title, cutTitleRunes)
	if u := d.cutMessage(msg); u != "" {
		return u
	}
	d.listCap = minListRunes
	return d.cutMessage(msg)
}

func (d *draft) cutMessage(msg string) string {
	if u := d.url(msg); len(u) < maxURL {
		return u
	}
	idx := make([]int, 0, len(msg))
	for i := range msg {
		idx = append(idx, i)
	}
	if len(idx) == 0 {
		return ""
	}
	cut := func(n int) string { return msg[:idx[n]] + " " + cutMark }
	keep := largest(len(idx)-1, func(n int) bool { return len(d.url(cut(n))) < maxURL })
	if u := d.url(cut(keep)); len(u) < maxURL {
		return u
	}
	return ""
}

func escLen(s string) int {
	return len(url.QueryEscape(s)) + 2*strings.Count(s, " ")
}

func smallest(hi int, ok func(int) bool) int {
	lo := 0
	for lo < hi {
		mid := (lo + hi) / 2
		if ok(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo
}

func largest(hi int, ok func(int) bool) int {
	lo := 0
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if ok(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}
