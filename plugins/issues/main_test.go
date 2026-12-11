package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	wantRepoMsg         = "use owner/repo, for example acme/infra"
	wantLabelsMsg       = "up to 10 labels separated by commas; letters, digits, spaces and . _ : / - only"
	wantTrinetraRepoMsg = "own_repo cannot be an InfoDiveLabs repository: Trinetra bugs always get the redacted draft"
	wantOwnRepoOff      = "Own-repository drafts are off: own_repo names an InfoDiveLabs repository, which only gets redacted drafts."
)

func TestPluginCheck(t *testing.T) { pluginsdktest.Check(t) }

func TestManifestIsValid(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "issues" || m.Name != "Issue drafts" || m.Publisher != "InfoDiveLabs" || m.Version != "0.1.0" ||
		m.HostAPI != "^1.4" || m.MinTrinetra != "0.8.0-beta.2" {
		t.Errorf("identity %s %s %s %s %s %s", m.ID, m.Name, m.Publisher, m.Version, m.HostAPI, m.MinTrinetra)
	}
	if want := []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}; !slices.Equal(m.Permissions, want) {
		t.Errorf("permissions %v", m.Permissions)
	}
	if slices.Contains(m.Permissions, manifest.PermNetOutbound) {
		t.Error("net.outbound declared")
	}
	type slot struct {
		slot  manifest.Slot
		id    string
		title string
		role  manifest.Role
	}
	var slots []slot
	for _, s := range m.Contributes.Slots {
		slots = append(slots, slot{s.Slot, s.ID, s.Title, s.MinRole})
	}
	wantSlots := []slot{
		{manifest.SlotNavPage, "issues", "Issue drafts", manifest.RoleAdmin},
		{manifest.SlotSettingsForm, "settings", "Issue drafts", manifest.RoleAdmin},
	}
	if !slices.Equal(slots, wantSlots) {
		t.Errorf("slots %+v", slots)
	}
	if len(m.Contributes.Actions) != 0 {
		t.Errorf("actions %+v", m.Contributes.Actions)
	}
}

func cfg(t *testing.T, values map[string]any) pluginsdk.Config {
	t.Helper()
	c := pluginsdk.Config{Values: map[string]json.RawMessage{}}
	for k, v := range values {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		c.Values[k] = b
	}
	return c
}

var badRepos = []string{"acme", "acme/", "/infra", "acme/infra/", "https://github.com/acme/infra", "acme/..", "acme/.",
	"ac me/infra", "acme/in fra", "-acme/infra", "acme/infra?x=1", "acme/infra#x", strings.Repeat("a", 41) + "/infra",
	"acme/../x", "acme/infra\n",
	"acme%2Finfra", "acme/infra%3Fx=1", "acme/infra%23x", "%2e%2e/infra", "acme/%2e%2e", "acme/infra%00", "acme/infra%0A",
	"\u0430cme/infra", "acme\uff0finfra", "acme\u2215infra", "acme/infra\u200b", "acme\u200e/infra", "acme/infra\u00a0",
	"evil.example/x", "github.com/acme", "@evil.example/x", "acme@evil.example/x", "acme/infra@evil.example", "acme\\infra",
	"acme/infra/../../evil", "//evil.example/x", "acme/infra;x", "acme/infra&labels=x", "acme:x/infra",
	"acme/infra.git", "acme/INFRA.GIT", "acme/.git", strings.Repeat("a", 39) + "/" + strings.Repeat("b", 101)}

var trinetraRepos = []string{"InfoDiveLabs/trinetra", "infodivelabs/TRINETRA", "InfoDiveLabs/trinetra.git", "InfoDiveLabs/trinetra/",
	"https://github.com/InfoDiveLabs/trinetra", "github.com/InfoDiveLabs/trinetra/", " InfoDiveLabs/trinetra ", "InfoDiveLabs%2Ftrinetra",
	"InfoDiveLabs/trinetra.git/", "HTTPS://GITHUB.COM/infodivelabs/trinetra.GIT", "InfoDiveLabs/%74rinetra", "InfoDiveLabs%252Ftrinetra",
	"\tgithub.com/infodivelabs/trinetra.git\n"}

