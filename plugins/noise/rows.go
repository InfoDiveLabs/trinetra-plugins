package main

import (
	"context"
	"fmt"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// rowCells answers the Alerts column from the in-memory stats; keys with no history are left out.
func rowCells(stats map[string]alertStat, rows []protocol.RowRef) map[string]protocol.Cell {
	out := make(map[string]protocol.Cell, len(rows))
	for _, r := range rows {
		s, ok := stats[r.Key]
		if !ok {
			continue
		}
		if s.Flapping {
			out[r.Key] = pluginsdk.BadgeCell("flapping", "warn")
			continue
		}
		out[r.Key] = protocol.Cell{Text: fmt.Sprintf("%d %s · 7d", s.Fires, plural(s.Fires, "fire", "fires")), Tone: "muted"}
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (a *app) rows(ctx context.Context, req pluginsdk.RowsRequest) (map[string]protocol.Cell, error) {
	a.mu.Lock()
	by := a.res.byKey
	a.mu.Unlock()
	return rowCells(by, req.Rows), nil
}
