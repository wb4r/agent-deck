package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/session"
)

// DeckChat is a Claude chat outside Deck, as the agent-deck chats command
// reports it.
type DeckChat struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Folder string `json:"folder"`
	Age    string `json:"age,omitempty"`
}

func deckSeen(storage *session.Storage) map[string]bool {
	seen := map[string]bool{}
	if storage == nil {
		return seen
	}
	if rows, _, err := storage.LoadLite(); err == nil {
		for _, r := range rows {
			if r.ClaudeSessionID != "" {
				seen[r.ClaudeSessionID] = true
			}
		}
	}
	return seen
}

// DeckOpenChats lists Claude chats running in terminal windows outside Deck.
func DeckOpenChats(storage *session.Storage) []DeckChat {
	var out []DeckChat
	for _, m := range openClaudeChats(session.RecallRoots(), deckSeen(storage)) {
		out = append(out, DeckChat{ID: m.id, Title: m.title, Folder: m.cwd})
	}
	return out
}

// DeckSavedChats pages through saved Claude chats that are neither in Deck
// nor open in a window, newest first. more reports a further page.
func DeckSavedChats(storage *session.Storage, offset, limit int) (chats []DeckChat, more bool) {
	roots := session.RecallRoots()
	seen := deckSeen(storage)
	for _, m := range openClaudeChats(roots, map[string]bool{}) {
		seen[m.id] = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	matches, ages, more := recentClaudeChats(ctx, roots, seen, offset, limit)
	for i, m := range matches {
		chats = append(chats, DeckChat{ID: m.id, Title: m.title, Folder: m.cwd, Age: deckAge(ages[i])})
	}
	return chats, more
}

// DeckImportChat opens an independent copy of a saved Claude or Codex
// conversation in the Imported group. The original is never resumed.
func DeckImportChat(storage *session.Storage, id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	matches, err := findDeckChats(ctx, session.RecallRoots(), deckImportQuery{title: id})
	if err != nil {
		return "", fmt.Errorf("searching saved chats: %w", err)
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("no single saved chat has id %s", id)
	}
	m := matches[0]
	if m.tool == "claude" {
		path := filepath.Join(m.root, "projects", session.ConvertToClaudeDirName(m.cwd), m.id+".jsonl")
		if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return "", fmt.Errorf("%s has no saved history to copy yet", m.title)
		}
	}
	reply := m.startCopy(storage).Reply
	if !strings.HasPrefix(reply, "Opened") {
		return "", fmt.Errorf("%s", reply)
	}
	return reply, nil
}
