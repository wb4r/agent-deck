package ui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDeckTextThenJSON(t *testing.T) {
	r := parseDeckAnswer("Created RESEARCH and moved the chat.\n{\"actions\":[{\"action\":\"collapse\",\"target\":\"*\"}]}")
	if len(r.Actions) != 2 || r.Actions[0].Action != "answer" || !strings.Contains(r.Actions[0].Reply, "RESEARCH") || r.Actions[1].Action != "collapse" {
		t.Fatalf("got %+v", r)
	}
	r = parseDeckAnswer("Done.\n{\"action\":\"theme\",\"target\":\"nord\"}")
	if len(r.Actions) != 2 || r.Actions[1].Target != "nord" {
		t.Fatalf("single action after text: %+v", r)
	}
	if r = parseDeckAnswer("Moved it into RESEARCH."); r.Reply != "Moved it into RESEARCH." || len(r.Actions) != 0 {
		t.Fatalf("plain reply: %+v", r)
	}
}

func TestDeckImportAction(t *testing.T) {
	var got []int
	importer := func(n []int) deckResult { got = n; return deckResult{Reply: "Opened copies."} }
	r := routeDeckAnswer(parseDeckAnswer(`{"actions":[{"action":"import","numbers":[1,3]},{"action":"answer","reply":"Importing."}]}`), false, nil, importer).(deckResult)
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("numbers %v", got)
	}
	for _, a := range r.Actions {
		if a.Action == "import" {
			t.Fatal("import left for the UI thread")
		}
	}
}

func TestDeckBareNumberAfterList(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.deck.openChats = []deckChatMatch{{title: "A"}, {title: "B"}}
	if h.deckDiscovery("2") != nil {
		t.Fatal("bare number imported without a fresh list")
	}
	h.deck.listedLast = true
	for _, q := range []string{"2", "1 and 2", "#2", "1, 2"} {
		if h.deckDiscovery(q) == nil {
			t.Errorf("bare %q not taken as a pick", q)
		}
	}
	if h.deckDiscovery("2 more groups please") != nil {
		t.Fatal("sentence taken as a pick")
	}
	var _ tea.Cmd = h.deckDiscovery("import 1")
}

func TestDeckMoveIsNotImport(t *testing.T) {
	if _, ok := parseDeckImport("Move the imported MCP SKILLS PLUGINS AND MO chat here"); ok {
		t.Fatal("move parsed as import")
	}
}

func TestDeckPromptOffersCLI(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.deck.history = []deckTurn{{Ask: "list"}, {Ask: "Move it into a new RESEARCH group"}}
	h.deck.openChats = []deckChatMatch{{title: "MCP SKILLS PLUGINS AND MO"}}
	h.deck.snapshot = []deckGroup{{Path: "Imported", Name: "Imported", Sessions: []deckSession{{Title: "MCP SKILLS PLUGINS AND MO", ID: "abc123"}}}}
	p := h.deckPromptForTurn(false)
	for _, want := range []string{"agent-deck group create", "agent-deck group move", `"ID":"abc123"`, "1. MCP SKILLS PLUGINS AND MO", `"action":"import"`} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestDeckCLIEnv(t *testing.T) {
	env := strings.Join(deckCLIEnv("work"), "\n")
	if !strings.Contains(env, "\nAGENTDECK_PROFILE=work") || strings.Count(env, "PATH=") < 1 {
		t.Fatalf("env %s", env)
	}
}

func TestDeckPromptCreatesStartableSessions(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.deck.history = []deckTurn{{Ask: "create a new claude sonnet 55, no group"}}
	p := h.deckPromptForTurn(false)
	for _, want := range []string{"agent-deck launch", "-g my-sessions", deckHome()} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if home, _ := os.UserHomeDir(); deckHome() != home {
		t.Fatalf("model runs in %s, not the home folder", deckHome())
	}
}

func TestDeckRecentListRouted(t *testing.T) {
	recent := func() tea.Msg { return deckResult{listed: true, Reply: "Recent saved Claude chats"} }
	r := routeDeckAnswer(parseDeckAnswer(`{"action":"list_recent_claude"}`), false, nil, nil, recent).(deckResult)
	if !r.listed {
		t.Fatalf("recent list not shown: %+v", r)
	}
}
