package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/asheshgoplani/agent-deck/internal/recall/reader"
	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/termtext"
)

type deckImportQuery struct {
	title, tool string
	ask         bool
}
type deckChatMatch struct {
	title, tool, cwd, id, root, account string
}

var (
	deckImportVerb        = regexp.MustCompile(`(?i)^(?:(?:decker[, ]+|please |can you |could you |would you |are you able to )+)?(bring|import|pull|move|copy|add|resume) +(.+)$`)
	deckImportTarget      = regexp.MustCompile(`(?i)^(?:(?:the|a|my|an|existing|saved) +)*(?:(claude(?: code)?|codex) +)?(?:(chats?|conversations?|sessions?)\b *(?:(?:called|named|known as|titled) +)?)?(.*)$`)
	deckImportDestination = regexp.MustCompile(`(?i) +(?:over )?(?:here|(?:in|into|to|on) +(?:the +)?(?:agent[ -]?)?deck(?:er)?)(?: +please)?[.!?]*$`)
	deckImportExample     = regexp.MustCompile(`(?i)\b(?:for example[, ]+)?(?:there(?:'s| is) +)?(?:a |an |my )?((?:(?:claude(?: code)?|codex) +)?(?:chat|session|conversation) +.+?)(?: +or something similar|[.?]|$)`)
	deckImportFollowup    = regexp.MustCompile(`(?i)^(?:yes[, ]+)?(?:(?:bring|import|copy|add|pull) (?:it|that|that one)(?: here| into deck)?|yes|do it)(?: please)?[.!]?[ ]*$`)
)

func parseDeckImport(q string) (deckImportQuery, bool) {
	var r deckImportQuery
	q = strings.Join(strings.Fields(q), " ")
	m := deckImportVerb.FindStringSubmatch(q)
	if m == nil {
		return r, false
	}
	target := m[2]
	r.ask = strings.HasPrefix(strings.ToLower(q), "are you able to ") || strings.Contains(q, "?")
	if r.ask {
		if ex := deckImportExample.FindStringSubmatch(q); ex != nil {
			target = ex[1]
		}
	}
	withoutDest := deckImportDestination.ReplaceAllString(target, "")
	parts := deckImportTarget.FindStringSubmatch(withoutDest)
	if parts == nil || (withoutDest == target && parts[1] == "" && parts[2] == "" && !strings.EqualFold(m[1], "import")) {
		return r, false
	}
	r.tool = strings.TrimSuffix(strings.ToLower(parts[1]), " code")
	r.title = strings.Trim(parts[3], " .!?\"'“”✳")
	if strings.EqualFold(r.title, "it") || strings.EqualFold(r.title, "that") {
		return r, false
	}
	return r, true
}

// Discovery and native forks are local. A model response cannot launch an
// external conversation or supply a command, path or account.
func (h *Home) deckImportRequest(q string) tea.Cmd {
	if cmd := h.deckDiscovery(q); cmd != nil {
		return cmd
	}
	prior, storage := h.deck.importMatch, h.storage
	if prior != nil && deckImportFollowup.MatchString(q) {
		return func() tea.Msg { return prior.startCopy(storage) }
	}
	request, ok := parseDeckImport(q)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		if request.title == "" {
			return deckResult{Reply: "I can bring in a separate copy of a saved Claude or Codex chat. What’s its title?"}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		matches, err := findDeckChats(ctx, session.RecallRoots(), request)
		if err != nil {
			return deckResult{Reply: "I couldn’t finish searching saved chats."}
		}
		switch len(matches) {
		case 0:
			return deckResult{Reply: fmt.Sprintf("I couldn’t find a saved local chat named %q.", request.title)}
		case 1:
			m := matches[0]
			if request.ask {
				return deckResult{Reply: fmt.Sprintf("I found %q. I can open an independent copy in Imported and leave the original untouched.", m.title), importMatch: &m}
			}
			return m.startCopy(storage)
		default:
			return deckResult{Reply: fmt.Sprintf("I found several chats named %q. Include the app or use the full conversation ID.", request.title)}
		}
	}
}

func (m deckChatMatch) startCopy(storage *session.Storage) deckResult {
	if storage == nil {
		return deckResult{Reply: "I couldn’t open the Deck session list."}
	}
	rows, groups, err := storage.LoadLite()
	if err != nil {
		return deckResult{Reply: "I couldn’t load the Deck session list."}
	}
	tree := session.NewGroupTreeWithGroups(nil, groups)
	group := tree.CreateGroup("Imported")
	order := 0
	for _, row := range rows {
		if row.ClaudeSessionID == m.id || row.CodexSessionID == m.id || row.GroupPath == group.Path && strings.EqualFold(row.Title, m.title) {
			return deckResult{Reply: fmt.Sprintf("%q is already in %s.", row.Title, row.GroupPath)}
		}
		if row.GroupPath == group.Path {
			order = max(order, row.Order+1)
		}
	}
	fork, err := m.newFork(group.Path)
	if err != nil {
		return deckResult{Reply: fmt.Sprintf("I couldn’t open a copy of %q. %v", m.title, err)}
	}
	fork.Order = order
	if err := fork.Start(); err != nil {
		return deckResult{Reply: fmt.Sprintf("I couldn’t start %q. %v", m.title, err)}
	}
	if err := storage.InsertSessionAndVerify(fork, tree); err != nil {
		_ = fork.KillAndWait()
		return deckResult{Reply: "I couldn’t save the new copy. The original is untouched."}
	}
	return deckResult{Reply: fmt.Sprintf("Opened an independent copy of %q in Imported.", m.title)}
}

