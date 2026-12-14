package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/recall/reader"
	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/termtext"
)

type openClaudeRecord struct {
	PID                                    int
	ProcStart                              json.RawMessage
	SessionID, Cwd, Name, Kind, Entrypoint string
}

func (r openClaudeRecord) external() bool {
	if r.PID <= 0 || (r.Kind != "" && r.Kind != "interactive") || (r.Entrypoint != "" && r.Entrypoint != "cli") {
		return false
	}
	pid := strconv.Itoa(r.PID)
	if runtime.GOOS != "linux" {
		out, err := exec.Command("ps", "-p", pid, "-o", "comm=").Output()
		return err == nil && strings.Contains(strings.ToLower(string(out)), "claude")
	}
	proc := filepath.Join("/proc", pid)
	b, err := os.ReadFile(filepath.Join(proc, "stat"))
	if err != nil {
		return false
	}
	// Fields after the process name start at field 3. Compare start time
	// (field 22) so that a recycled PID cannot resurrect a stale chat.
	fields := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" {
		return false
	}
	if start := strings.Trim(string(r.ProcStart), "\""); start != "" && start != "null" && start != fields[19] {
		return false
	}
	env, _ := os.ReadFile(filepath.Join(proc, "environ"))
	return !bytes.Contains(append([]byte{0}, env...), []byte("\x00AGENTDECK_INSTANCE_ID="))
}

func openClaudeChats(roots []reader.Root, seen map[string]bool) []deckChatMatch {
	var matches []deckChatMatch
	cfg, _ := session.LoadUserConfig()
	for _, root := range roots {
		if root.Harness != reader.HarnessClaude {
			continue
		}
		dir := filepath.Join(root.Dir, "sessions")
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			var r openClaudeRecord
			if err != nil || json.Unmarshal(data, &r) != nil || seen[r.SessionID] || !session.IsBareClaudeSessionUUID(r.SessionID) || !filepath.IsAbs(r.Cwd) || !r.external() {
				continue
			}
			title := strings.Join(strings.Fields(termtext.Clean(r.Name)), " ")
			if title == "" {
				title = filepath.Base(r.Cwd) + " · " + r.SessionID[:8]
			}
			account := root.Profile
			if cfg == nil || cfg.GetProfileClaudeConfigDir(account) == "" {
				account = ""
			}
			matches = append(matches, deckChatMatch{title, root.Harness, r.Cwd, r.SessionID, root.Dir, account})
			seen[r.SessionID] = true
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].title == matches[j].title {
			return matches[i].id < matches[j].id
		}
		return strings.ToLower(matches[i].title) < strings.ToLower(matches[j].title)
	})
	return matches
}

// recentClaudeChats lists the newest saved Claude conversations, as
// claude --resume would, leaving out those already in Deck.
func recentClaudeChats(ctx context.Context, roots []reader.Root, seen map[string]bool, offset, limit int) ([]deckChatMatch, []time.Duration, bool) {
	type candidate struct {
		root reader.Root
		ref  reader.SourceRef
	}
	var all []candidate
	cfg, _ := session.LoadUserConfig()
	for _, root := range roots {
		if root.Harness != reader.HarnessClaude {
			continue
		}
		root.Confine = root.Dir
		_ = reader.Claude{}.Discover(ctx, []reader.Root{root}, func(ref reader.SourceRef) error {
			if !ref.IsSidechain && ref.Size > 0 && !seen[ref.NativeID] && session.IsBareClaudeSessionUUID(ref.NativeID) {
				all = append(all, candidate{root, ref})
			}
			return ctx.Err()
		})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ref.MtimeNS > all[j].ref.MtimeNS })
	var out []deckChatMatch
	var ages []time.Duration
	skipped, more := 0, false
	for _, c := range all {
		if ctx.Err() != nil {
			break
		}
		if len(out) >= limit {
			more = true
			break
		}
		meta := &deckImportMetadata{}
		rd := reader.Claude{}
		_, _ = rd.Ingest(ctx, c.ref, 0, meta, reader.NewRecordBudget(time.Second, 256<<10))
		if c.ref.Size > 256<<10 {
			_, _ = rd.Ingest(ctx, c.ref, c.ref.Size-(256<<10), meta, reader.NewRecordBudget(time.Second, 256<<10))
		}
		if !filepath.IsAbs(meta.cwd) {
			continue
		}
		if skipped < offset {
			skipped++
			continue
		}
		title := strings.Join(strings.Fields(termtext.Clean(meta.title)), " ")
		if title == "" {
			title = filepath.Base(meta.cwd) + " · " + c.ref.NativeID[:8]
		}
		account := c.root.Profile
		if cfg == nil || cfg.GetProfileClaudeConfigDir(account) == "" {
			account = ""
		}
		out = append(out, deckChatMatch{title, reader.HarnessClaude, meta.cwd, c.ref.NativeID, c.root.Dir, account})
		ages = append(ages, time.Since(time.Unix(0, c.ref.MtimeNS)))
	}
	return out, ages, more
}

func deckAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}
