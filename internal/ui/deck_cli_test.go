package ui

import (
	"os"
	"strings"
	"testing"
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

func TestDeckPromptOffersCLI(t *testing.T) {
	withAccountsConfig(t)
	h := NewHome()
	h.deck.history = []deckTurn{{Ask: "list"}, {Ask: "Move it into a new RESEARCH group"}}
	h.deck.snapshot = []deckGroup{{Path: "Imported", Name: "Imported", Sessions: []deckSession{{Title: "MCP SKILLS PLUGINS AND MO", ID: "abc123"}}}}
	p := h.deckPromptForTurn(false)
	for _, want := range []string{`"ID":"abc123"`, "agent-deck chats saved", "agent-deck chats import"} {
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
	for _, want := range []string{"agent-deck launch", deckHome()} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if home, _ := os.UserHomeDir(); deckHome() != home {
		t.Fatalf("model runs in %s, not the home folder", deckHome())
	}
}