// Never resume in place. A standalone CLI may still be writing the parent
// transcript, even if its window has been idle for hours.
func (m deckChatMatch) newFork(group string) (*session.Instance, error) {
	if !session.IsBareClaudeSessionUUID(m.id) || !filepath.IsAbs(m.cwd) {
		return nil, fmt.Errorf("invalid conversation metadata")
	}
	if st, err := os.Stat(m.cwd); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("the original working directory is unavailable")
	}
	src := session.NewInstanceWithGroupAndTool(m.title, m.cwd, group, m.tool)
	src.Command, src.Account = m.tool, m.account
	var home string
	switch m.tool {
	case reader.HarnessClaude:
		src.ClaudeSessionID = m.id
		session.MarkClaudeSessionIDVerified(src)
		home = session.GetClaudeConfigDirForInstance(src)
	case reader.HarnessCodex:
		src.CodexSessionID = m.id
		home = src.ResolvedCodexHome()
	default:
		return nil, fmt.Errorf("unknown chat provider")
	}
	from, e1 := os.Stat(m.root)
	to, e2 := os.Stat(home)
	if e1 != nil || e2 != nil || !os.SameFile(from, to) {
		return nil, fmt.Errorf("the original account is unavailable")
	}
	fork, _, err := src.CreateForkedInstanceForTool(m.title, group, nil)
	if err != nil {
		return nil, err
	}
	fork.TitleLocked = true
	return fork, nil
}

// Only retain title and working directory. No messages go to Decker.
type deckImportMetadata struct {
	title, cwd string
	custom     bool
}

func (m *deckImportMetadata) Session(s reader.Session) {
	if m.cwd == "" {
		m.cwd = s.CWD
	}
	if s.Title != "" && (!m.custom || s.TitleSrc == "custom-title") {
		m.title = s.Title
		m.custom = s.TitleSrc == "custom-title"
	}
}
func (*deckImportMetadata) Msg(reader.Msg) error           { return nil }
func (*deckImportMetadata) ToolCall(reader.ToolCall) error { return nil }
func (*deckImportMetadata) Usage(reader.Usage) error       { return nil }
func (*deckImportMetadata) Count(reader.Counter, int64)    {}

func findDeckChats(ctx context.Context, roots []reader.Root, q deckImportQuery) ([]deckChatMatch, error) {
	var matches []deckChatMatch
	seen := map[string]bool{}
	cfg, _ := session.LoadUserConfig()
	add := func(root reader.Root, id, title, cwd string) {
		title = strings.TrimSpace(termtext.Clean(title))
		if !session.IsBareClaudeSessionUUID(id) || !filepath.IsAbs(cwd) || seen[id] || !(strings.EqualFold(title, q.title) || id == q.title) {
			return
		}
		account := root.Profile
		if root.Harness == reader.HarnessClaude && cfg.GetProfileClaudeConfigDir(account) == "" {
			account = ""
		}
		if title == "" {
			title = id
		}
		matches = append(matches, deckChatMatch{title, root.Harness, cwd, id, root.Dir, account})
		seen[id] = true
	}
	// Claude's live name is often newer than the transcript title. Check
	// the tiny per-process records before walking any transcript trees.
	for _, root := range roots {
		if root.Harness != reader.HarnessClaude || q.tool != "" && q.tool != root.Harness {
			continue
		}
		entries, _ := os.ReadDir(filepath.Join(root.Dir, "sessions"))
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) != ".json" || !entry.Type().IsRegular() {
				continue
			}
			var info struct{ Name, NameSource, Cwd, SessionID string }
			data, err := os.ReadFile(filepath.Join(root.Dir, "sessions", entry.Name()))
			if err != nil || json.Unmarshal(data, &info) != nil || info.NameSource == "derived" || !session.IsBareClaudeSessionUUID(info.SessionID) {
				continue
			}
			path := filepath.Join(root.Dir, "projects", session.ConvertToClaudeDirName(info.Cwd), info.SessionID+".jsonl")
			if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
				add(root, info.SessionID, info.Name, info.Cwd)
			}
		}
	}
	if len(matches) > 0 {
		return matches, nil
	}
	for _, root := range roots {
		if q.tool != "" && q.tool != root.Harness {
			continue
		}
		var rd reader.Reader
		switch root.Harness {
		case reader.HarnessClaude:
			rd = reader.Claude{}
		case reader.HarnessCodex:
			rd = reader.Codex{}
		default:
			continue
		}
		root.Confine = root.Dir
		err := rd.Discover(ctx, []reader.Root{root}, func(ref reader.SourceRef) error {
			if ref.IsSidechain || seen[ref.NativeID] || !session.IsBareClaudeSessionUUID(ref.NativeID) {
				return nil
			}
			meta := &deckImportMetadata{}
			_, _ = rd.Ingest(ctx, ref, 0, meta, reader.NewRecordBudget(time.Second, 256<<10))
			// Claude appends renames at the end of long sessions.
			if root.Harness == "claude" && ref.Size > 256<<10 {
				_, _ = rd.Ingest(ctx, ref, ref.Size-(256<<10), meta, reader.NewRecordBudget(time.Second, 256<<10))
			}
			if root.Harness == "codex" && session.CodexRolloutIsChildThread(ref.Path) {
				return nil
			}
			add(root, ref.NativeID, meta.title, meta.cwd)
			return ctx.Err()
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return matches, ctx.Err()
}
