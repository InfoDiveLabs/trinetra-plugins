package main

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/InfoDiveLabs/trinetra/sdk/pluginsdk"
	"github.com/InfoDiveLabs/trinetra/sdk/protocol"
)

func trimAmount(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 2, 64), ".00")
}

// monthlyText renders a cost per month, with a symbol currency before the amount and a code after it.
func monthlyText(c Cost) string {
	amt := trimAmount(c.Monthly())
	text := amt + " " + c.Currency + "/mo"
	if r, _ := utf8.DecodeRuneInString(c.Currency); utf8.RuneCountInString(c.Currency) == 1 && !unicode.IsLetter(r) {
		text = c.Currency + amt + "/mo"
	}
	return clip(text, protocol.MaxRowCellText)
}

// clip cuts s to at most max bytes on a rune boundary, ending in an ellipsis when it cuts.
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// costCells returns the monthly cost for each row whose key or name matches an item with a cost; other rows are left out.
func costCells(items []Item, rows []protocol.RowRef) map[string]protocol.Cell {
	byName := make(map[string]Cost, len(items))
	for _, it := range items {
		if it.Cost != nil {
			byName[strings.ToLower(it.Name)] = *it.Cost
		}
	}
	out := map[string]protocol.Cell{}
	if len(byName) == 0 {
		return out
	}
	for _, r := range rows {
		c, ok := byName[strings.ToLower(r.Name)]
		if !ok {
			c, ok = byName[strings.ToLower(r.Key)]
		}
		if ok {
			out[r.Key] = pluginsdk.TextCell(monthlyText(c))
		}
	}
	return out
}
