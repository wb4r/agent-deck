package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/recall/reader"
	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/termtext"
	tea "github.com/charmbracelet/bubbletea"
)

var (
	openQuestion   = regexp.MustCompile(`(?i)\b(list|show|which|what|see|find|display|discover|available|how many|any|where)\b`)
	openScope      = regexp.MustCompile(`(?i)\b(open|live|outside|external|running|active|importable|import|elsewhere|other|available)\b`)
	openChat       = regexp.MustCompile(`(?i)\b(chats?|sessions?|conversations?|windows?|terminals?|claude)\b`)
	numberedImport = regexp.MustCompile(`(?i)^(?:please |can you |could you )*(?:import|bring|copy|pull|add)(?: in)?(?: the)?(?: chats?| sessions?)? (?:numbers? )?([#0-9]+(?:(?: *, *| +and +| +| *& *)#?[0-9]+)*)(?: here| into deck| into decker)?(?: please)?[.!?]*$`)
	numberToken    = regexp.MustCompile(`[0-9]+`)
	bareNumbers    = regexp.MustCompile(`(?i)^(?:(?:number|no\.?|#) *)?([0-9]+(?:(?: *, *| +and +| +| *& *)#?[0-9]+)*)(?: please)?[.!]?$`)
)

func wantsOpenClaude(q string) bool {
	s := strings.ToLower(q)
	return openQuestion.MatchString(s) && openChat.MatchString(s) && !strings.Contains(s, "codex") &&
		(openScope.MatchString(s) || strings.Contains(s, "claude") && strings.Contains(s, "list"))
}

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

func listDeckClaude(storage *session.Storage) tea.Cmd {
	return func() tea.Msg {
		if storage == nil {
			return deckResult{Reply: "I couldn’t read the Deck session list."}
		}
		rows, _, err := storage.LoadLite()
		if err != nil {
			return deckResult{Reply: "I couldn’t read the Deck session list."}
		}
		seen := map[string]bool{}
		for _, r := range rows {
			seen[r.ClaudeSessionID] = true
		}
		chats := openClaudeChats(session.RecallRoots(), seen)
		var b strings.Builder
		fmt.Fprintf(&b, "Open Claude chats outside Deck (%d)", len(chats))
		for i, m := range chats {
			fmt.Fprintf(&b, "\n%d. %s", i+1, m.title)
		}
		if len(chats) > 0 {
			b.WriteString("\nSay “import 1” or use several numbers. Originals stay open.")
		}
		return deckResult{Reply: b.String(), openChats: chats, listed: true}
	}
}

func routeDeckAnswer(r deckResult, imageOnly bool, lookup tea.Cmd, importer func([]int) deckResult, recent ...tea.Cmd) tea.Msg {
	if r.Action == "list_open_claude" || len(r.Actions) == 1 && r.Actions[0].Action == "list_open_claude" {
		return lookup()
	}
	for _, a := range append([]deckResult{r}, r.Actions...) {
		if a.Action == "list_recent_claude" && len(recent) > 0 {
			return recent[0]()
		}
	}
	if imageOnly {
		// Some vision providers echo the question instead of emitting the lookup.
		for _, line := range strings.Split(r.Reply, "\n") {
			question, _, _ := strings.Cut(line, "?")
			if wantsOpenClaude(question) {
				return lookup()
			}
		}
		if len(r.Actions) > 0 || r.Action != "" && r.Action != "answer" {
			return deckResult{Reply: "Type the change you want me to make."}
		}
	}
	// Imports start local processes, so they run here, off the UI thread.
	if r.Action != "" && r.Action != "answer" {
		r = deckResult{Actions: []deckResult{r}}
	}
	kept := r.Actions[:0:0]
	for _, a := range r.Actions {
		switch a.Action {
		case "import":
			kept = append(kept, deckResult{Action: "answer", Reply: importer(a.Numbers).Reply})
		case "list_open_claude", "list_recent_claude":
			kept = append(kept, deckResult{Action: "answer", Reply: "Ask “which Claude chats are open?” to see the list."})
		default:
			kept = append(kept, a)
		}
	}
	r.Actions = kept
	return r
}

