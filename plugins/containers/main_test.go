package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdktest"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

var granted = []manifest.Permission{manifest.PermDockerRead, manifest.PermDockerControl}

func TestPluginCheck(t *testing.T) { pluginsdktest.Check(t) }

func TestManifestIsValid(t *testing.T) {
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "containers" || m.Version != "0.2.0" || m.HostAPI != "^1.5" || m.MinTrinetra != "0.8.0-beta.3" {
		t.Errorf("identity %s %s %s %s", m.ID, m.Version, m.HostAPI, m.MinTrinetra)
	}
	confirms := map[string]string{
		"start":   "",
		"stop":    "Whatever this container serves goes down until it is started again.",
		"restart": "The container is unavailable while it restarts.",
	}
	for id, confirm := range confirms {
		d, ok := m.ActionDecl(id)
		if !ok || d.Verb != id || d.Permission != manifest.PermDockerControl || !d.Mutating || d.MinRole != manifest.RoleAdmin || d.Confirm != confirm {
			t.Errorf("action %s = %+v", id, d)
		}
	}
	type slot struct {
		slot  manifest.Slot
		id    string
		title string
		role  manifest.Role
		order int
		state []string
	}
	var slots []slot
	for _, s := range m.Contributes.Slots {
		slots = append(slots, slot{s.Slot, s.ID, s.Title, s.MinRole, s.Order, s.States})
	}
	live := []string{"running", "restarting", "paused"}
	wantSlots := []slot{
		{manifest.SlotContainerAction, "start", "Start", manifest.RoleAdmin, 10, []string{"exited", "created", "dead"}},
		{manifest.SlotContainerAction, "stop", "Stop", manifest.RoleAdmin, 20, live},
		{manifest.SlotContainerAction, "restart", "Restart", manifest.RoleAdmin, 30, live},
		{manifest.SlotContainerSection, "recent", "Recent actions", manifest.RoleViewer, 0, nil},
		{manifest.SlotSettingsForm, "settings", "Container control", manifest.RoleAdmin, 0, nil},
	}
	if !slices.EqualFunc(slots, wantSlots, func(a, b slot) bool {
		return a.slot == b.slot && a.id == b.id && a.title == b.title && a.role == b.role && a.order == b.order && slices.Equal(a.state, b.state)
	}) {
		t.Errorf("slots %+v", slots)
	}
	var schema struct {
		ConfigSchema struct {
			Properties map[string]struct {
				Type, Format, Title, Description string
				Minimum, Maximum                 *float64
				Default                          string
			}
		} `json:"config_schema"`
	}
	if err := json.Unmarshal(manifestJSON, &schema); err != nil {
		t.Fatal(err)
	}
	props := schema.ConfigSchema.Properties
	st, ok := props["stop_timeout"]
	if len(props) != 1 || !ok || st.Type != "string" || st.Format != "duration" || st.Title != "Stop timeout" ||
		st.Description != "How long Docker waits for a container to exit before killing it." ||
		st.Minimum == nil || *st.Minimum != 0 || st.Maximum == nil || *st.Maximum != 300 || st.Default != "10s" {
		t.Errorf("config %+v", props)
	}
	if !slices.Equal(m.Permissions, granted) || m.PermScopes[manifest.PermDockerControl].Unattended ||
		!slices.Equal(m.PermScopes[manifest.PermDockerControl].Verbs, all3) {
		t.Errorf("permissions %v scope %+v", m.Permissions, m.PermScopes)
	}
}

type fixture struct {
	cs    []protocol.ContainerView
	scope manifest.Scope
}

var fixtures = map[*pluginsdktest.FakeHost]fixture{}

