package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

//go:embed plugin.json
var manifestJSON []byte

const (
	pluginID   = "containers"
	keepRecent = 10
)

var now = time.Now

type entry struct {
	at                            time.Time
	container, verb, user, result string
	plugin, job                   string
	evented                       bool
}

type recentLog struct {
	mu      sync.Mutex
	entries []entry
}

func (r *recentLog) add(e entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
	if n := len(r.entries); n > keepRecent {
		r.entries = append([]entry(nil), r.entries[n-keepRecent:]...)
	}
}

// event records a container.action notice; this plugin's own stop or restart is already listed under its job.
func (r *recentLog) event(at time.Time, p map[string]string) {
	if !slices.Contains(verbs, p["verb"]) {
		return
	}
	r.mu.Lock()
	if p["plugin"] == pluginID {
		for i := len(r.entries) - 1; i >= 0; i-- {
			e := &r.entries[i]
			if e.job != "" && !e.evented && e.container == p["target"] && e.verb == p["verb"] {
				e.evented = true
				r.mu.Unlock()
				return
			}
		}
	}
	r.mu.Unlock()
	r.add(entry{at: at, container: p["target"], verb: p["verb"], user: p["user"], plugin: p["plugin"], result: "ok"})
}

func (r *recentLog) jobDone(id, state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.entries {
		if r.entries[i].job == id {
			r.entries[i].result = state
		}
	}
}

func (r *recentLog) running() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, e := range r.entries {
		if e.job != "" && e.result == protocol.JobRunning {
			ids = append(ids, e.job)
		}
	}
	return ids
}

func (r *recentLog) snapshot() []entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]entry(nil), r.entries...)
}

func newPlugin() *pluginsdk.Plugin {
	p := pluginsdk.New(pluginsdk.Options{Manifest: manifestJSON})
	rec := &recentLog{}
	for _, verb := range verbs {
		p.HandleSlot(verb, func(ctx context.Context, req protocol.SlotRequest) ([]protocol.Widget, error) {
			return drawerButton(p, verb, req.Context.Container)
		})
		p.HandleAction(verb, func(ctx context.Context, req protocol.ActionRequest) (protocol.ActionResult, error) {
			return act(p, rec, verb, req), nil
		})
	}
	p.HandleSlot("containers", func(ctx context.Context, req protocol.SlotRequest) ([]protocol.Widget, error) {
		cs, err := p.Containers()
		if err != nil {
			return nil, err
		}
		for _, id := range rec.running() {
			if st, err := p.JobStatus(id); err == nil && st.State != protocol.JobRunning {
				rec.jobDone(id, st.State)
			}
		}
		return pageWidgets(cs, p.Scope(), req.User.Role, rec.snapshot(), now()), nil
	})
	p.HandleEvent(func(n protocol.EventNotice) {
		var payload map[string]string
		if json.Unmarshal(n.Payload, &payload) != nil {
			return
		}
		switch n.Kind {
		case protocol.EventContainerAction:
			rec.event(time.Unix(n.Time, 0), payload)
		case protocol.EventJobDone:
			rec.jobDone(payload["id"], payload["state"])
		}
	})
	return p
}

func drawerButton(p *pluginsdk.Plugin, verb, name string) ([]protocol.Widget, error) {
	if name == "" || !control(p.Scope()).AllowsVerb(verb) {
		return nil, nil
	}
	cs, err := p.Containers()
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		if c.Name == name && allowed(p.Scope(), c, verb) {
			return []protocol.Widget{pluginsdk.Action(verb, nil)}, nil
		}
	}
	return nil, nil
}

func act(p *pluginsdk.Plugin, rec *recentLog, verb string, req protocol.ActionRequest) protocol.ActionResult {
	name := req.Context.Container
	if name == "" {
		name = req.Params["target"]
	}
	if name == "" {
		return protocol.ActionResult{Message: "No container was named."}
	}
	r := protocol.ContainerActionRequest{Name: name, Verb: verb, Ticket: req.Ticket}
	if verb != "start" {
		r.TimeoutS = int(p.Config().Duration("stop_timeout") / time.Second)
	}
	resp, err := p.ContainerAction(r)
	if err != nil {
		return protocol.ActionResult{Message: err.Error()}
	}
	if resp.Job == "" {
		return protocol.ActionResult{OK: true, Message: map[string]string{"start": "Started ", "stop": "Stopped ", "restart": "Restarted "}[verb] + name + "."}
	}
	rec.add(entry{at: now(), container: name, verb: verb, user: req.User.Name, plugin: pluginID, job: resp.Job, result: protocol.JobRunning})
	msg := "Stopping " + name + "…"
	if verb == "restart" {
		msg = "Restarting " + name + "…"
	}
	return protocol.ActionResult{OK: true, Message: msg}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newPlugin().Run(ctx); err != nil {
		log.Fatal(err)
	}
}
