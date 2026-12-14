package ui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/asheshgoplani/agent-deck/internal/agentpaths"
)

// DeckHiddenGroups returns the group paths hidden in the dashboard for a
// profile, so tools outside the TUI can skip them as it does.
func DeckHiddenGroups(profile string) map[string]bool {
	root, err := agentpaths.DataDir()
	if err != nil {
		return nil
	}
	var p deckPrefs
	b, err := os.ReadFile(filepath.Join(root, "deck-prefs-"+filepath.Base(profile)+".json"))
	if err != nil || json.Unmarshal(b, &p) != nil {
		return nil
	}
	return p.Hidden
}
