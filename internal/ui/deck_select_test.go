package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestDeckDragCopy(t *testing.T) {
	h := NewHome()
	h.width, h.height = 122, 36
	h.showDeck(false)
	reply := "A reply with enough words to wrap across several rows. " + strings.Repeat("More words. ", 6) + "End.\nSecond line."
	h.deck.history = []deckTurn{{Ask: "First question", Reply: reply}}
	for _, full := range []bool{false, true} {
		h.deck.full = full
		h.deckOverlay("")
		s := &h.deck.selection
		if len(s.rows) < 4 {
			t.Fatal("missing lines")
		}
		mouse := func(x, y int, action tea.MouseAction) tea.Cmd {
			_, cmd := h.Update(tea.MouseMsg{X: s.x + x, Y: s.y + y, Action: action, Button: tea.MouseButtonLeft})
			return cmd
		}
		mouse(11, len(s.rows)-1, tea.MouseActionPress)
		mouse(0, 1, tea.MouseActionMotion)
		if got := s.text(); got != reply {
			t.Fatalf("drag copied %q, want %q", got, reply)
		}
		if !strings.Contains(ansi.Strip(h.deckView()), "Second line.") {
			t.Fatal("highlight lost text")
		}
		if mouse(0, 1, tea.MouseActionRelease) == nil || h.deckKey(tea.KeyMsg{Type: tea.KeyCtrlC}) == nil {
			t.Fatal("missing copy command")
		}
		mouse(6, 0, tea.MouseActionPress)
		mouse(13, 0, tea.MouseActionRelease)
		if got := s.text(); got != "question" {
			t.Fatalf("got %q", got)
		}
	}
}

func TestDeckImageOnlyPrompt(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.deck.history = []deckTurn{{Ask: "old", Reply: "I can't list chats"}, {Ask: "[📎 1]"}}
	p := h.deckPromptForTurn(true)
	if !strings.Contains(p, "agent-deck chats open") || !strings.Contains(p, "only the attached image") {
		t.Fatal("image turn lacks tools or framing")
	}
}
