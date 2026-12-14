package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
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

func TestDeckCleanupEscAfterSend(t *testing.T) {
	tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "group", Name: "Test Project A", Expanded: true}})
	tree.Groups["group"].Sessions = []*session.Instance{{ID: "first", Title: "A", Status: session.StatusWaiting}, {ID: "second", Title: "A-2", Status: session.StatusWaiting}, {ID: "third", Title: "A-22", Status: session.StatusIdle}}
	q := "delete chat known as A-2 and chat known as A"
	h := &Home{groupTree: tree}
	h.deck.initialized = true
	h.deck.input = textinput.New()
	h.showDeck(false)
	h.deck.history = []deckTurn{{Ask: "old", Reply: "done"}}
	h.deck.input.SetValue(q)
	cmd := h.deckKey(tea.KeyMsg{Type: tea.KeyEnter})
	h.deckKey(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil || h.deck.open || !h.deck.busy {
		t.Fatal("Esc cancelled the job")
	}
	prompt := h.deckPrompt()
	if !strings.HasSuffix(prompt, q) || strings.Count(prompt, q) != 1 {
		t.Fatal("request not separate")
	}

	if strings.Contains(prompt, `"Ask":"delete`) || !strings.Contains(prompt, `"Ask":"old"`) || !strings.Contains(prompt, `"Title":"A-2"`) {
		t.Fatal(prompt)
	}
	r, ok := cmd().(deckResult)
	if !ok || r.Action != "delete" || strings.Join(r.Sessions, ",") != "A-2,A" {
		t.Fatalf("command did not resolve both chats locally: %+v", r)
	}
	if h.finishDeck(r) == nil || !h.deck.busy || h.deck.unread {
		t.Fatal("request did not start in background")
	}
	plan, err := deckChatPlan(tree, r.Action, r.Sessions, "")
	if err != nil {
		t.Fatal(err)
	}
	h.deckCleaned(deckCleanupDone{batch: deckBatch{cleanup: []deckPlan{plan}}, done: 1})
	if h.deck.open || h.deck.busy || !h.deck.unread || h.deck.history[1].Reply != "Deleted A-2, A." || h.deckHidden("group") {
		t.Fatalf("unexpected background result: %+v", h.deck.history)
	}
}

func TestDeckCleanupModelSnapshot(t *testing.T) {
	tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "one", Name: "One"}})
	group := tree.Groups["one"]
	group.Sessions = []*session.Instance{{ID: "old", Title: "Review"}}
	h := &Home{groupTree: tree}
	h.deck.snapshot = h.deckSnapshot()
	request := parseDeckAnswer(`{"actions":[{"action":"archive","sessions":["Review"]}]}`)
	group.Sessions = []*session.Instance{{ID: "new", Title: "Review"}}
	for _, r := range []deckResult{request, {Action: "delete", Groups: []string{"one"}}} {
		if reply, cmd := h.handleDeckResult(r); cmd != nil || !strings.Contains(reply, "changed") {
			t.Fatalf("replaced chat targeted: %s", reply)
		}
	}
	h.deck.snapshot = h.deckSnapshot()
	if reply, cmd := h.handleDeckResult(request); cmd == nil || reply != "" || !h.deck.busy {
		t.Fatalf("valid model response rejected: %s", reply)
	}
}

func TestDeckCleanupExactChatTargets(t *testing.T) {
	tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{{Path: "one", Name: "One"}, {Path: "two", Name: "Two"}})
	tree.Groups["one"].Sessions = []*session.Instance{{ID: "first", Title: "A", Status: session.StatusWaiting}, {ID: "second", Title: "A-2", Status: session.StatusWaiting}, {ID: "third", Title: "A-22", Status: session.StatusIdle}}
	h := &Home{groupTree: tree}
	q := "delete chat known as A-2 and chat known as A"
	r := directDeckChats(q)
	p, err := deckChatPlan(tree, r.Action, r.Sessions, "")
	if err != nil || strings.Join(p.IDs, ",") != "second,first" || len(p.Paths) != 0 {
		t.Fatalf("wrong chats %v %v", p, err)
	}
	for _, q := range []string{"can I delete chat A?", "don't delete chat A", "delete chat A if idle", "delete chat A and hide Two", "delete group one", "delete chat A?", "delete chat A and keep A-2"} {
		if directDeckChats(q).Action != "" {
			t.Fatalf("incorrect direct dispatch %q", q)
		}
	}
	for _, bad := range [][]string{{"A-", "A"}, {"A", "a"}, {"*"}, {"one"}, {""}} {
		if _, err := deckChatPlan(tree, "delete", bad, ""); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	tree.Groups["two"].Sessions = []*session.Instance{{ID: "fourth", Title: "A"}}
	if _, err := deckChatPlan(tree, "archive", []string{"A"}, ""); err == nil {
		t.Fatal("ambiguous chat")
	}
	p, err = deckChatPlan(tree, "archive", []string{"A"}, "two")
	if err != nil || strings.Join(p.IDs, ",") != "fourth" {
		t.Fatal(p, err)
	}
	for _, raw := range []string{
		`{"action":"delete","groups":["one"],"sessions":["A-2"]}`,
		`{"actions":[{"action":"archive","groups":["one"]},{"action":"delete","sessions":["A-2"]}]}`,
		`{"actions":[{"action":"hide","groups":["two"]},{"action":"delete","sessions":["missing"]}]}`,
		`{"action":"delete","target":"one"}`,
	} {
		if reply, cmd := h.handleDeckResult(parseDeckAnswer(raw)); cmd != nil || reply == "" || h.deckHidden("two") {
			t.Errorf("invalid batch accepted: %s", raw)
		}
	}
}
