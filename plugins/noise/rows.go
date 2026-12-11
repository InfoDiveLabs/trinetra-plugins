package main

import (
	"context"
	"fmt"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

// rowCells answers the Alerts column from the in-memory stats; a key with no history reads "no history" once the history has loaded, and is left out before.
func rowCells(stats map[string]alertStat, rows []protocol.RowRef, loaded bool) map[string]protocol.Cell {
	out := make(map[string]protocol.Cell, len(rows))
	for _, r := range rows {
		s, ok := stats[r.Key]
		if !ok {
			if loaded {
				out[r.Key] = protocol.Cell{Text: "no history", Tone: "muted"}
			}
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
	by, loaded := a.res.byKey, a.res.loaded
	a.mu.Unlock()
	return rowCells(by, req.Rows, loaded), nil
}
