package ui

import (
	"strings"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/tmux"
	"github.com/mattn/go-runewidth"
)

func TestFilterPillClick(t *testing.T) {
	home := newTestHomeWithItems(120, 30, nil)
	at := func(glyph string) int {
		bar := tmux.StripANSI(home.renderFilterBar())
		i := strings.Index(bar, glyph)
		if i < 0 {
			t.Fatalf("no %q in %q", glyph, bar)
		}
		return runewidth.StringWidth(bar[:i]) + 2 // on the count
	}
	cases := []struct {
		glyph string
		want  session.Status
	}{
		{"○", session.StatusIdle},
		{"●", session.StatusRunning},
		{"◐", session.StatusWaiting},
	}
	for _, c := range cases {
		got, ok := home.filterPillAt(at(c.glyph))
		if !ok || got != c.want {
			t.Errorf("click on %s = %q,%v; want %q", c.glyph, got, ok, c.want)
		}
	}
	home.statusFilter = session.StatusIdle
	if got, ok := home.filterPillAt(at("○")); !ok || got != "" {
		t.Errorf("click on the selected pill = %q,%v; want all", got, ok)
	}
	if got, ok := home.filterPillAt(1); !ok || got != "" {
		t.Errorf("click on the first pill = %q,%v; want all", got, ok)
	}
	if _, ok := home.filterPillAt(at("filter")); ok {
		t.Error("click on the key hints should do nothing")
	}
}
