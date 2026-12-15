package ui

import (
	"strings"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/tmux"
	"github.com/mattn/go-runewidth"
)

// filterBarRow is the screen row of the filter bar: right under the header.
const filterBarRow = 1

// filterPillAt returns the status filter of the filter-bar pill under column
// x. The first pill (All, or the selected filter's name) and a click on the
// pill already selected both clear the filter.
func (h *Home) filterPillAt(x int) (session.Status, bool) {
	bar := tmux.StripANSI(h.renderFilterBar())
	glyphs := map[rune]session.Status{
		'●': session.StatusRunning,
		'◐': session.StatusWaiting,
		'○': session.StatusIdle,
		'■': session.StatusStopped,
		'✕': session.StatusError,
	}
	col := 0
	inFirst := true
	var current session.Status
	for _, word := range strings.SplitAfter(bar, " ") {
		w := runewidth.StringWidth(word)
		trimmed := strings.TrimSpace(word)
		if trimmed != "" {
			if status, isPill := glyphs[[]rune(trimmed)[0]]; isPill {
				inFirst, current = false, status
			} else if strings.Trim(trimmed, "0123456789") != "" && !inFirst {
				return "", false // past the pills: the key hints
			}
			// A pill spans its glyph, its count and the padding around them.
			if x >= col-1 && x < col+w+1 {
				if inFirst || h.statusFilter == current {
					return "", true
				}
				return current, true
			}
		}
		col += w
	}
	return "", false
}
