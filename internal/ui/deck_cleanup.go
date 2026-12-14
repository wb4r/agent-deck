package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/agentpaths"
	"github.com/asheshgoplani/agent-deck/internal/atomicfile"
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
		err = atomicfile.ReplacePrivate(h.deck.prefPath, data)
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

// Only complete imperatives consisting entirely of named chats qualify.
// Questions, conditions, prose and mixed actions go to the selected model.
var (
	deckChatVerb = regexp.MustCompile(`(?i)^(delete|remove|archive) +(.+)$`)
	deckChatAnd  = regexp.MustCompile(`(?i) +and +`)
	deckChatName = regexp.MustCompile(`(?i)^(?:chat|session) +(?:(?:known as|named|called) +)?([\pL\pN_-]+|"[^"]+")$`)
)

func directDeckChats(q string) deckResult {
	m := deckChatVerb.FindStringSubmatch(q)
	if m == nil {
		return deckResult{}
	}
	r := deckResult{Action: strings.ToLower(m[1])}
	if r.Action == "remove" {
		r.Action = "delete"
	}
	for _, part := range deckChatAnd.Split(m[2], -1) {
		name := deckChatName.FindStringSubmatch(part)
		if name == nil {
			return deckResult{}
		}
		r.Sessions = append(r.Sessions, strings.Trim(name[1], `"`))
	}
	return r
}

type deckPlan struct {
	Action             string
	Paths, IDs, Titles []string
}

func (p *deckPlan) addSession(inst *session.Instance, title string) error {
	if inst.ID == "" || strings.HasPrefix(inst.ID, "-") || slices.Contains(p.IDs, inst.ID) {
		return fmt.Errorf("choose distinct chats")
	}
	if inst.GetStatusThreadSafe() == session.StatusRunning {
		return fmt.Errorf("%s is working. Try hiding its group instead", title)
	}
	p.IDs = append(p.IDs, inst.ID)
	p.Titles = append(p.Titles, title)
	return nil
}

// Session plans never populate Paths. Removing even the last chat in a
// group must not remove the group or change its visibility.
func deckChatPlan(tree *session.GroupTree, action string, titles []string, in string) (deckPlan, error) {
	p := deckPlan{Action: action}
	if tree == nil || len(titles) == 0 || action != "delete" && action != "archive" {
		return p, fmt.Errorf("specify the chats to archive or delete")
	}
	for _, title := range titles {
		var match *session.Instance
		if strings.TrimSpace(title) == "" || title == "*" {
			return p, fmt.Errorf("specify each chat title")
		}
		for _, g := range tree.GroupList {
			if in != "" && g.Path != in {
				continue
			}
			for _, i := range g.Sessions {
				if !strings.EqualFold(i.GetTitleThreadSafe(), title) {
					continue
				}
				if match != nil {
					return p, fmt.Errorf("which group contains the chat %q?", title)
				}
				match = i
			}
		}
		if match == nil {
			return p, fmt.Errorf("couldn’t find a chat named %q", title)
		}
		if action == "archive" && match.IsArchived() {
			return p, fmt.Errorf("%s is already archived", title)
		}
		if err := p.addSession(match, match.GetTitleThreadSafe()); err != nil {
			return p, err
		}
	}
	return p, nil
}

// The user may return to the dashboard and edit sessions during inference.
// A new chat with an old title or a new member of a group is not a target.
func (p deckPlan) matchesSnapshot(snapshot []deckGroup) bool {
	if snapshot == nil {
		return true
	}
	ids := map[string]string{}
	groups := map[string]bool{}
	for _, g := range snapshot {
		groups[g.Path] = true
		for _, i := range g.Sessions {
			if len(p.Paths) == 0 {
				ids[i.id] = i.Title
			} else if slices.Contains(p.Paths, g.Path) && !(p.Action == "archive" && i.Archived) {
				ids[i.id] = g.Path + " / " + i.Title
			}
		}
	}
	if len(p.Paths) > 0 && len(ids) != len(p.IDs) {
		return false
	}
	for _, path := range p.Paths {
		if !groups[path] {
			return false
		}
	}
	for n, id := range p.IDs {
		if name, ok := ids[id]; !ok || name != p.Titles[n] {
			return false
		}
	}
	return true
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
		if action == "delete" && path == session.DefaultGroupPath {
			return p, fmt.Errorf("the default group cannot be removed. Specify individual chats instead")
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
			if err := p.addSession(inst, path+" / "+inst.GetTitleThreadSafe()); err != nil {
				return p, err
			}
		}
	}
	return p, nil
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
	var b deckBatch
	seen := map[string]bool{}
	sessionIDs := map[string]bool{}
	for _, a := range r.Actions {
		a.Action = strings.ToLower(strings.TrimSpace(a.Action))
		switch a.Action {
		case "answer":
			b.reply = strings.TrimSpace(b.reply + " " + a.Reply)
			continue
		case "hide", "show", "archive", "delete":
			var p deckPlan
			var err error
			if len(a.Sessions) > 0 {
				if len(a.Groups) > 0 || a.Target != "" {
					return "Use separate actions for chats and groups.", nil
				}
				p, err = deckChatPlan(h.groupTree, a.Action, a.Sessions, a.In)
			} else {
				if a.In != "" || a.Target != "" {
					return "Which groups or chats do you mean?", nil
				}
				p, err = deckPlanFor(h.groupTree, a.Action, a.Groups)
			}
			if err != nil {
				return err.Error(), nil
			}
			if a.Action == "archive" || a.Action == "delete" {
				if !p.matchesSnapshot(h.deck.snapshot) {
					return "Those chats changed while I was working. Nothing was changed.", nil
				}
				for _, path := range p.Paths {
					if seen[path] {
						return "Which operation should I use for " + path + "?", nil
					}
					seen[path] = true
				}
				for n, id := range p.IDs {
					if sessionIDs[id] {
						return "Which operation should I use for " + p.Titles[n] + "?", nil
					}
					sessionIDs[id] = true
				}
				b.cleanup = append(b.cleanup, p)
				continue
			}
		case "theme":
			if deckTheme(a.Target) == "" {
				return "Which theme would you like?", nil
			}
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
		default:
			return "I can't apply that operation yet.", nil
		}
		b.steps = append(b.steps, a)
	}
	if len(b.cleanup) > 0 {
		return "", h.startDeckCleanup(b)
	}
	return h.applyDeckBatch(b)
}

func (h *Home) applyDeckBatch(b deckBatch) (string, tea.Cmd) {
	lines := []string{b.reply}
	var cmds []tea.Cmd
	for _, step := range b.steps {
		line, cmd := h.applyDeckStep(step)
		lines = append(lines, line)
		cmds = append(cmds, cmd)
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), tea.Batch(cmds...)
}

func (h *Home) startDeckCleanup(b deckBatch) tea.Cmd {
	d := &h.deck
	d.busy = true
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
		labels := p.Titles
		if len(p.Paths) > 0 {
			labels = p.Paths
			h.deckHide(p.Paths, p.Action == "archive")
		}
		b.reply += "\n" + verb + " " + strings.Join(labels, ", ") + "."
	}
	var cmd tea.Cmd
	if m.err != nil {
		b.reply += "\n" + m.err.Error()
	} else {
		b.reply, cmd = h.applyDeckBatch(b)
	}
	return tea.Batch(cmd, h.finishDeck(deckResult{Reply: strings.TrimSpace(b.reply)}), h.startWatcherReload())
}
