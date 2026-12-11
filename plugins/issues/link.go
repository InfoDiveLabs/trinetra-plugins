package main

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// hostLinkOK mirrors linkURLHost in trinetra internal/web/plugin_sanitize.go at 50805fc, without the IDNA step.
func hostLinkOK(raw string) error {
	if len(raw) > protocol.MaxLinkURL {
		return errors.New("url too long")
	}
	if !strings.HasPrefix(raw, "https://") {
		return errors.New("not https")
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c <= ' ' || c == 0x7f || c == '\\' {
			return errors.New("space, backslash or control character")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Host == "" || u.Hostname() == "" || u.User != nil {
		return errors.New("not an absolute https url")
	}
	if h := u.Hostname(); strings.Contains(h, ":") || net.ParseIP(h) != nil || len(h) > 253 {
		return errors.New("bad host")
	}
	if got := hostRedactSecrets(raw); got != raw {
		return errors.New("raw url carries a secret: " + firstDiff(raw, got))
	}
	if dec, err := url.QueryUnescape(raw); err == nil {
		if got := hostRedactSecrets(dec); got != dec {
			return errors.New("decoded url carries a secret: " + firstDiff(dec, got))
		}
	}
	return nil
}

func firstDiff(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return "..." + a[max(0, i-60):min(len(a), i+60)] + "..."
}

func safeLink(label, raw string) (protocol.Link, bool) {
	if raw == "" || label == "" || len(label) > protocol.MaxLinkLabel || hostLinkOK(raw) != nil {
		return protocol.Link{}, false
	}
	return protocol.Link{Label: label, URL: raw}, true
}

func errorRow(title, text, errID string, links ...protocol.Link) protocol.Widget {
	var kept []protocol.Link
	dropped := false
	for _, l := range links {
		if k, ok := safeLink(l.Label, l.URL); ok {
			kept = append(kept, k)
		} else if l.URL != "" {
			dropped = true
		}
	}
	if dropped {
		note := "Trinetra draft unavailable for this error"
		if errIDRe.MatchString(errID) {
			note += "; use `trinetra errors show " + errID + "`"
		}
		text = strings.TrimSpace(text + "\n" + note)
	}
	if len(kept) == 0 {
		return pluginsdk.Text(title, text)
	}
	return pluginsdk.Link(title, text, kept[:min(len(kept), protocol.MaxLinksPerWidget)]...)
}
