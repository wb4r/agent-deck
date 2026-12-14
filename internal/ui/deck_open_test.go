package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/recall/reader"
)

func TestDeckOpenClaude(t *testing.T) {
	for _, q := range []string{"what chats can you see open outside this decker for claude? i want to import some here", "list open Claude sessions", "show me external chats", "which Claude windows are running?"} {
		if !wantsOpenClaude(q) {
			t.Errorf("missed %s", q)
		}
	}
	for _, q := range []string{"import 2 and 4", "bring Claude chat Project here", "list Codex chats", "open Design", "delete chat A"} {
		if wantsOpenClaude(q) {
			t.Errorf("misrouted %s", q)
		}
	}
	h := &Home{}
	h.deck.openChats = []deckChatMatch{{title: "Example"}}
	cmd := h.deckDiscovery("import 1 and 3")
	if cmd == nil || !strings.Contains(cmd().(deckResult).Reply, "Nothing imported") {
		t.Fatal("invalid selection")
	}
	withAccountsConfig(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sessions"), 0700); err != nil {
		t.Fatal(err)
	}
	const id = "12345678-1234-1234-1234-123456789abc"
	for i, extra := range []string{"", `,"procStart":-1`, `,"kind":"background"`, ""} {
		d := fmt.Sprintf(`{"pid":%d,"sessionId":"12345678-1234-1234-1234-123456789ab%x","cwd":"/tmp","name":"Demo"%s}`, os.Getpid(), 12+i, extra)
		if err := os.WriteFile(filepath.Join(dir, "sessions", fmt.Sprintf("%d.json", i)), []byte(d), 0600); err != nil {
			t.Fatal(err)
		}
	}
	matches := openClaudeChats([]reader.Root{{Dir: dir, Harness: "claude"}}, map[string]bool{"12345678-1234-1234-1234-123456789abf": true})
	if len(matches) != 1 || matches[0].id != id {
		t.Fatalf("unexpected matches %+v", matches)
	}
}
