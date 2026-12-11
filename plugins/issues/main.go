package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"

	"github.com/InfoDiveLabs/trinetra/sdk/manifest"
	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

//go:embed plugin.json
var manifestJSON []byte

const (
	pluginID     = "issues"
	trinetraRepo = "InfoDiveLabs/trinetra"

	defaultLabelsTrinetra = "bug,from-trinetra"
	maxLabels             = 10
	maxLabelBytes         = 50

	repoMsg   = "use owner/repo, for example acme/infra"
	labelsMsg = "up to 10 labels separated by commas; letters, digits, spaces and . _ : / - only"
)

var (
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	labelRe = regexp.MustCompile(`^[A-Za-z0-9 ._:/-]+$`)
)

type settings struct {
	ownRepo        string
	labelsTrinetra []string
	labelsOwn      []string
}

func validRepo(s string) bool {
	if !repoRe.MatchString(s) {
		return false
	}
	name := s[strings.IndexByte(s, '/')+1:]
	return name != "." && name != ".."
}

func parseLabels(s string) ([]string, bool) {
	var out []string
	for _, l := range strings.Split(s, ",") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if len(l) > maxLabelBytes || !labelRe.MatchString(l) {
			return nil, false
		}
		out = append(out, l)
	}
	if len(out) > maxLabels {
		return nil, false
	}
	return out, true
}

func labelsValue(c pluginsdk.Config, key, def string) string {
	if _, ok := c.Values[key]; !ok {
		return def
	}
	return c.String(key)
}

func validateSettings(c pluginsdk.Config) manifest.FieldErrors {
	errs := manifest.FieldErrors{}
	if r := c.String("own_repo"); r != "" && !validRepo(r) {
		errs["own_repo"] = repoMsg
	}
	for _, key := range []string{"labels_trinetra", "labels_own"} {
		if _, ok := parseLabels(c.String(key)); !ok {
			errs[key] = labelsMsg
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func readSettings(c pluginsdk.Config) settings {
	var s settings
	if r := c.String("own_repo"); validRepo(r) {
		s.ownRepo = r
	}
	s.labelsTrinetra, _ = parseLabels(labelsValue(c, "labels_trinetra", defaultLabelsTrinetra))
	s.labelsOwn, _ = parseLabels(labelsValue(c, "labels_own", ""))
	return s
}

func newPlugin() *pluginsdk.Plugin {
	p := pluginsdk.New(pluginsdk.Options{Manifest: manifestJSON})
	p.HandleValidateConfig(validateSettings)
	p.HandleSlot(pluginID, func(ctx context.Context, req protocol.SlotRequest) ([]protocol.Widget, error) {
		groups, _ := p.JournalErrors(protocol.ErrorsQuery{Limit: protocol.MaxErrorGroups})
		alerts, _ := p.ActiveAlerts()
		text := fmt.Sprintf("Issue drafts is starting: %d error groups, %d active alerts.", len(groups.Groups), len(alerts))
		return []protocol.Widget{pluginsdk.Text("Issue drafts", text)}, nil
	})
	return p
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newPlugin().Run(ctx); err != nil {
		log.Fatal(err)
	}
}
