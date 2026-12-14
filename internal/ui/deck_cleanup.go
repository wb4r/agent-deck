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

type deckBatch struct {
	steps   []deckResult
	cleanup []deckPlan
	reply   string
}

func (h *Home) handleDeckResult(r deckResult) (string, tea.Cmd) {
	if len(r.Actions) == 0 {
		if r.Action == "" || r.Action == "answer" {
			return r.Reply, nil
		}
		r.Actions = []deckResult{r}
		r.Reply = ""
	}
	b := deckBatch{reply: r.Reply}
	var preview []string
	seen := map[string]bool{}
	for _, a := range r.Actions {
		a.Action = strings.ToLower(strings.TrimSpace(a.Action))
		switch a.Action {
		case "answer":
			b.reply = strings.TrimSpace(b.reply + " " + a.Reply)
			continue
		case "hide", "show", "archive", "delete":
			if len(a.Groups) == 0 && a.Target != "" {
				if err := json.Unmarshal([]byte(a.Target), &a.Groups); err != nil {
					a.Groups = []string{a.Target}
				}
			}
			p, err := deckPlanFor(h.groupTree, a.Action, a.Groups)
			if err != nil {
				return err.Error(), nil
			}
			if a.Action == "archive" || a.Action == "delete" {
				for _, path := range p.Paths {
					if seen[path] {
						return "Which operation should I use for " + path + "?", nil
					}
					seen[path] = true
				}
				b.cleanup = append(b.cleanup, p)
				preview = append(preview, p.preview())
			} else {
				preview = append(preview, a.Action+" "+strings.Join(p.Paths, ", "))
			}
		case "theme":
			if deckTheme(a.Target) == "" {
				return "Which theme would you like?", nil
			}
			preview = append(preview, "Switch to "+a.Target)
		case "expand", "collapse", "except":
			if h.groupTree == nil {
				return "Groups are still loading.", nil
			}
			// Validate without changing the live tree.
			test := session.NewGroupTreeWithGroups(nil, nil)
			for _, g := range h.groupTree.GroupList {
				copyGroup := &session.Group{Name: g.Name, Path: g.Path}
				test.Groups[g.Path] = copyGroup
				test.GroupList = append(test.GroupList, copyGroup)
			}
			if _, err := deckFold(test, a.Action, a.Target); err != nil {
				return err.Error(), nil
			}
			preview = append(preview, a.Action+" "+a.Target)
		default:
			return "I can't apply that operation yet.", nil
		}
		b.steps = append(b.steps, a)
	}
	if len(b.cleanup) > 0 {
		h.deck.pending = &b
		return strings.TrimSpace(b.reply + "\n" + strings.Join(preview, "\n") + "\nGo ahead?"), nil
	}
	return h.applyDeckBatch(b)
}
func (h *Home) applyDeckBatch(b deckBatch) (string, tea.Cmd) {
	lines := []string{b.reply}
	var cmds []tea.Cmd
	for _, step := range b.steps {
		if step.Action == "delete" || step.Action == "archive" {
			continue
		}
		line, cmd := h.applyDeckStep(step)
		lines = append(lines, line)
		cmds = append(cmds, cmd)
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), tea.Batch(cmds...)
}

func (h *Home) deckConfirm() tea.Cmd {
	d := &h.deck
	b := *d.pending
	d.pending = nil
	d.busy = true
	for _, p := range b.cleanup {
		updated, err := deckPlanFor(h.groupTree, p.Action, p.Paths)
		if err != nil || !reflect.DeepEqual(updated, p) {
			return h.finishDeck(deckResult{Reply: "The selection changed. Please review the groups again."})
		}
	}
	profile := h.profile
	d.generation++
	return tea.Batch(deckTick(d.generation), func() tea.Msg {
		m := deckCleanupDone{batch: b}
		for _, p := range b.cleanup {
			if m.err = runDeckCleanup(profile, p); m.err != nil {
				break
			}
			m.done++
		}
		return m
	})
}

type deckCleanupDone struct {
	batch deckBatch
	done  int
	err   error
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
	b := m.batch
	for _, p := range b.cleanup[:m.done] {
		verb := "Archived"
		if p.Action == "delete" {
			verb = "Deleted"
		}
		b.reply += "\n" + verb + " " + strings.Join(p.Paths, ", ") + "."
		h.deckHide(p.Paths, p.Action == "archive")
	}
	var cmd tea.Cmd
	if m.err != nil {
		b.reply += "\n" + m.err.Error()
	} else {
		b.reply, cmd = h.applyDeckBatch(b)
	}
	return tea.Batch(cmd, h.finishDeck(deckResult{Reply: strings.TrimSpace(b.reply)}), h.startWatcherReload())
}
