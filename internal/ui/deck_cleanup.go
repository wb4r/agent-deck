package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/agentpaths"
	"github.com/asheshgoplani/agent-deck/internal/childenv"
	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

type deckPrefs struct {
	Hidden map[string]bool
	Haiku  bool
}

func (d *deckAssistant) modelName() string {
	if d.prefs.Haiku {
		return "Haiku 5.5"
	}
	return "GLM 5.3"
}
func (h *Home) loadDeckPrefs() {
	root, err := agentpaths.DataDir()
	if err != nil {
		return
	}
	d := &h.deck
	d.prefPath = filepath.Join(root, "deck-prefs-"+filepath.Base(h.profile)+".json")
	if b, e := os.ReadFile(d.prefPath); e == nil {
		_ = json.Unmarshal(b, &d.prefs)
	}
}
func (h *Home) saveDeckPrefs() {
	data, err := json.Marshal(h.deck.prefs)
	if err == nil {
		err = os.WriteFile(h.deck.prefPath, data, 0600)
	}
	if err != nil {
		h.setError(fmt.Errorf("could not save Deck preferences: %w", err))
	}
}
func (h *Home) deckVisible(items []session.Item) []session.Item {
	if h.deck.reveal || len(h.deck.prefs.Hidden) == 0 || h.statusFilter == FilterModeArchived {
		return items
	}
	result := make([]session.Item, 0, len(items))
	for _, i := range items {
		if !h.deckHidden(i.Path) {
			result = append(result, i)
		}
	}
	return result
}
func (h *Home) deckHidden(path string) bool {
	for p := range h.deck.prefs.Hidden {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}
func (h *Home) deckHide(paths []string, hide bool) {
	selected := h.captureSelectedItemIdentity()
	if h.deck.prefs.Hidden == nil {
		h.deck.prefs.Hidden = map[string]bool{}
	}
	for _, p := range paths {
		if hide {
			h.deck.prefs.Hidden[p] = true
		} else {
			delete(h.deck.prefs.Hidden, p)
		}
	}
	h.deck.reveal = false
	h.saveDeckPrefs()
	h.rebuildFlatItemsPreservingSelection(selected)
}
func (h *Home) deckToggleHidden() {
	selected := h.captureSelectedItemIdentity()
	h.deck.reveal = !h.deck.reveal
	h.rebuildFlatItemsPreservingSelection(selected)
	if h.deck.reveal {
		h.setNotice("Showing hidden groups · Alt+H on a group to restore it")
	} else {
		h.setNotice("Hidden groups concealed")
	}
}

type deckPlan struct {
	Action             string
	Paths, IDs, Titles []string
}

func deckPlanFor(tree *session.GroupTree, action string, paths []string) (deckPlan, error) {
	p := deckPlan{Action: action}
	if tree == nil || len(paths) == 0 {
		return p, fmt.Errorf("specify the group names")
	}
	seen := map[string]bool{}
	for _, path := range paths {
		g := tree.Groups[path]
		if path == "" || path == "*" || g == nil || seen[path] || strings.HasPrefix(path, "-") {
			return p, fmt.Errorf("choose exact, distinct group paths")
		}
		seen[path] = true
		p.Paths = append(p.Paths, path)
		if action != "archive" && action != "delete" {
			continue
		}
		for child := range tree.Groups {
			if strings.HasPrefix(child, path+"/") {
				return p, fmt.Errorf("handle subgroups of %s first", path)
			}
		}
		for _, inst := range g.Sessions {
			if inst.IsArchived() && action == "archive" {
				continue
			}
			if inst.GetStatusThreadSafe() == session.StatusRunning {
				return p, fmt.Errorf("%s is working. Try hiding its group instead", inst.GetTitleThreadSafe())
			}
			p.IDs = append(p.IDs, inst.ID)
			p.Titles = append(p.Titles, path+" / "+inst.GetTitleThreadSafe())
		}
	}
	return p, nil
}

func (p deckPlan) preview() string {
	effect := "Stop and archive sessions. Restore with ^ then Shift+U."
	if p.Action == "delete" {
		effect = "Stop sessions and remove their Deck entries and groups. Provider transcripts and project files stay."
	}
	return fmt.Sprintf("%s · %s\n%s\n%d sessions: %s", strings.ToUpper(p.Action), strings.Join(p.Paths, ", "), effect, len(p.IDs), strings.Join(p.Titles, ", "))
}
func (h *Home) deckConfirm() tea.Cmd {
	d := &h.deck
	p := *d.pending
	d.pending = nil
	d.busy = true
	updated, err := deckPlanFor(h.groupTree, p.Action, p.Paths)
	if err != nil || !reflect.DeepEqual(updated, p) {
		return h.finishDeck(deckResult{Reply: "Selection changed. Ask again to review the current list."})
	}
	profile := h.profile
	d.generation++
	return tea.Batch(deckTick(d.generation), func() tea.Msg { return deckCleanupDone{plan: p, err: runDeckCleanup(profile, p)} })
}

type deckCleanupDone struct {
	plan deckPlan
	err  error
}

// Run the existing CLI one operation at a time. Never forward model text
// as a command, never prune worktrees and never force-delete a group.
func runDeckCleanup(profile string, p deckPlan) error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	run := func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, append([]string{"-p", profile}, args...)...)
		cmd.Env = childenv.ForSelfReexec()
		return cmd.Run()
	}
	for i, id := range p.IDs {
		args := []string{"session", "archive", id}
		if p.Action == "delete" {
			args = []string{"session", "remove", id, "--force"}
		}
		if err := run(args...); err != nil {
			return fmt.Errorf("stopped at %s after %d sessions. Check the dashboard", p.Titles[i], i)
		}
	}
	if p.Action == "delete" {
		for _, path := range p.Paths {
			if err := run("group", "delete", path); err != nil {
				return fmt.Errorf("sessions removed, but could not remove group %s. Check whether it still exists", path)
			}
		}
	}
	return nil
}
func (h *Home) deckCleaned(m deckCleanupDone) tea.Cmd {
	p := m.plan
	reply := fmt.Sprintf("Archived %d sessions. Press ^ to view them.", len(p.IDs))
	if m.err != nil {
		reply = m.err.Error()
	} else {
		if p.Action == "delete" {
			reply = fmt.Sprintf("Removed %d sessions and %d groups from Deck.", len(p.IDs), len(p.Paths))
		}
		h.deckHide(p.Paths, p.Action == "archive")
	}
	return tea.Batch(h.finishDeck(deckResult{Reply: reply}), h.startWatcherReload())
}
