package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDeckMediaScroll(t *testing.T) {
	h := NewHome()
	h.width = 120
	h.height = 36
	h.deck.initialized = true
	h.deck.input = textinput.New()
	h.showDeck(false)
	h.deck.history = []deckTurn{{Ask: "first", Reply: strings.Repeat("test\n", 24) + "last"}}
	h.deckView()
	h.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if h.deck.scroll == 0 {
		t.Fatal("wheel ignored")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyUp})
	if h.deck.scroll < 4 || h.deck.input.Value() != "" {
		t.Fatal("arrow moved input")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyCtrlHome})
	if !strings.Contains(h.deckView(), "first") {
		t.Fatal("cannot reach first message")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyCtrlEnd})
	if !strings.Contains(h.deckView(), "last") {
		t.Fatal("cannot reach last message")
	}
}
func TestDeckMediaPaste(t *testing.T) {
	h := NewHome()
	h.width = 120
	h.height = 36
	h.showDeck(false)
	h.deck.history = nil
	h.Update(deckPaste{image: deckImage{data: []byte("PNG"), ext: "png"}})
	if !strings.Contains(h.deckView(), "1 image") {
		t.Fatal("missing chip")
	}
	body := claudeDeckInput("describe", h.deck.images)
	if !json.Valid(body) || !strings.Contains(string(body), "UE5H") || !strings.Contains(string(body), "image/png") {
		t.Fatal("invalid image message")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyCtrlX})
	if len(h.deck.images) != 0 {
		t.Fatal("remove attachment")
	}
}
