package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/recall/reader"
	"github.com/asheshgoplani/agent-deck/internal/session"
)

func TestDeckImportRequest(t *testing.T) {
	for _, tc := range []struct {
		q, title string
		ask      bool
	}{
		{"are you able to bring existing chats here? for example there is a claude chat DESIGN PROJECT PLANNING or something similar. can it be brought here?", "DESIGN PROJECT PLANNING", true},
		{"Bring DESIGN PROJECT PLANNING here", "DESIGN PROJECT PLANNING", false},
		{"import my Claude chat called \"Release notes\" into Agent Deck", "Release notes", false},
		{"bring the codex session Review to Decker", "Review", false},
		{"can you import existing chats?", "", true},
	} {
		r, ok := parseDeckImport(tc.q)
		if !ok || r.title != tc.title || r.ask != tc.ask {
			t.Errorf("%q got %+v %v", tc.q, r, ok)
		}
	}
	h := &Home{}
	for _, q := range []string{"don't import chat A", "delete chat x", "hello", "add a group", "bring it here", "yes", "what does import mean?"} {
		if h.deckImportRequest(q) != nil {
			t.Errorf("unexpected import for %q", q)
		}
	}
}

func TestDeckImportNativeCopy(t *testing.T) {
	withAccountsConfig(t)
	root := t.TempDir()
	project := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	const id = "12345678-1234-1234-1234-123456789abc"
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(root, "projects", session.ConvertToClaudeDirName(project), id+".jsonl")
	data := fmt.Sprintf("{\"type\":\"user\",\"sessionId\":%q,\"cwd\":%q,\"message\":{\"role\":\"user\",\"content\":\"hello\"}}\n{\"type\":\"custom-title\",\"customTitle\":\"Saved Name\"}\n", id, project)
	write(file, data)
	roots := []reader.Root{{Harness: "claude", Dir: root}}
	get := func(title string) deckChatMatch {
		t.Helper()
		matches, err := findDeckChats(context.Background(), roots, deckImportQuery{title: title})
		if err != nil || len(matches) != 1 || matches[0].id != id || matches[0].cwd != project {
			t.Fatalf("lookup %s: %+v %v", title, matches, err)
		}
		return matches[0]
	}
	get("saved name")
	write(filepath.Join(root, "sessions", "42.json"), fmt.Sprintf(`{"name":"Running Name","nameSource":"user","cwd":%q,"sessionId":%q}`, project, id))
	m := get("Running Name")
	fork, err := m.newFork("Imported")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fork.Command, "--fork-session") || !strings.Contains(fork.Command, "--resume "+id) || fork.ClaudeSessionID == id || fork.ProjectPath != project || !fork.TitleLocked {
		t.Fatal("did not create independent Claude fork")
	}
	if got, _ := os.ReadFile(file); string(got) != data {
		t.Fatal("source changed")
	}
}

func TestDeckImportCodexAccount(t *testing.T) {
	cfg := withAccountsConfig(t, "work")
	root := t.TempDir()
	project := t.TempDir()
	cfg.Profiles["work"] = session.ProfileSettings{Codex: session.ProfileCodexSettings{ConfigDir: root}}
	if err := session.SaveUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	session.ClearUserConfigCache()
	const id = "12345678-1234-1234-1234-123456789abc"
	path := filepath.Join(root, "sessions", "2026", "12", "14", "rollout-2026-12-14T11-12-13-"+id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}
`, id, project)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "session_index.jsonl"), []byte(fmt.Sprintf(`{"id":%q,"thread_name":"Review"}`, id)), 0600); err != nil {
		t.Fatal(err)
	}
	matches, err := findDeckChats(context.Background(), []reader.Root{{Harness: "codex", Dir: root, Profile: "work"}}, deckImportQuery{title: "Review", tool: "codex"})
	if err != nil || len(matches) != 1 {
		t.Fatalf("lookup: %+v %v", matches, err)
	}
	fork, err := matches[0].newFork("Imported")
	if err != nil {
		t.Fatal(err)
	}
	if fork.Account != "work" || fork.CodexSessionID == id || !strings.Contains(fork.ForkStartCommand, " fork "+id) {
		t.Fatal("wrong Codex fork")
	}
}
