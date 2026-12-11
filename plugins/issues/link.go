package main

import (
	"net/url"
	"strings"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const maxRun = 40

func safeLink(label, raw string) (protocol.Link, bool) {
	if label == "" || len(label) > protocol.MaxLinkLabel || len(raw) > maxURL || !strings.HasPrefix(raw, "https://github.com/") {
		return protocol.Link{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || longRun(u.RawQuery) {
		return protocol.Link{}, false
	}
	return protocol.Link{Label: label, URL: raw}, true
}

func longRun(s string) bool {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '+' {
			if n++; n >= maxRun {
				return true
			}
		} else {
			n = 0
		}
	}
	return false
}
func linkRow(title, text, errID string, links ...protocol.Link) protocol.Widget {
	var kept []protocol.Link
	var dropped []string
	for _, l := range links {
		if k, ok := safeLink(l.Label, l.URL); ok {
			kept = append(kept, k)
		} else if l.URL != "" {
			dropped = append(dropped, l.Label)
		}
	}
	if len(dropped) > 0 {
		note := "Not available for this alert: " + strings.Join(dropped, ", ") + "."
		if errID != "" {
			note = "Not available for this error: " + strings.Join(dropped, ", ") + "."
		}
		if errIDRe.MatchString(errID) {
			note += " Run trinetra errors show " + errID + " on the host for the details."
		}
		text = strings.TrimSpace(cutBytes(text, protocol.MaxWidgetString-len(note)-1) + "\n" + note)
	}
	if len(kept) == 0 {
		return pluginsdk.Text(title, text)
	}
	return pluginsdk.Link(title, text, kept[:min(len(kept), protocol.MaxLinksPerWidget)]...)
}
