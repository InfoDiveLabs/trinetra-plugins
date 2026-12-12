package main

import (
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func dialErr() error {
	return &url.Error{Op: "Get", URL: "https://pve.test:8006/x", Err: &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "pve.test", IsNotFound: true}}}
}

func TestUnreachableIsOneReadableLineWithStaleTime(t *testing.T) {
	e := dialErr()
	ok := time.Date(2026, 12, 12, 12, 57, 0, 0, time.UTC)
	d := &Data{At: fixedClock(),
		PVE: PVEData{Configured: true, URL: "https://pve.test:8006", OKAt: ok, GuestsErr: e, NodesErr: e, StorageErr: e, Nodes: []Node{{Name: "pve1", Online: true}}},
		PBS: PBSData{Configured: true, URL: "https://pbs.test:8007", DSErr: e, TaskErr: e}}
	got := problemsOf(d)
	if len(got) != 2 {
		t.Fatalf("lines = %q", got)
	}
	want := "Cannot reach https://pve.test:8006. Check the URL and that the host is reachable from this server. Showing data from 12:57 UTC."
	if got[0] != want {
		t.Errorf("pve line = %q", got[0])
	}
	if strings.Contains(got[1], "dial tcp") || !strings.HasPrefix(got[1], "Cannot reach https://pbs.test:8007.") {
		t.Errorf("pbs line = %q", got[1])
	}
}

func hotView(t *testing.T) *view {
	v := fullView(t)
	v.Data.PVE.Nodes[1] = Node{Name: "pve2", Status: "offline"}
	v.Data.PBS.Datastores = []Datastore{{Name: "main", Used: 1, Total: 10, UsedPct: 14}, {Name: "offsite", Used: 86, Total: 100, UsedPct: 86}}
	v.Data.PVE.Storage = nil
	v.FullPct = 90
	return v
}

func titles(ws []protocol.Widget) []string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Title)
	}
	return out
}

func TestPageLeadsWithWhatIsWrong(t *testing.T) {
	ws := pageOf(hotView(t))
	if ws[0].Title != "Needs attention" {
		t.Fatalf("order = %q", titles(ws))
	}
	txt := ws[0].Text.Text
	for _, want := range []string{"pve2 offline", "failed backup", "offsite 86%"} {
		if !strings.Contains(txt, want) {
			t.Errorf("summary %q lacks %q", txt, want)
		}
	}
	idx := map[string]int{}
	for i, w := range ws {
		idx[w.Title] = i
	}
	if !(idx["Failed backup tasks"] < idx["Recent backups"] && idx["Recent backups"] < idx["Guest CPU"] && idx["Guest CPU"] < idx["Node CPU"]) {
		t.Errorf("order = %q", titles(ws))
	}
	if !(idx["Nodes"] < idx["Guests"] && idx["Storage"] < idx["Backup datastores"] && idx["Backup datastores"] < idx["Failed backup tasks"]) {
		t.Errorf("order = %q", titles(ws))
	}
}

func TestQuietClusterHasNoAttentionCard(t *testing.T) {
	v := fullView(t)
	v.Data.PBS = PBSData{}
	v.Data.PVE.Storage = nil
	for i := range v.Data.PVE.Nodes {
		v.Data.PVE.Nodes[i].Online = true
	}
	if ws := pageOf(v); find(ws, "Needs attention") != nil {
		t.Fatalf("unexpected card: %q", titles(ws))
	}
}

func TestDatastoreBarToneFollowsSetting(t *testing.T) {
	ws := pageOf(hotView(t))
	ds := find(ws, "Backup datastores")
	if c := cellRow(ds, "offsite")[3]; c.Tone != "warn" {
		t.Errorf("86%% with alert at 90 must be warn, got %q", c.Tone)
	}
	if c := cellRow(ds, "main")[3]; c.Tone != "" {
		t.Errorf("14%% tone = %q", c.Tone)
	}
	v := hotView(t)
	v.FullPct = 85
	if c := cellRow(find(pageOf(v), "Backup datastores"), "offsite")[3]; c.Tone != "crit" {
		t.Errorf("86%% with alert at 85 must be crit, got %q", c.Tone)
	}
}

func TestFullestStorageIncludesBackupDatastores(t *testing.T) {
	w := find(panelWidgets(hotView(t)), "Fullest storage")
	if w == nil || w.Stat.Value != "86%" || !strings.Contains(w.Stat.Hint, "offsite") || w.Stat.Tone != "warn" {
		t.Fatalf("stat = %+v", w)
	}
}

func TestFailedVerifyBackupsFirst(t *testing.T) {
	v := fullView(t)
	v.Data.PBS.Snaps = []Snap{{Store: "a", Type: "vm", ID: "1", Time: 300, Verify: "ok"}, {Store: "a", Type: "vm", ID: "2", Time: 100, Verify: "failed"}}
	bk := find(pageOf(v), "Recent backups")
	if bk.Table.Cells[0][2].Text != "vm/2" {
		t.Fatalf("first row = %+v", bk.Table.Cells[0])
	}
}