var infoDiveRepos = []string{"InfoDiveLabs/trinetra-plugins", "InfoDiveLabs/.github", "infodivelabs/TRINETRAX", "INFODIVELABS/vidgen",
	"https://github.com/InfoDiveLabs/trinetra-plugins.git", " github.com/infodivelabs/x/ ", "InfoDiveLabs%2Ftrinetra-plugins", "%49nfoDiveLabs/x"}

func TestOwnRepoNeverTrinetra(t *testing.T) {
	for _, s := range trinetraRepos {
		if !isTrinetraRepo(s) {
			t.Errorf("isTrinetraRepo(%q) = false", s)
		}
		if validRepo(s) {
			t.Errorf("validRepo(%q) = true", s)
		}
		if errs := validateSettings(cfg(t, map[string]any{"own_repo": s})); errs["own_repo"] != wantTrinetraRepoMsg {
			t.Errorf("%q: %v", s, errs)
		}
		st := readSettings(cfg(t, map[string]any{"own_repo": s}))
		if st.ownRepo != "" || st.ownRepoOff != wantOwnRepoOff {
			t.Errorf("%q: settings %+v", s, st)
		}
	}
	for _, s := range infoDiveRepos {
		if isTrinetraRepo(s) || !isInfoDiveRepo(s) || validRepo(s) {
			t.Errorf("%q misjudged", s)
		}
		if errs := validateSettings(cfg(t, map[string]any{"own_repo": s})); errs["own_repo"] != wantTrinetraRepoMsg {
			t.Errorf("%q: %v", s, errs)
		}
		if st := readSettings(cfg(t, map[string]any{"own_repo": s})); st.ownRepo != "" || st.ownRepoOff != wantOwnRepoOff {
			t.Errorf("%q: settings %+v", s, st)
		}
	}
	for _, s := range []string{"acme/trinetra", "acme/InfoDiveLabs", "InfoDiveLabsx/trinetra", "xInfoDiveLabs/infra"} {
		if isInfoDiveRepo(s) || !validRepo(s) {
			t.Errorf("%q misjudged", s)
		}
	}
	if st := readSettings(cfg(t, map[string]any{"own_repo": "acme/infra"})); st.ownRepoOff != "" {
		t.Errorf("note for a good repo: %q", st.ownRepoOff)
	}
}

func TestPageSaysOwnRepoOff(t *testing.T) {
	h := pluginsdktest.New(t, pluginID, []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}, map[string]any{"own_repo": "InfoDiveLabs/trinetra"})
	h.Start(newPlugin())
	res, err := h.Render(pluginID, protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Widgets) == 0 || res.Widgets[0].Text == nil || !strings.Contains(res.Widgets[0].Text.Text, wantOwnRepoOff) {
		t.Fatalf("widgets %+v", res.Widgets)
	}
}

func TestOwnRepoValidation(t *testing.T) {
	for _, s := range []string{"acme/infra", "a/b.c", "Suraj-Tiwari/x_y", ""} {
		if !validRepo(s) && s != "" {
			t.Errorf("validRepo(%q) = false", s)
		}
		if errs := validateSettings(cfg(t, map[string]any{"own_repo": s})); len(errs) != 0 {
			t.Errorf("%q refused: %v", s, errs)
		}
	}
	for _, s := range badRepos {
		if validRepo(s) {
			t.Errorf("validRepo(%q) = true", s)
		}
		if errs := validateSettings(cfg(t, map[string]any{"own_repo": s})); errs["own_repo"] != wantRepoMsg {
			t.Errorf("%q: %v", s, errs)
		}
	}
	if !validRepo(strings.Repeat("a", 39) + "/infra") {
		t.Error("39-character owner refused")
	}
}

