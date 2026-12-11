package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

const (
	defaultMaxAge = 26 * time.Hour
	maxGuestRows  = 500
	recentBackups = 15
	maxFailedRows = 50
	warnFullPct   = 90
)

// view is what the slot handlers render: the last data plus the problems and limits to explain.
type view struct {
	Data     *Data
	Picked   []Guest
	Lim      limits
	Problems []string
	Now      time.Time
	MaxAge   time.Duration
	FullPct  float64
}

func (v *view) fullPct() float64 {
	if v.FullPct <= 0 {
		return defaultFullPct
	}
	return v.FullPct
}

func uptimeText(secs float64) string {
	if secs <= 0 {
		return ""
	}
	m := int64(secs / 60)
	h, d := m/60, m/1440
	switch {
	case d > 0 && h%24 == 0:
		return strconv.FormatInt(d, 10) + "d"
	case d > 0:
		return strconv.FormatInt(d, 10) + "d " + strconv.FormatInt(h%24, 10) + "h"
	case h > 0:
		return strconv.FormatInt(h, 10) + "h " + strconv.FormatInt(m%60, 10) + "m"
	case m > 0:
		return strconv.FormatInt(m, 10) + "m"
	}
	return "<1m"
}

func bytesText(b float64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	i := 0
	for b >= 1024 && i < len(units)-1 {
		b /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f B", b)
	}
	return fmt.Sprintf("%.1f %s", b, units[i])
}

func pctText(p float64) string {
	if p < 10 {
		return fmt.Sprintf("%.1f%%", p)
	}
	return fmt.Sprintf("%.0f%%", p)
}

func whenText(ts int64) string { return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04") }

func configured(v *view) bool {
	return v != nil && v.Data != nil && (v.Data.PVE.Configured || v.Data.PBS.Configured)
}

func pveDown(p *PVEData) bool {
	return !p.Configured || (p.GuestsErr != nil && p.NodesErr != nil && p.StorageErr != nil && len(p.Guests)+len(p.Nodes)+len(p.Storage) == 0)
}

func pbsDown(p *PBSData) bool {
	return !p.Configured || (p.DSErr != nil && p.SnapErr != nil && p.TaskErr != nil && len(p.Datastores)+len(p.Snaps)+len(p.Tasks) == 0)
}

func unreachable(v *view) bool {
	return configured(v) && !v.Data.At.IsZero() && pveDown(&v.Data.PVE) && pbsDown(&v.Data.PBS)
}

func problemLines(v *view) []string {
	if len(v.Problems) > 0 {
		return v.Problems
	}
	return problemsOf(v.Data)
}

func warningLine(title string, lines []string) pluginsdk.Widget {
	return pluginsdk.Compact(pluginsdk.Text(title, strings.Join(lines, "\n")))
}

func settingsLink() pluginsdk.Widget {
	return pluginsdk.Link("", "", protocol.Link{Label: "Open settings", URL: pluginsdk.RefSettings()})
}

func (v *view) notes(extra ...string) []string {
	var n []string
	if l := v.Lim; l.GuestsShown < l.GuestsTotal {
		n = append(n, fmt.Sprintf("Graphs and series cover %d of %d guests (the plugin keeps at most %d so it stays under the host's series limit).", l.GuestsShown, l.GuestsTotal, maxGuestSeries))
	}
	if l := v.Lim; l.NodesShown < l.NodesTotal {
		n = append(n, fmt.Sprintf("Series cover %d of %d nodes.", l.NodesShown, l.NodesTotal))
	}
	if l := v.Lim; l.StorageShown < l.StorageTotal {
		n = append(n, fmt.Sprintf("Series cover %d of %d storages.", l.StorageShown, l.StorageTotal))
	}
	return append(n, extra...)
}

func sortedGuests(gs []Guest) []Guest {
	out := append([]Guest(nil), gs...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := out[i].Status == "running", out[j].Status == "running"
		if ri != rj {
			return ri
		}
		if ri && out[i].CPUPct != out[j].CPUPct {
			return out[i].CPUPct > out[j].CPUPct
		}
		if len(out[i].VMID) != len(out[j].VMID) {
			return len(out[i].VMID) < len(out[j].VMID)
		}
		return out[i].VMID < out[j].VMID
	})
	return out
}

