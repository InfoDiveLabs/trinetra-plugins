package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/url"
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

	repoMsg         = "use owner/repo, for example acme/infra"
	trinetraRepoMsg = "own_repo cannot be an InfoDiveLabs repository: Trinetra bugs always get the redacted draft"
	ownRepoOffNote  = "Own-repository drafts are off: own_repo names an InfoDiveLabs repository, which only gets redacted drafts."
	labelsMsg       = "up to 10 labels separated by commas; letters, digits, spaces and . _ : / - only"
)

var (
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	labelRe = regexp.MustCompile(`^[A-Za-z0-9 ._:/-]+$`)
)

type settings struct {
	ownRepo        string
	ownRepoOff     string
	labelsTrinetra []string
	labelsOwn      []string
}

func repoShape(s string) bool {
	if !repoRe.MatchString(s) {
		return false
	}
	name := s[strings.IndexByte(s, '/')+1:]
	return name != "." && name != ".." && !strings.HasSuffix(strings.ToLower(name), ".git")
}

func validRepo(s string) bool {
	return repoShape(s) && !isInfoDiveRepo(s)
}

func normRepo(s string) string {
	for range 4 {
		prev := s
		s = strings.TrimSpace(s)
		for _, p := range []string{"https://github.com/", "http://github.com/", "github.com/"} {
			if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
				s = s[len(p):]
			}
		}
		if d, err := url.PathUnescape(s); err == nil {
			s = d
		}
		for {
			t := strings.TrimSuffix(s, "/")
			if len(t) >= 4 && strings.EqualFold(t[len(t)-4:], ".git") {
				t = t[:len(t)-4]
			}
			if t == s {
				break
			}
			s = t
		}
		if s == prev {
			break
		}
	}
	return s
}

func isInfoDiveRepo(s string) bool {
	owner, _, _ := strings.Cut(normRepo(s), "/")
	return strings.EqualFold(strings.TrimSpace(owner), "InfoDiveLabs")
}

func isTrinetraRepo(s string) bool {
	return strings.EqualFold(normRepo(s), trinetraRepo)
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
	if r := c.String("own_repo"); isInfoDiveRepo(r) {
		errs["own_repo"] = trinetraRepoMsg
	} else if r != "" && !validRepo(r) {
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
	if r := c.String("own_repo"); isInfoDiveRepo(r) {
		s.ownRepoOff = ownRepoOffNote
	} else if validRepo(r) {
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
		if off := readSettings(p.Config()).ownRepoOff; off != "" {
			text += "\n" + off
		}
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
