package ui

import (
	"github.com/asheshgoplani/agent-deck/internal/session"

	tea "github.com/charmbracelet/bubbletea"
	"path/filepath"
	"testing"
)

func TestDeckCleanup(t *testing.T) {
	tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "one", Name: "One", Expanded: true}, {Path: "two", Name: "Two", Expanded: true}})
	tree.Groups["one"].Sessions = []*session.Instance{{ID: "id-one", Title: "Chat", Status: session.StatusIdle}}
	p, err := deckPlanFor(tree, "delete", []string{"one", "two"})
	if err != nil || len(p.IDs) != 1 || p.IDs[0] != "id-one" {
		t.Fatalf("plan %v %v", p, err)
	}
	for _, bad := range []string{"*", "unknown", ""} {
		if _, err := deckPlanFor(tree, "delete", []string{bad}); err == nil {
			t.Fatal("accepted ambiguous group")
		}
	}
	tree.Groups["one"].Sessions[0].Status = session.StatusRunning
	if _, err := deckPlanFor(tree, "archive", []string{"one"}); err == nil {
		t.Fatal("accepted working agent")
	}
	h := &Home{}
	h.deck.prefs.Hidden = map[string]bool{"one": true}
	items := []session.Item{{Path: "one"}, {Path: "one/child"}, {Path: "two"}}
	if got := h.deckVisible(items); len(got) != 1 || got[0].Path != "two" {
		t.Fatal("hidden group leaked")
	}
	h.deck.reveal = true
	if len(h.deckVisible(items)) != 3 {
		t.Fatal("reveal failed")
	}
}

func TestDeckCleanupDirectAndModel(t *testing.T) {
	h := &Home{groupTree: session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "one", Name: "One"}})}
	h.deck.prefPath = filepath.Join(t.TempDir(), "prefs.json")
	h.deckKey(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !h.deck.prefs.Haiku {
		t.Fatal("model switch failed")
	}
}

func TestDeckCleanupConversation(t *testing.T) {
	if got := parseDeckAnswer("Hello! How can I help?").Reply; got != "Hello! How can I help?" {
		t.Fatal(got)
	}
	h := &Home{groupTree: session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "groupname", Name: "groupname"}, {Path: "Test-Project-B", Name: "Test Project B"}})}
	h.deck.history = []deckTurn{{Ask: "dlete groupename (1) and hide test project b"}}
	h.deck.busy = true
	cmd := h.finishDeck(parseDeckAnswer(`{"reply":"Queued for review","actions":[{"action":"delete","groups":["groupname"]},{"action":"hide","groups":["Test-Project-B"]}]}`))
	if cmd == nil || !h.deck.busy || h.deck.history[0].Reply != "" {
		t.Fatal("expected direct dispatch without a review message")
	}
	if h.deckHidden("Test-Project-B") {
		t.Fatal("visibility changed before cleanup completed")
	}
}
