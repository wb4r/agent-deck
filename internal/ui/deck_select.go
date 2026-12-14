package ui

import (
	"context"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/clipboard"
	"github.com/asheshgoplani/agent-deck/internal/tmux"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type deckLine struct {
	text, separator string
}
type deckSelection struct {
	x, y, width      int
	rows             []deckLine
	anchor, cursor   int
	dragging, active bool
	note             string
}
type deckCopied struct{ err error }

func (s *deckSelection) reset() {
	s.active, s.dragging, s.note = false, false, ""
}

func (s *deckSelection) mouse(m tea.MouseMsg) tea.Cmd {
	if len(s.rows) == 0 || s.width <= 0 {
		return nil
	}
	x, y := m.X-s.x, m.Y-s.y
	pos := min(max(y, 0), len(s.rows)-1)*s.width + min(max(x, 0), s.width-1)
	switch m.Action {
	case tea.MouseActionPress:
		s.reset()
		if m.Button == tea.MouseButtonLeft && x >= -7 && x < s.width && y >= 0 && y < len(s.rows) {
			s.anchor, s.cursor, s.dragging = pos, pos, true
		}
	case tea.MouseActionMotion, tea.MouseActionRelease:
		if !s.dragging {
			return nil
		}
		s.cursor = pos
		s.active = s.cursor != s.anchor
		if m.Action == tea.MouseActionRelease {
			s.dragging = false
			return s.copy()
		}
	}
	return nil
}

// Only message text participates. The labels, card, and dashboard behind
// the floating panel are never part of a multi-line clipboard selection.
func (s *deckSelection) bounds(i int) (int, int) {
	left, right := min(s.anchor, s.cursor), max(s.anchor, s.cursor)+1
	return max(0, left-i*s.width), min(ansi.StringWidth(s.rows[i].text), right-i*s.width)
}

func (s *deckSelection) text() string {
	if !s.active {
		return ""
	}
	var b strings.Builder
	first, last := min(s.anchor, s.cursor)/s.width, max(s.anchor, s.cursor)/s.width
	for i := first; i <= last && i < len(s.rows); i++ {
		a, z := s.bounds(i)
		if i > first {
			b.WriteString(s.rows[i].separator)
		}
		if a < z {
			b.WriteString(ansi.Cut(s.rows[i].text, a, z))
		}
	}
	return strings.Trim(b.String(), "\n")
}

func (s *deckSelection) copy() tea.Cmd {
	text := s.text()
	if text == "" {
		return nil
	}
	s.note = "Copying…"
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := clipboard.CopyContext(ctx, text, tmux.GetTerminalInfo().SupportsOSC52)
		return deckCopied{err}
	}
}

func (s *deckSelection) paint(lines []string) {
	if !s.active {
		return
	}
	mark := lipgloss.NewStyle().Background(ColorAccent).Foreground(ColorBg)
	for i, row := range s.rows {
		a, z := s.bounds(i)
		if a >= z {
			continue
		}
		line := lines[i]
		lines[i] = ansi.Cut(line, 0, 7+a) + mark.Render(ansi.Cut(row.text, a, z)) + ansi.Cut(line, 7+z, ansi.StringWidth(line))
	}
}

// Keep explicit newlines, but undo the card's soft wraps when copying.
func wrapDeckMessage(text string, width int) []deckLine {
	var rows []deckLine
	for _, line := range strings.Split(text, "\n") {
		rest := line
		for j, part := range strings.Split(ansi.Wrap(line, width, ""), "\n") {
			sep := "\n"
			if j > 0 {
				sep = ""
				if n := strings.Index(rest, part); n > 0 {
					sep = rest[:n]
					rest = rest[n:]
				}
			}
			rows = append(rows, deckLine{ansi.Strip(part), sep})
			rest = strings.TrimPrefix(rest, part)
		}
	}
	return rows
}
