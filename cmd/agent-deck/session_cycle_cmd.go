package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/tmux"
	"github.com/asheshgoplani/agent-deck/internal/ui"
)

// handleSessionCycle switches a tmux client to the next or previous running
// session in dashboard order. Bound to Ctrl+Down / Ctrl+Up inside sessions.
func handleSessionCycle(profile string, args []string) {
	fs := flag.NewFlagSet("session cycle", flag.ExitOnError)
	client := fs.String("client", "", "tmux client to switch (default: the most recent)")
	dryRun := fs.Bool("dry-run", false, "Print the order and the target; switch nothing")
	fs.Usage = func() {
		fmt.Println("Usage: agent-deck session cycle <next|prev> <current-tmux-session> [--client <name>]")
		fmt.Println()
		fmt.Println("Switch to the neighbouring running session in dashboard order (Ctrl+Down / Ctrl+Up inside a session).")
	}
	if err := parseCLIFlags(fs, normalizeArgs(fs, args)); err != nil {
		exitCLI(1)
	}
	if fs.NArg() != 2 || (fs.Arg(0) != "next" && fs.Arg(0) != "prev") {
		fs.Usage()
		exitCLI(1)
	}
	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		exitCLI(1)
	}
	instances, groups, err := storage.LoadWithGroups()
	if err != nil {
		exitCLI(1)
	}
	hidden := ui.DeckHiddenGroups(session.GetEffectiveProfile(profile))
	isHidden := func(path string) bool {
		for p := range hidden {
			if path == p || strings.HasPrefix(path, p+"/") {
				return true
			}
		}
		return false
	}
	tree := session.NewGroupTreeWithGroups(instances, groups)
	type stop struct{ tmuxName, id string }
	var order []stop
	cur := -1
	for _, g := range tree.GroupList {
		if isHidden(g.Path) {
			continue
		}
		for _, inst := range g.Sessions {
			ts := inst.GetTmuxSession()
			if inst.IsArchived() || ts == nil || ts.TmuxName() == "" || !ts.Exists() {
				continue
			}
			if ts.TmuxName() == fs.Arg(1) {
				cur = len(order)
			}
			order = append(order, stop{ts.TmuxName(), inst.ID})
		}
	}
	if len(order) < 2 {
		return
	}
	next := 0
	if cur >= 0 {
		step := 1
		if fs.Arg(0) == "prev" {
			step = len(order) - 1
		}
		next = (cur + step) % len(order)
	}
	if *dryRun {
		for i, o := range order {
			mark := "  "
			if i == next {
				mark = "→ "
			} else if i == cur {
				mark = "* "
			}
			fmt.Println(mark + o.tmuxName)
		}
		return
	}
	if err := tmux.SwitchClientTo(*client, order[next].tmuxName, order[next].id); err != nil {
		exitCLI(1)
	}
	// Move the dashboard's cursor along, so it is on this session after detach.
	if db := storage.GetDB(); db != nil {
		_ = routeFocus(db, instances, order[next].id, time.Now().UnixNano(), false, nil, nil)
	}
}
