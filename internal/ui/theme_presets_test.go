package ui

import (
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestThemePresetPicker(t *testing.T) {
	withAccountsConfig(t)
	withThemeOverrides(t, ThemeDark, nil)
	panel := NewSettingsPanel()
	panel.visible = true
	panel.selectedTheme = 2
	seen := map[string]bool{}
	for _, want := range []string{"dracula", "tokyo-night", "gruvbox", "catppuccin-mocha", "nord", "amoled", "codex-pink"} {
		_, _, save := panel.Update(tea.KeyMsg{Type: tea.KeyRight})
		cfg := panel.GetConfig()
		if !save || cfg.Theme != want {
			t.Fatalf("wanted %s, got %s", want, cfg.Theme)
		}
		if err := session.SaveUserConfig(cfg); err != nil {
			t.Fatal(err)
		}
		session.ClearUserConfigCache()
		if session.GetTheme() != want {
			t.Fatalf("lost %s on reload", want)
		}
		InitTheme(session.GetTheme())
		if seen[string(ColorBg)] || ColorBg == ColorText {
			t.Fatalf("invalid palette %s", want)
		}
		seen[string(ColorBg)] = true
		panel.LoadConfig(cfg)
	}
}