func TestLabelsValidation(t *testing.T) {
	if got, ok := parseLabels("bug,from-trinetra"); !ok || !slices.Equal(got, []string{"bug", "from-trinetra"}) {
		t.Errorf("got %q %v", got, ok)
	}
	if got, ok := parseLabels(" a , ,b "); !ok || !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %q %v", got, ok)
	}
	if got, ok := parseLabels("area: ui/web, v1.2_x"); !ok || !slices.Equal(got, []string{"area: ui/web", "v1.2_x"}) {
		t.Errorf("got %q %v", got, ok)
	}
	if got, ok := parseLabels(""); !ok || len(got) != 0 {
		t.Errorf("empty: %q %v", got, ok)
	}
	eleven := strings.TrimSuffix(strings.Repeat("x,", 11), ",")
	for _, s := range []string{eleven, strings.Repeat("a", 51), "bug&x=1", "bug#1", "é"} {
		if _, ok := parseLabels(s); ok {
			t.Errorf("parseLabels(%q) accepted", s)
		}
		for _, key := range []string{"labels_trinetra", "labels_own"} {
			if errs := validateSettings(cfg(t, map[string]any{key: s})); errs[key] != wantLabelsMsg {
				t.Errorf("%s=%q: %v", key, s, errs)
			}
		}
	}
	if _, ok := parseLabels(strings.TrimSuffix(strings.Repeat("x,", 10), ",")); !ok {
		t.Error("10 labels refused")
	}
	if _, ok := parseLabels(strings.Repeat("a", 50)); !ok {
		t.Error("50-byte label refused")
	}
}

func TestReadSettingsDropsInvalidRepo(t *testing.T) {
	s := readSettings(cfg(t, map[string]any{"own_repo": "https://evil.example/x", "labels_own": "bug&x=1"}))
	if s.ownRepo != "" {
		t.Errorf("ownRepo = %q", s.ownRepo)
	}
	if len(s.labelsOwn) != 0 {
		t.Errorf("labelsOwn = %q", s.labelsOwn)
	}
	s = readSettings(cfg(t, map[string]any{"own_repo": "acme/infra", "labels_own": "ops, infra"}))
	if s.ownRepo != "acme/infra" || !slices.Equal(s.labelsOwn, []string{"ops", "infra"}) {
		t.Errorf("settings %+v", s)
	}
}

func TestDefaults(t *testing.T) {
	s := readSettings(pluginsdk.Config{})
	if s.ownRepo != "" || !slices.Equal(s.labelsTrinetra, []string{"bug", "from-trinetra"}) || len(s.labelsOwn) != 0 {
		t.Errorf("settings %+v", s)
	}
}

func TestValidateThroughHost(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	h := pluginsdktest.New(t, pluginID, []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}, nil)
	h.SetManifest(m)
	h.Start(newPlugin())
	res, err := h.ValidateConfig(map[string]any{"own_repo": "acme/.."})
	if err != nil || res.Errors["own_repo"] != wantRepoMsg {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = h.ValidateConfig(map[string]any{"own_repo": "https://github.com/acme/infra"})
	if err != nil || res.Errors["own_repo"] == "" {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = h.ValidateConfig(map[string]any{"own_repo": "acme/infra"})
	if err != nil || len(res.Errors) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestStartingPage(t *testing.T) {
	h := pluginsdktest.New(t, pluginID, []manifest.Permission{manifest.PermErrorsRead, manifest.PermAlertsRead}, nil)
	h.SetJournalErrors(protocol.ErrorsResponse{Groups: []protocol.ErrorGroup{{ErrID: "0123456789ab", Component: "daemon", Count: 1}}}, nil)
	h.Start(newPlugin())
	res, err := h.Render(pluginID, protocol.SlotContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Widgets) != 1 || res.Widgets[0].Text == nil || res.Widgets[0].Text.Text != "Issue drafts is starting: 1 error groups, 0 active alerts." {
		t.Fatalf("widgets %+v", res.Widgets)
	}
}
