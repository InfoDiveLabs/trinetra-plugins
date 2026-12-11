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
	maxName    = 200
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
		p.HandleAction(verb, func(ctx context.Context, req protocol.ActionRequest) (protocol.ActionResult, error) {
			return act(p, rec, verb, req), nil
		})
	}
	p.HandleSlot("recent", func(ctx context.Context, req protocol.SlotRequest) ([]protocol.Widget, error) {
		if req.Context.Container == "" {
			return nil, nil
		}
		for _, id := range rec.running() {
			if st, err := p.JobStatus(id); err == nil && st.State != protocol.JobRunning {
				rec.jobDone(id, st.State)
			}
		}
		return sectionWidgets(req.Context.Container, rec.snapshot(), now()), nil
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

func act(p *pluginsdk.Plugin, rec *recentLog, verb string, req protocol.ActionRequest) protocol.ActionResult {
	name := req.Context.Container
	if name == "" {
		name = req.Params["target"]
	}
	if name == "" {
		return protocol.ActionResult{Message: "No container was named."}
	}
	if len(name) > maxName {
		return protocol.ActionResult{Message: "That container name is not valid."}
	}
	cs, err := p.Containers()
	if err != nil {
		p.Logf("warn", "list containers: %v", err)
		return protocol.ActionResult{Message: "Could not read the container list. Check that Docker is running, then try again."}
	}
	i := slices.IndexFunc(cs, func(c protocol.ContainerView) bool { return c.Name == name })
	if i < 0 {
		return protocol.ActionResult{Message: "No container named " + name + "."}
	}
	if !allowed(p.Scope(), cs[i], verb) {
		return protocol.ActionResult{Message: "This action is not available for " + name + " right now."}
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
	return protocol.ActionResult{OK: true, Message: map[string]string{"stop": "Stopped ", "restart": "Restarted "}[verb] + name + ". The container list updates within a minute."}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newPlugin().Run(ctx); err != nil {
		log.Fatal(err)
	}
}