func label(g Guest) string {
	if g.Name != "" {
		return g.Name
	}
	return g.VMID
}

func emptyOr(s string) protocol.Cell {
	if s == "" {
		return pluginsdk.EmptyCell()
	}
	return pluginsdk.TextCell(s)
}

// fullTone is crit at the alert threshold, warn within 10 points below it and empty otherwise.
func fullTone(p, full float64) string {
	switch {
	case p >= full:
		return "crit"
	case p >= full-10:
		return "warn"
	}
	return ""
}

func meter(p, full float64) protocol.Cell {
	return pluginsdk.MeterCell(pctText(p), min(max(p/100, 0), 1), fullTone(p, full))
}

func nodeTable(ns []Node) pluginsdk.Widget {
	cols := []pluginsdk.Column{
		{Label: "Node", Priority: "title"},
		{Label: "Status"},
		{Label: "CPU", Align: "end"},
		{Label: "Memory", Align: "end"},
		{Label: "Uptime", Align: "end", Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(ns))
	for _, n := range ns {
		row := []protocol.Cell{pluginsdk.TextCell(n.Name), pluginsdk.BadgeCell("offline", "crit"), pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell()}
		switch {
		case n.Online:
			row[1] = pluginsdk.BadgeCell("online", "ok")
			row[2], row[3], row[4] = pluginsdk.TextCell(pctText(n.CPUPct)), pluginsdk.TextCell(pctText(n.MemPct)), emptyOr(uptimeText(n.Uptime))
		case n.Status != "" && n.Status != "offline":
			row[1] = pluginsdk.BadgeCell(n.Status, "warn")
		}
		cells = append(cells, row)
	}
	return pluginsdk.TypedTable("Nodes", cols, cells)
}

func guestTable(gs []Guest) pluginsdk.Widget {
	cols := []pluginsdk.Column{
		{Label: "VMID", Mono: true, Priority: "low"},
		{Label: "Name", Priority: "title"},
		{Label: "Type", Priority: "low"},
		{Label: "Node", Priority: "low"},
		{Label: "State"},
		{Label: "CPU", Align: "end"},
		{Label: "Memory", Align: "end"},
		{Label: "Uptime", Align: "end", Priority: "low"},
	}
	cells := make([][]protocol.Cell, 0, len(gs))
	for _, g := range gs {
		state := pluginsdk.BadgeCell(g.Status, "")
		switch g.Status {
		case "running":
			state = pluginsdk.BadgeCell(g.Status, "ok")
		case "stopped":
			state = pluginsdk.BadgeCell(g.Status, "muted")
		case "":
			state = pluginsdk.EmptyCell()
		}
		row := []protocol.Cell{pluginsdk.TextCell(g.VMID), pluginsdk.TextCell(label(g)), emptyOr(g.Type), emptyOr(g.Node), state, pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell()}
		if g.Status == "running" {
			row[5], row[6], row[7] = pluginsdk.TextCell(pctText(g.CPUPct)), pluginsdk.TextCell(pctText(g.MemPct)), emptyOr(uptimeText(g.Uptime))
		}
		cells = append(cells, row)
	}
	return pluginsdk.TypedTable("Guests", cols, cells)
}

func storageTable(ss []Storage, full float64) pluginsdk.Widget {
	sorted := append([]Storage(nil), ss...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].UsedPct > sorted[j].UsedPct })
	cols := []pluginsdk.Column{
		{Label: "Storage", Priority: "title"},
		{Label: "Node", Priority: "low"},
		{Label: "Type", Priority: "low"},
		{Label: "Used", Align: "end"},
		{Label: "Total", Align: "end", Priority: "low"},
		{Label: "Used %"},
		{Label: "Status"},
	}
	cells := make([][]protocol.Cell, 0, len(sorted))
	for _, s := range sorted {
		node := s.Node
		if s.Shared {
			node = "shared"
		}
		used, tot, p := pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell()
		status := pluginsdk.BadgeCell(s.Status, "muted")
		if s.Active {
			used, tot, p = pluginsdk.TextCell(bytesText(s.Used)), pluginsdk.TextCell(bytesText(s.Total)), meter(s.UsedPct, full)
			status = pluginsdk.BadgeCell(s.Status, "ok")
		}
		if s.Status == "" {
			status = pluginsdk.EmptyCell()
		}
		cells = append(cells, []protocol.Cell{pluginsdk.TextCell(s.ID), emptyOr(node), emptyOr(s.Type), used, tot, p, status})
	}
	return pluginsdk.TypedTable("Storage", cols, cells)
}

