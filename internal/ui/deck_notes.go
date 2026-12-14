package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/asheshgoplani/agent-deck/internal/agentpaths"
	"github.com/asheshgoplani/agent-deck/internal/atomicfile"
)

// Decker's notes are lasting preferences the user taught it ("temporary
// chats go in tmp"). Decker reads them every turn and edits them through
// agent-deck deck-notes.
func deckNotesPath(profile string) (string, error) {
	root, err := agentpaths.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "deck-notes-"+filepath.Base(profile)+".json"), nil
}

// DeckNotes returns the saved notes for a profile.
func DeckNotes(profile string) []string {
	path, err := deckNotesPath(profile)
	if err != nil {
		return nil
	}
	var notes []string
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &notes)
	}
	return notes
}

// SaveDeckNotes replaces the saved notes for a profile.
func SaveDeckNotes(profile string, notes []string) error {
	path, err := deckNotesPath(profile)
	if err != nil {
		return fmt.Errorf("locating Decker notes: %w", err)
	}
	b, err := json.Marshal(notes)
	if err != nil {
		return fmt.Errorf("encoding Decker notes: %w", err)
	}
	return atomicfile.ReplacePrivate(path, b)
}

func deckNotesPrompt(profile string) string {
	notes := DeckNotes(profile)
	if len(notes) == 0 {
		return "none yet"
	}
	var b strings.Builder
	for i, n := range notes {
		fmt.Fprintf(&b, "\n%d. %s", i+1, n)
	}
	return b.String()
}
