package ui

import (
	"github.com/asheshgoplani/agent-deck/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestCodexAccountPicker(t *testing.T) {
	p := NewYoloOptionsPanel("Codex", "YOLO")
	p.setAccounts([]string{"one", "two"})
	p.Focus()
	if p.AtBottom() || p.account() != "" {
		t.Fatal("expected default account")
	}
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	for _, want := range []string{"one", "two", "", "one"} {
		p.Update(tea.KeyMsg{Type: tea.KeyRight})
		if !p.AtBottom() || p.account() != want || p.GetYoloMode() || !strings.Contains(p.View(), "Account") {
			t.Fatalf("expected %q, got %s", want, p.View())
		}
	}
	p.setAccounts(nil)
	if p.account() != "" || !p.AtBottom() || !p.AtTop() || strings.Contains(p.View(), "Account") {
		t.Fatal("stale local accounts")
	}
}

func TestCodexAccountPickerDialog(t *testing.T) {
	cfg := withAccountsConfig(t, "claudeOnly")
	cfg.Profiles["work"] = session.ProfileSettings{Codex: session.ProfileCodexSettings{ConfigDir: t.TempDir()}}
	if err := session.SaveUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	session.ClearUserConfigCache()
	d := NewNewDialog()
	d.SetDefaultTool("codex")
	d.SetSize(120, 50)
	d.ShowInGroup("projects", "Projects", "/tmp", nil, "")
	p := d.codexOptions
	if len(p.accounts) != 1 || p.accounts[0] != "work" {
		t.Fatalf("unexpected slots %v", p.accounts)
	}
	p.FocusLast()
	p.Update(tea.KeyMsg{Type: tea.KeyRight})
	got, err := resolveCreateAccount(p.account(), "codex", "codex", false, "projects", nil)
	if err != nil || got != "work" {
		t.Fatalf("account %q, error %v", got, err)
	}
	d.sandboxEnabled = true
	if p.account() != "" || p.hasAccounts() {
		t.Fatal("local slot exposed in sandbox")
	}
	d.Hide()
	d.ShowInGroup("projects", "Projects", "/tmp", nil, "")
	if p.account() != "" {
		t.Fatal("account persisted across new sessions")
	}
}