func cpuCharts(v *view) []pluginsdk.Widget {
	var out []pluginsdk.Widget
	var running []Guest
	for _, g := range v.Picked {
		if g.Status == "running" {
			running = append(running, g)
		}
	}
	sort.SliceStable(running, func(i, j int) bool { return running[i].CPUPct > running[j].CPUPct })
	var gs []pluginsdk.SeriesRef
	for _, g := range running {
		if len(gs) == pluginsdk.MaxSeriesPerChart {
			break
		}
		gs = append(gs, pluginsdk.Series("vm."+idPart(g.VMID)+".cpu_pct", label(g)))
	}
	if len(gs) > 0 {
		out = append(out, pluginsdk.Timeseries("Guest CPU", "%", gs...))
	}
	var ns []pluginsdk.SeriesRef
	for _, n := range v.Data.PVE.Nodes {
		if n.Online && len(ns) < pluginsdk.MaxSeriesPerChart {
			ns = append(ns, pluginsdk.Series("node."+idPart(n.Name)+".cpu_pct", n.Name))
		}
	}
	if len(ns) > 0 {
		out = append(out, pluginsdk.Timeseries("Node CPU", "%", ns...))
	}
	return out
}

func backupWidgets(v *view) []pluginsdk.Widget {
	p := &v.Data.PBS
	if !p.Configured {
		return nil
	}
	var out, recent, failedW []pluginsdk.Widget
	full := v.fullPct()
	if len(p.Datastores) > 0 {
		cols := []pluginsdk.Column{
			{Label: "Datastore", Priority: "title"},
			{Label: "Used", Align: "end"},
			{Label: "Total", Align: "end", Priority: "low"},
			{Label: "Used %"},
			{Label: "State"},
			{Label: "Reason", Wrap: true, Priority: "low"},
		}
		cells := make([][]protocol.Cell, 0, len(p.Datastores))
		for _, d := range p.Datastores {
			if d.Unavailable {
				cells = append(cells, []protocol.Cell{pluginsdk.TextCell(d.Name), pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.EmptyCell(), pluginsdk.BadgeCell("unavailable", "crit"), emptyOr(trunc(d.Reason(), 120))})
				continue
			}
			cells = append(cells, []protocol.Cell{pluginsdk.TextCell(d.Name), pluginsdk.TextCell(bytesText(d.Used)), pluginsdk.TextCell(bytesText(d.Total)), meter(d.UsedPct, full), pluginsdk.BadgeCell("available", "ok"), pluginsdk.EmptyCell()})
		}
		out = append(out, pluginsdk.TypedTable("Backup datastores", cols, cells))
	}
	if len(p.Snaps) > 0 {
		snaps := append([]Snap(nil), p.Snaps...)
		sort.SliceStable(snaps, func(i, j int) bool {
			fi, fj := snaps[i].Verify == "failed", snaps[j].Verify == "failed"
			if fi != fj {
				return fi
			}
			return snaps[i].Time > snaps[j].Time
		})
		if len(snaps) > recentBackups {
			snaps = snaps[:recentBackups]
		}
		cols := []pluginsdk.Column{
			{Label: "When"},
			{Label: "Datastore", Priority: "low"},
			{Label: "Guest", Priority: "title"},
			{Label: "Name", Priority: "low"},
			{Label: "Size", Align: "end"},
			{Label: "Verified"},
		}
		cells := make([][]protocol.Cell, 0, len(snaps))
		for _, s := range snaps {
			ver := pluginsdk.EmptyCell()
			switch s.Verify {
			case "":
			case "ok":
				ver = pluginsdk.BadgeCell(s.Verify, "ok")
			case "failed":
				ver = pluginsdk.BadgeCell(s.Verify, "crit")
			default:
				ver = pluginsdk.BadgeCell(s.Verify, "muted")
			}
			cells = append(cells, []protocol.Cell{pluginsdk.TextCell(whenText(s.Time) + " UTC"), pluginsdk.TextCell(s.Store), pluginsdk.TextCell(groupLabel(s.NS, s.Type, s.ID)), emptyOr(s.Comment), pluginsdk.TextCell(bytesText(s.Size)), ver})
		}
		recent = append(recent, pluginsdk.TypedTable("Recent backups", cols, cells))
	}
	failed := failedBackups(p, v.Now, v.maxAge())
	var ft []BackupTask
	for _, ts := range failed {
		ft = append(ft, ts...)
	}
	if len(ft) > 0 {
		sort.SliceStable(ft, func(i, j int) bool { return ft[i].Start > ft[j].Start })
		if len(ft) > maxFailedRows {
			ft = ft[:maxFailedRows]
		}
		cols := []pluginsdk.Column{
			{Label: "When"},
			{Label: "Datastore", Priority: "low"},
			{Label: "Guest", Priority: "title"},
			{Label: "Error", Wrap: true},
		}
		cells := make([][]protocol.Cell, 0, len(ft))
		for _, t := range ft {
			who := pluginsdk.EmptyCell()
			if t.ID != "" {
				who = pluginsdk.TextCell(groupLabel(t.NS, t.Type, t.ID))
			}
			cells = append(cells, []protocol.Cell{pluginsdk.TextCell(whenText(t.Start) + " UTC"), pluginsdk.TextCell(t.Store), who, emptyOr(trunc(t.Status, 160))})
		}
		failedW = append(failedW, pluginsdk.TypedTable("Failed backup tasks", cols, cells))
	}
	out = append(out, failedW...)
	return append(out, recent...)
}