func startHost(t *testing.T, verbs, targets []string, cs []protocol.ContainerView, cfg map[string]any) *pluginsdktest.FakeHost {
	t.Helper()
	m, err := manifest.DecodeSource(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	h := pluginsdktest.New(t, "containers", granted, cfg)
	h.SetManifest(m)
	h.SetScope(manifest.Scope{Perms: map[manifest.Permission]manifest.PermScope{
		manifest.PermDockerControl: {Verbs: verbs, Targets: targets},
	}})
	h.SetContainers(cs)
	fixtures[h] = fixture{cs: cs, scope: manifest.Scope{Perms: map[manifest.Permission]manifest.PermScope{manifest.PermDockerControl: {Verbs: verbs, Targets: targets}}}}
	h.Start(newPlugin())
	return h
}

var all3 = []string{"start", "stop", "restart"}

func drawer(t *testing.T, h *pluginsdktest.FakeHost, name string) []string {
	t.Helper()
	var got []string
	f := fixtures[h]
	for _, c := range f.cs {
		if c.Name != name {
			continue
		}
		for _, verb := range all3 {
			if allowed(f.scope, c, verb) {
				got = append(got, verb)
			}
		}
	}
	return got
}

func TestDrawerButtonsFollowStateAndScope(t *testing.T) {
	cs := []protocol.ContainerView{
		{Name: "web", State: "running"},
		{Name: "db", State: "exited"},
		{Name: "other", State: "running"},
	}
	h := startHost(t, all3, []string{"web", "db"}, cs, nil)
	if got := drawer(t, h, "web"); !slices.Equal(got, []string{"stop", "restart"}) {
		t.Errorf("running web: %v", got)
	}
	if got := drawer(t, h, "db"); !slices.Equal(got, []string{"start"}) {
		t.Errorf("stopped db: %v", got)
	}
	if got := drawer(t, h, "other"); len(got) != 0 {
		t.Errorf("ungranted other: %v", got)
	}
	if got := drawer(t, h, "missing"); len(got) != 0 {
		t.Errorf("unknown container: %v", got)
	}

	h2 := startHost(t, []string{"restart"}, []string{"all"}, cs, nil)
	if got := drawer(t, h2, "web"); !slices.Equal(got, []string{"restart"}) {
		t.Errorf("restart only: %v", got)
	}
}

func TestLabelSelectorUsesContainerLabel(t *testing.T) {
	cs := []protocol.ContainerView{
		{Name: "a", State: "running", Labels: map[string]string{"trinetra.control": "true"}},
		{Name: "b", State: "running", Labels: map[string]string{"trinetra.control": "false"}},
		{Name: "c", State: "running"},
	}
	h := startHost(t, all3, []string{"label"}, cs, nil)
	if got := drawer(t, h, "a"); !slices.Equal(got, []string{"stop", "restart"}) {
		t.Errorf("labelled a: %v", got)
	}
	if got := drawer(t, h, "b"); len(got) != 0 {
		t.Errorf("label false b: %v", got)
	}
	if got := drawer(t, h, "c"); len(got) != 0 {
		t.Errorf("unlabelled c: %v", got)
	}
}

func TestLabelIsNotAuthorization(t *testing.T) {
	cs := []protocol.ContainerView{
		{Name: "web", State: "running"},
		{Name: "tagged", State: "running", Labels: map[string]string{"trinetra.control": "true"}},
	}
	h := startHost(t, all3, []string{"web"}, cs, nil)
	if got := drawer(t, h, "tagged"); len(got) != 0 {
		t.Errorf("labelled container outside a names grant: %v", got)
	}
}

func TestPausedContainerOffersStopAndRestart(t *testing.T) {
	cs := []protocol.ContainerView{{Name: "web", State: "paused"}}
	h := startHost(t, all3, []string{"all"}, cs, nil)
	if got := drawer(t, h, "web"); !slices.Equal(got, []string{"stop", "restart"}) {
		t.Errorf("paused: %v", got)
	}
}

func TestActionForwardsTicket(t *testing.T) {
	cs := []protocol.ContainerView{{Name: "web", State: "running"}, {Name: "db", State: "exited"}}
	h := startHost(t, all3, []string{"all"}, cs, map[string]any{"stop_timeout": "45s"})
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		if r.Verb == "start" {
			return protocol.ContainerActionResponse{}, nil
		}
		return protocol.ContainerActionResponse{Job: "job-1"}, nil
	})
	res, err := h.Invoke(protocol.ActionRequest{Action: "stop", Confirmed: true, Context: protocol.SlotContext{Container: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Message != "Stopped web. The container list updates within a minute." {
		t.Errorf("stop result %+v", res)
	}
	res, err = h.Invoke(protocol.ActionRequest{Action: "start", Confirmed: true, Context: protocol.SlotContext{Container: "db"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Message != "Started db." {
		t.Errorf("start result %+v", res)
	}
	res, err = h.Invoke(protocol.ActionRequest{Action: "restart", Confirmed: true, Context: protocol.SlotContext{Container: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Message != "Restarted web. The container list updates within a minute." {
		t.Errorf("restart result %+v", res)
	}
	acts := h.ContainerActions()
	want := []protocol.ContainerActionRequest{
		{Name: "web", Verb: "stop", TimeoutS: 45, Ticket: pluginsdktest.FakeTicket},
		{Name: "db", Verb: "start", Ticket: pluginsdktest.FakeTicket},
		{Name: "web", Verb: "restart", TimeoutS: 45, Ticket: pluginsdktest.FakeTicket},
	}
	if !slices.Equal(acts, want) {
		t.Errorf("forwarded %+v, want %+v", acts, want)
	}
}

func TestActionTargetFromParams(t *testing.T) {
	cs := []protocol.ContainerView{{Name: "web", State: "running"}}
	h := startHost(t, all3, []string{"web"}, cs, nil)
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{Job: "j"}, nil
	})
	res, err := h.Invoke(protocol.ActionRequest{Action: "restart", Confirmed: true, Params: map[string]string{"target": "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("row click %+v", res)
	}
	acts := h.ContainerActions()
	if len(acts) != 1 || acts[0].Name != "web" || acts[0].Verb != "restart" || acts[0].Ticket != pluginsdktest.FakeTicket {
		t.Errorf("forwarded %+v", acts)
	}
}

func TestActionRefusalIsShown(t *testing.T) {
	cs := []protocol.ContainerView{{Name: "web", State: "running"}}
	h := startHost(t, all3, []string{"web"}, cs, nil)
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{}, protocol.ErrBusy
	})
	res, err := h.Invoke(protocol.ActionRequest{Action: "stop", Confirmed: true, Context: protocol.SlotContext{Container: "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Message != protocol.ErrBusy.Error() {
		t.Errorf("refusal %+v, want the host's text %q", res, protocol.ErrBusy.Error())
	}
	if !errors.Is(protocol.WireError(res.Message), protocol.ErrBusy) {
		t.Errorf("message %q does not carry the host's text", res.Message)
	}
}

func TestActionWithoutTargetIsRefused(t *testing.T) {
	h := startHost(t, all3, []string{"all"}, nil, nil)
	res, err := h.Invoke(protocol.ActionRequest{Action: "start", Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(h.ContainerActions()) != 0 {
		t.Errorf("no target: %+v", res)
	}
}

func sendEvent(t *testing.T, h *pluginsdktest.FakeHost, kind string, at time.Time, payload string) {
	t.Helper()
	if err := h.Call(protocol.CallOnEvent, protocol.EventNotice{Kind: kind, Time: at.Unix(), Payload: []byte(payload)}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func TestActionStillChecksGrant(t *testing.T) {
	cs := []protocol.ContainerView{{Name: "web", State: "running"}, {Name: "cache", State: "running"}}
	h := startHost(t, all3, []string{"web"}, cs, nil)
	res, err := h.Invoke(protocol.ActionRequest{Action: "stop", Confirmed: true, Params: map[string]string{"target": "cache"}})
	if (err == nil && res.OK) || len(h.ContainerActions()) != 0 {
		t.Errorf("out of scope: %+v %v", res, err)
	}

	h = startHost(t, all3, []string{"all"}, cs, nil)
	h.SetContainerAction(func(r protocol.ContainerActionRequest) (protocol.ContainerActionResponse, error) {
		return protocol.ContainerActionResponse{Job: "j"}, nil
	})
	for _, target := range []string{"ghost", strings.Repeat("x", 201)} {
		res, err := h.Invoke(protocol.ActionRequest{Action: "stop", Confirmed: true, Params: map[string]string{"target": target}})
		if err != nil {
			t.Fatal(err)
		}
		if res.OK || res.Message == "" || len(res.Message) > 200 {
			t.Errorf("target %.10q: %+v", target, res)
		}
	}
	res, err = h.Invoke(protocol.ActionRequest{Action: "start", Confirmed: true, Params: map[string]string{"target": "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Errorf("start on a running container: %+v", res)
	}
	if n := len(h.ContainerActions()); n != 0 {
		t.Errorf("%d actions reached the host", n)
	}
}

func TestNoContainerActionRender(t *testing.T) {
	h := startHost(t, all3, []string{"all"}, []protocol.ContainerView{{Name: "web", State: "running"}}, nil)
	for _, id := range []string{"start", "stop", "restart", "containers"} {
		if res, err := h.Render(id, protocol.SlotContext{Container: "web"}); err == nil && len(res.Widgets) != 0 {
			t.Errorf("slot %s rendered %+v", id, res.Widgets)
		}
	}
}
