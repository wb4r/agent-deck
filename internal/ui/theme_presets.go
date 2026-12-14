package ui

import (
	"github.com/charmbracelet/lipgloss"
	"strings"
)

// Dashboard adaptations of familiar terminal color schemes.
const deckPink = "#FF6596"

var presetColors = map[string]map[string]string{
	"dracula": {
		"bg": "#282A36", "surface": "#343746", "border": "#6272A4", "text": "#F8F8F2",
		"text_dim": "#B4BBD5", "accent": "#BD93F9", "purple": "#FF79C6", "cyan": "#8BE9FD",
		"green": "#50FA7B", "yellow": "#F1FA8C", "orange": "#FFB86C", "red": "#FF5555",
		"comment": "#97A4CC", "brand_running": "#50FA7B", "brand_waiting": "#F1FA8C", "brand_idle": "#B4BBD5",
	},
	"tokyo-night": {
		"bg": "#16161E", "surface": "#1A1B26", "border": "#414868", "text": "#C0CAF5",
		"text_dim": "#A9B1D6", "accent": "#7AA2F7", "purple": "#BB9AF7", "cyan": "#7DCFFF",
		"green": "#9ECE6A", "yellow": "#E0AF68", "orange": "#FF9E64", "red": "#F7768E",
		"comment": "#8994BD", "brand_running": "#9ECE6A", "brand_waiting": "#E0AF68", "brand_idle": "#A9B1D6",
	},
	"gruvbox": {
		"bg": "#282828", "surface": "#3C3836", "border": "#665C54", "text": "#EBDBB2",
		"text_dim": "#BDAE93", "accent": "#FABD2F", "purple": "#D3869B", "cyan": "#83A598",
		"green": "#B8BB26", "yellow": "#FE8019", "orange": "#FFA657", "red": "#FB4934",
		"comment": "#A89984", "brand_running": "#B8BB26", "brand_waiting": "#FE8019", "brand_idle": "#BDAE93",
	},
	"catppuccin-mocha": {
		"bg": "#1E1E2E", "surface": "#313244", "border": "#585B70", "text": "#CDD6F4",
		"text_dim": "#BAC2DE", "accent": "#F5C2E7", "purple": "#CBA6F7", "cyan": "#89DCEB",
		"green": "#A6E3A1", "yellow": "#F9E2AF", "orange": "#FAB387", "red": "#F38BA8",
		"comment": "#9399B2", "brand_running": "#A6E3A1", "brand_waiting": "#F9E2AF", "brand_idle": "#BAC2DE",
	},
	"nord": {
		"bg": "#2E3440", "surface": "#3B4252", "border": "#4C566A", "text": "#ECEFF4",
		"text_dim": "#D8DEE9", "accent": "#88C0D0", "purple": "#B48EAD", "cyan": "#8FBCBB",
		"green": "#A3BE8C", "yellow": "#EBCB8B", "orange": "#D08770", "red": "#E88B96",
		"comment": "#A7B4CA", "brand_running": "#A3BE8C", "brand_waiting": "#EBCB8B", "brand_idle": "#D8DEE9",
	},
	"codex-pink": {
		"bg": "#1D1D21", "surface": "#303036", "border": "#48484F", "text": "#F1EFF2",
		"text_dim": "#B9B6C0", "accent": deckPink, "purple": "#C2B5E3", "cyan": "#93C7D8",
		"green": "#91D0A5", "yellow": "#EAC67F", "orange": "#E6A579", "red": "#FF796F",
		"comment": "#9D9BA6", "brand_running": "#91D0A5", "brand_waiting": "#EAC67F", "brand_idle": "#B9B6C0",
	},
	"amoled": {
		"bg": "#000000", "surface": "#101010", "border": "#404040", "text": "#FFFFFF",
		"text_dim": "#BDBDBD", "accent": "#00E5FF", "purple": "#D8A2FF", "cyan": "#49E8DA",
		"green": "#52F596", "yellow": "#FFE266", "orange": "#FFAB62", "red": "#FF627F",
		"comment": "#999999", "brand_running": "#52F596", "brand_waiting": "#FFE266", "brand_idle": "#BDBDBD",
	},
}

func themeSwatches() string {
	var b strings.Builder
	for _, color := range []lipgloss.Color{ColorAccent, ColorPurple, ColorCyan, ColorGreen, ColorYellow, ColorOrange, ColorRed} {
		b.WriteString(lipgloss.NewStyle().Foreground(color).Render("■"))
	}
	return b.String()
}