func (v *view) maxAge() time.Duration {
	if v.MaxAge <= 0 {
		return defaultMaxAge
	}
	return v.MaxAge
}

// pageWidgets renders the nav page (at most 10 widgets) and its state: unconfigured shows the host's own prompt.
func pageWidgets(v *view) ([]pluginsdk.Widget, string) {
	if !configured(v) {
		if v != nil && len(v.Problems) > 0 {
			return []pluginsdk.Widget{warningLine("Settings", v.Problems), settingsLink()}, ""
		}
		return nil, "unconfigured"
	}
	if v.Data.At.IsZero() {
		return nil, ""
	}
	if unreachable(v) {
		return []pluginsdk.Widget{warningLine("Unreachable", problemLines(v)), settingsLink()}, ""
	}
	d := v.Data
	var extra []string
	guests := sortedGuests(d.PVE.Guests)
	if len(guests) > maxGuestRows {
		extra = append(extra, fmt.Sprintf("Showing %d of %d guests, running and busiest first.", maxGuestRows, len(guests)))
		guests = guests[:maxGuestRows]
	}
	var out []pluginsdk.Widget
	if len(v.Problems) > 0 {
		out = append(out, warningLine("Problems", v.Problems))
	}
	if a := v.attention(); len(a) > 0 {
		out = append(out, warningLine("Needs attention", a))
	}
	if n := v.notes(extra...); len(n) > 0 {
		out = append(out, warningLine("Notes", n))
	}
	if d.PVE.Configured {
		if len(d.PVE.Nodes) > 0 {
			out = append(out, nodeTable(d.PVE.Nodes))
		}
		if len(guests) > 0 {
			out = append(out, guestTable(guests))
		}
		if len(d.PVE.Storage) > 0 {
			out = append(out, storageTable(d.PVE.Storage, v.fullPct()))
		}
	}
	out = append(out, backupWidgets(v)...)
	if d.PVE.Configured {
		out = append(out, cpuCharts(v)...)
	}
	return out, ""
}