// deckImporter copies entries of the last numbered list into Imported.
func (h *Home) deckImporter() func([]int) deckResult {
	list, storage := h.deck.openChats, h.storage
	return func(numbers []int) deckResult {
		if len(list) == 0 {
			return deckResult{Reply: "There’s no numbered list yet. Ask which Claude chats are open."}
		}
		var selected []deckChatMatch
		used := map[int]bool{}
		for _, i := range numbers {
			if i < 1 || i > len(list) {
				return deckResult{Reply: fmt.Sprintf("%d isn’t on the last list. Nothing imported.", i)}
			}
			if !used[i] {
				selected = append(selected, list[i-1])
				used[i] = true
			}
		}
		if len(selected) == 0 {
			return deckResult{Reply: "Which numbers should I import?"}
		}
		var replies []string
		for _, m := range selected {
			path := filepath.Join(m.root, "projects", session.ConvertToClaudeDirName(m.cwd), m.id+".jsonl")
			if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
				replies = append(replies, m.title+" has no saved history to copy yet.")
				continue
			}
			replies = append(replies, m.startCopy(storage).Reply)
		}
		return deckResult{Reply: strings.Join(replies, "\n")}
	}
}

func (h *Home) deckDiscovery(q string) tea.Cmd {
	storage := h.storage
	if wantsOpenClaude(q) {
		return listDeckClaude(storage)
	}
	parts := numberedImport.FindStringSubmatch(q)
	if parts == nil && h.deck.listedLast {
		// A bare "2" or "1 and 3" right after the list picks from it.
		parts = bareNumbers.FindStringSubmatch(q)
	}
	if parts == nil || len(h.deck.openChats) == 0 {
		return nil
	}
	var numbers []int
	for _, n := range numberToken.FindAllString(parts[1], -1) {
		i, err := strconv.Atoi(n)
		if err != nil {
			i = -1
		}
		numbers = append(numbers, i)
	}
	importer := h.deckImporter()
	return func() tea.Msg { return importer(numbers) }
}

// recentClaudeChats lists the newest saved Claude conversations, as
// claude --resume would, leaving out those already in Deck.
func recentClaudeChats(ctx context.Context, roots []reader.Root, seen map[string]bool, limit int) ([]deckChatMatch, []time.Duration) {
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
	for _, c := range all {
		if len(out) >= limit || ctx.Err() != nil {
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
	return out, ages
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

func listDeckRecent(storage *session.Storage) tea.Cmd {
	return func() tea.Msg {
		seen := map[string]bool{}
		if storage != nil {
			if rows, _, err := storage.LoadLite(); err == nil {
				for _, r := range rows {
					seen[r.ClaudeSessionID] = true
				}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		roots := session.RecallRoots()
		open := map[string]bool{}
		for _, m := range openClaudeChats(roots, map[string]bool{}) {
			open[m.id] = true
		}
		chats, ages := recentClaudeChats(ctx, roots, seen, 15)
		home, _ := os.UserHomeDir()
		var b strings.Builder
		fmt.Fprintf(&b, "Recent saved Claude chats, newest first (%d)", len(chats))
		for i, m := range chats {
			fmt.Fprintf(&b, "\n%d. %s  ·  %s", i+1, m.title, deckAge(ages[i]))
			if m.cwd != home {
				b.WriteString("  ·  " + filepath.Base(m.cwd))
			}
			if open[m.id] {
				b.WriteString("  ·  open")
			}
		}
		if len(chats) > 0 {
			b.WriteString("\nSay “import 3” or several numbers. Each opens as a copy in Imported.")
		}
		return deckResult{Reply: b.String(), openChats: chats, listed: true}
	}
}
