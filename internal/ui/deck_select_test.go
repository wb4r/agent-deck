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

func TestDeckScreenshotLookup(t *testing.T) {
	h := NewHome()
	h.deck.history = []deckTurn{{Ask: "old", Reply: "I can't list chats"}, {Ask: "[📎 1]"}}
	p := h.deckPromptForTurn(true)
	if !strings.Contains(p, "list_open_claude") || strings.Contains(p, "I can't list chats") {
		t.Fatal("image prompted with stale limits")
	}
	lookup := func() tea.Msg { return deckResult{listed: true} }
	for _, response := range []string{
		`{"action":"list_open_claude"}`,
		`{"actions":[{"action":"list_open_claude"}]}`,
		`The image shows "what chats can you see open outside this decker for claude? i want to import some here". I can't see Claude or Codex.`,
	} {
		if !routeDeckAnswer(parseDeckAnswer(response), true, lookup, nil).(deckResult).listed {
			t.Errorf("lookup missed %q", response)
		}
	}
	if r := routeDeckAnswer(parseDeckAnswer(`{"action":"delete","sessions":["Demo"]}`), true, lookup, nil).(deckResult); r.Action != "" || len(r.Actions) != 0 {
		t.Fatal("image executed changes")
	}
	if r := routeDeckAnswer(deckResult{Reply: "A landscape"}, true, lookup, nil).(deckResult); r.Reply != "A landscape" {
		t.Fatal("unrelated image changed")
	}
}