func tone(p, full float64) string {
	if t := fullTone(p, full); t != "" {
		return t
	}
	return "ok"
}

// attention lists what is wrong right now so the page can lead with it.
func (v *view) attention() []string {
	d := v.Data
	var out []string
	var off []string
	for _, n := range d.PVE.Nodes {
		if !n.Online {
			off = append(off, n.Name+" offline")
		}
	}
	if len(off) > 0 {
		out = append(out, strings.Join(off, ", "))
	}
	if d.PBS.Configured {
		n := 0
		for _, ts := range failedBackups(&d.PBS, v.Now, v.maxAge()) {
			n += len(ts)
		}
		if n > 0 {
			out = append(out, plural(n, "failed backup"))
		}
		if n := len(staleBackups(d, v.Now, v.maxAge())); n > 0 {
			out = append(out, plural(n, "stale backup"))
		}
	}
	if name, pct, ok := v.fullest(); ok && fullTone(pct, v.fullPct()) != "" {
		out = append(out, fmt.Sprintf("%s %.0f%% full", name, pct))
	}
	return out
}

// fullest is the fullest active PVE storage or available PBS datastore.
func (v *view) fullest() (name string, pct float64, ok bool) {
	for _, s := range v.Data.PVE.Storage {
		if s.Active && (!ok || s.UsedPct > pct) {
			name, pct, ok = s.ID, s.UsedPct, true
		}
	}
	for _, ds := range v.Data.PBS.Datastores {
		if !ds.Unavailable && (!ok || ds.UsedPct > pct) {
			name, pct, ok = ds.Name, ds.UsedPct, true
		}
	}
	return
}

// panelWidgets renders the dashboard panel; unconfigured or before the first poll it is empty.
func panelWidgets(v *view) []pluginsdk.Widget {
	if !configured(v) || v.Data.At.IsZero() {
		return nil
	}
	if unreachable(v) {
		return []pluginsdk.Widget{warningLine("Unreachable", problemLines(v))}
	}
	d := v.Data
	var out []pluginsdk.Widget
	if p := problemLines(v); len(p) > 0 {
		out = append(out, warningLine("Problems", p))
	}
	if d.PVE.Configured {
		running := 0
		for _, g := range d.PVE.Guests {
			if g.Status == "running" {
				running++
			}
		}
		online := 0
		for _, n := range d.PVE.Nodes {
			if n.Online {
				online++
			}
		}
		nodeTone := "ok"
		if online < len(d.PVE.Nodes) {
			nodeTone = "crit"
		}
		if d.PVE.GuestsErr == nil || len(d.PVE.Guests) > 0 {
			out = append(out, pluginsdk.Stat("Guests running", fmt.Sprintf("%d of %d", running, len(d.PVE.Guests)), ""))
		}
		if d.PVE.NodesErr == nil || len(d.PVE.Nodes) > 0 {
			out = append(out, pluginsdk.StatTone(pluginsdk.Stat("Nodes online", fmt.Sprintf("%d of %d", online, len(d.PVE.Nodes)), ""), nodeTone))
		}
	}
	if name, pct, ok := v.fullest(); ok {
		w := pluginsdk.Stat("Fullest storage", fmt.Sprintf("%.0f%%", pct), "")
		w.Stat.Hint = name
		out = append(out, pluginsdk.StatTone(w, tone(pct, v.fullPct())))
	}
	if d.PBS.Configured && (d.PBS.TaskErr == nil || len(d.PBS.Tasks) > 0) {
		failed := len(failedBackups(&d.PBS, v.Now, v.maxAge()))
		stale := len(staleBackups(d, v.Now, v.maxAge()))
		bt := "ok"
		switch {
		case failed > 0:
			bt = "crit"
		case stale > 0:
			bt = "warn"
		}
		out = append(out, pluginsdk.StatTone(pluginsdk.Stat("Backup problems", strconv.Itoa(failed+stale), ""), bt))
	}
	return out
}
