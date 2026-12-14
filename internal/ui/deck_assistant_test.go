package ui

import (
	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestDeckAssistant(t *testing.T) {
	tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "one", Name: "One", Expanded: true}, {Path: "two", Name: "Two", Expanded: true}})
	if _, err := deckFold(tree, "except", "One"); err != nil || !tree.Groups["one"].Expanded || tree.Groups["two"].Expanded {
		t.Fatalf("except: %v", err)
	}
	if _, err := deckFold(tree, "expand", "unknown"); err == nil || tree.Groups["two"].Expanded {
		t.Fatal("unknown group changed state")
	}
	if _, err := deckFold(tree, "expand", "*"); err != nil || !tree.Groups["two"].Expanded {
		t.Fatal("expand all")
	}
	if deckTheme("Tokyo Night") != "tokyo-night" || deckTheme("bad") != "" {
		t.Fatal("theme resolution")
	}
}

func TestDeckAssistantOverlay(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.width = 110
	h.height = 32
	h.handleMainKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'\\'}})
	if !h.deck.open || !strings.Contains(h.deckView(), "Deck Assistant") {
		t.Fatal("shortcut did not open Deck")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	if !h.deck.full {
		t.Fatal("expand")
	}
	h.deck.input.SetValue("Switch to Nord")
	if h.deckKey(tea.KeyMsg{Type: tea.KeyEnter}) == nil || !h.deck.busy {
		t.Fatal("submit")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyEsc})
	if h.deck.open {
		t.Fatal("close")
	}
	h.finishDeck(deckResult{Action: "theme", Target: "nord"})
	t.Cleanup(func() { InitTheme("dark") })
	if session.GetTheme() != "nord" || !h.deck.unread {
		t.Fatal("missing saved theme or unread marker")
	}
	h.deck = deckAssistant{}
	h.showDeck(false)
	if !strings.Contains(h.deckView(), "Switch to Nord") {
		t.Fatal("lost history")
	}
	h.deckKey(tea.KeyMsg{Type: tea.KeyEsc})
	h.handleMainKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !h.search.IsVisible() {
		t.Fatal("search shortcut")
	}
}
