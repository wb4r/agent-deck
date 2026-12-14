package ui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/agentpaths"
	"github.com/asheshgoplani/agent-deck/internal/atomicfile"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type deckImage struct {
	data []byte
	ext  string
}
type deckPaste struct {
	image deckImage
	text  tea.Msg
	err   error
}

func readDeckClipboard() tea.Msg {
	data, ext, err := session.ClipboardImageBytes()
	if err != nil {
		return deckPaste{err: err}
	}
	if len(data) == 0 {
		return deckPaste{text: textinput.Paste()}
	}
	return deckPaste{image: deckImage{data, ext}}
}

func (d *deckAssistant) paste(p deckPaste) tea.Cmd {
	d.pasting = false
	if !d.open {
		return nil
	}
	d.pasteError = ""
	switch {
	case p.err != nil:
		d.pasteError = p.err.Error()
	case p.text != nil:
		before := d.input.Value()
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(p.text)
		if before == d.input.Value() {
			d.pasteError = "No image or text found in clipboard"
		}
		return cmd
	case len(p.image.data) > 0:
		d.images = append(d.images, p.image)
	}
	return nil
}

func (d *deckAssistant) attachmentHint() string {
	switch {
	case d.pasting:
		return "Reading clipboard…"
	case d.pasteError != "":
		return d.pasteError
	case len(d.images) > 0:
		s := "image"
		if len(d.images) > 1 {
			s += "s"
		}
		return fmt.Sprintf("%d %s attached · Ctrl+X remove last · Enter send", len(d.images), s)
	}
	return ""
}

// Claude Code stream-json accepts an Anthropic user message on stdin.
func claudeDeckInput(prompt string, images []deckImage) []byte {
	blocks := make([]any, 0, len(images)+1)
	for _, img := range images {
		mime := "image/png"
		if img.ext == "jpg" {
			mime = "image/jpeg"
		}
		blocks = append(blocks, map[string]any{"type": "image", "source": map[string]string{"type": "base64", "media_type": mime, "data": base64.StdEncoding.EncodeToString(img.data)}})
	}
	blocks = append(blocks, map[string]string{"type": "text", "text": prompt})
	data, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": blocks}})
	return append(data, '\n')
}

func deckClaudeResult(data []byte) deckResult {
	for _, line := range strings.Split(string(data), "\n") {
		var ev struct {
			Type, Result string
			IsError      bool `json:"is_error"`
		}
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Type == "result" && !ev.IsError {
			return parseDeckAnswer(ev.Result)
		}
	}
	return deckResult{Reply: "Claude didn’t return an answer. Please try again."}
}

// saveDeckTrace keeps the commands, results and permission denials of the
// last Haiku turn, so a refusal can be explained afterwards.
func saveDeckTrace(profile string, data []byte) {
	root, err := agentpaths.DataDir()
	if err != nil || profile == "" {
		return
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		var ev struct {
			Type    string
			Message struct {
				Content []struct {
					Type    string
					Input   struct{ Command string }
					Content json.RawMessage
				}
			}
			Result            string
			PermissionDenials json.RawMessage `json:"permission_denials"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		for _, c := range ev.Message.Content {
			switch c.Type {
			case "tool_use":
				lines = append(lines, "$ "+c.Input.Command)
			case "tool_result":
				lines = append(lines, truncateDisplay(strings.ReplaceAll(string(c.Content), "\\n", " "), 400, "…"))
			}
		}
		if ev.Type == "result" {
			lines = append(lines, "denials: "+string(ev.PermissionDenials), "reply: "+ev.Result)
		}
	}
	path := filepath.Join(root, "deck-trace-"+filepath.Base(profile)+".log")
	_ = atomicfile.ReplacePrivate(path, []byte(time.Now().Format(time.RFC3339)+"\n"+strings.Join(lines, "\n")+"\n"))
}

func deckFiles(dir string, images []deckImage) ([]string, error) {
	var args []string
	for i, img := range images {
		path := filepath.Join(dir, fmt.Sprintf("image-%d.%s", i+1, img.ext))
		if err := os.WriteFile(path, img.data, 0600); err != nil {
			return nil, err
		}
		args = append(args, "--file", path)
	}
	return args, nil
}
