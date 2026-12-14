package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// YoloOptionsPanel is a UI panel for YOLO/dangerous mode options.
// Used for Gemini and Codex in NewDialog, matching ClaudeOptionsPanel's visual style.
type YoloOptionsPanel struct {
	toolName       string // "Gemini" or "Codex"
	label          string // Checkbox label text
	yoloMode       bool
	focused        bool
	accounts       []string
	accountCursor  int
	accountFocused bool
	localOnly      func() bool
}

// NewYoloOptionsPanel creates a new options panel for a tool with a single YOLO checkbox.
func NewYoloOptionsPanel(toolName, label string) *YoloOptionsPanel {
	return &YoloOptionsPanel{
		toolName: toolName,
		label:    label,
	}
}

// SetDefaults applies default value from config.
func (p *YoloOptionsPanel) SetDefaults(yoloMode bool) {
	p.yoloMode = yoloMode
}

func (p *YoloOptionsPanel) setAccounts(names []string) {
	p.accounts = names
	p.accountCursor = 0
	p.accountFocused = false
}
func (p *YoloOptionsPanel) hasAccounts() bool {
	return len(p.accounts) > 0 && (p.localOnly == nil || p.localOnly())
}
func (p *YoloOptionsPanel) account() string {
	if !p.hasAccounts() || p.accountCursor == 0 {
		return ""
	}
	return p.accounts[p.accountCursor-1]
}

// Focus sets focus to this panel.
func (p *YoloOptionsPanel) Focus() {
	p.focused = true
	p.accountFocused = false
}

// Blur removes focus from this panel.
func (p *YoloOptionsPanel) Blur() {
	p.focused = false
}

// IsFocused returns true if the panel has focus.
func (p *YoloOptionsPanel) IsFocused() bool {
	return p.focused
}

// GetYoloMode returns the current YOLO mode state.
func (p *YoloOptionsPanel) GetYoloMode() bool {
	return p.yoloMode
}

func (p *YoloOptionsPanel) AtTop() bool    { return !p.hasAccounts() || !p.accountFocused }
func (p *YoloOptionsPanel) AtBottom() bool { return !p.hasAccounts() || p.accountFocused }
func (p *YoloOptionsPanel) FocusLast() {
	p.focused = true
	p.accountFocused = p.hasAccounts()
}
func (p *YoloOptionsPanel) FocusedLine() int {
	if !p.focused {
		return -1
	}
	if !p.AtTop() {
		return 3
	}
	return 1
}

// Update handles key events.
func (p *YoloOptionsPanel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if p.focused && p.hasAccounts() {
			switch msg.String() {
			case "tab", "down":
				p.accountFocused = true
				return nil
			case "shift+tab", "up":
				p.accountFocused = false
				return nil
			}
			if p.accountFocused {
				n := len(p.accounts) + 1
				switch msg.String() {
				case "left":
					p.accountCursor = (p.accountCursor + n - 1) % n
				case "right", " ":
					p.accountCursor = (p.accountCursor + 1) % n
				}
				return nil
			}
		}
		switch msg.String() {
		case " ", "y":
			p.yoloMode = !p.yoloMode
			return nil
		}
	}
	return nil
}

// View renders the options panel matching ClaudeOptionsPanel's visual style.
func (p *YoloOptionsPanel) View() string {
	headerStyle := lipgloss.NewStyle().Foreground(ColorComment)

	var content string
	content += headerStyle.Render("─ "+p.toolName+" Options ─") + "\n"
	content += renderCheckboxLine(p.label, p.yoloMode, p.focused && p.AtTop())
	if p.hasAccounts() {
		label := "    Account:"
		if p.focused && p.accountFocused {
			label = lipgloss.NewStyle().Foreground(ColorAccent).Bold(true).Render("  ▶ Account:")
		}
		content += "\n" + label + "\n    " + renderLabelPills(append([]string{"Default"}, p.accounts...), p.accountCursor)
	}
	return content
}
