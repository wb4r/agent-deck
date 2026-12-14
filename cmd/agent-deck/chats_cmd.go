package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/ui"
)

func printChatsUsage() {
	fmt.Println("Usage: agent-deck chats <command> [options]")
	fmt.Println()
	fmt.Println("Claude chats that live outside Agent Deck.")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  open                      Chats running in a terminal window outside Deck")
	fmt.Println("  saved [--offset N]        Saved chats not open anywhere, newest first (the claude --resume history)")
	fmt.Println("  import <conversation-id>  Open an independent copy in the Imported group; the original is untouched")
	fmt.Println()
	fmt.Println("Every command accepts --json.")
}

func handleChats(profile string, args []string) {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printChatsUsage()
		return
	}
	fs := flag.NewFlagSet("chats "+args[0], flag.ExitOnError)
	jsonOutput := fs.Bool("json", false, "Output as JSON")
	offset := fs.Int("offset", 0, "saved: skip this many chats (for the next page)")
	limit := fs.Int("limit", 15, "saved: chats per page")
	fs.Usage = printChatsUsage
	if err := parseCLIFlags(fs, normalizeArgs(fs, args[1:])); err != nil {
		exitCLI(1)
	}
	out := NewCLIOutput(*jsonOutput, false)
	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		out.Error(fmt.Sprintf("failed to initialize storage: %v", err), ErrCodeNotFound)
		exitCLI(1)
	}
	switch args[0] {
	case "open", "saved":
		var chats []ui.DeckChat
		more := false
		if args[0] == "open" {
			chats = ui.DeckOpenChats(storage)
		} else {
			chats, more = ui.DeckSavedChats(storage, *offset, *limit)
		}
		if *jsonOutput {
			out.Print("", map[string]any{"chats": chats, "more": more, "offset": *offset})
			return
		}
		for i, c := range chats {
			line := fmt.Sprintf("%d. %s  [%s]  %s", *offset+i+1, c.Title, c.ID, c.Folder)
			if c.Age != "" {
				line += "  " + c.Age
			}
			fmt.Println(line)
		}
		if len(chats) == 0 {
			fmt.Println("No chats.")
		}
		if more {
			fmt.Printf("More: agent-deck chats saved --offset %d\n", *offset+len(chats))
		}
	case "import":
		if fs.NArg() != 1 {
			out.Error("chats import needs one conversation id", ErrCodeInvalidOperation)
			exitCLI(1)
		}
		reply, err := ui.DeckImportChat(storage, fs.Arg(0))
		if err != nil {
			out.Error(err.Error(), ErrCodeNotFound)
			exitCLI(1)
		}
		out.Success(reply, map[string]any{"result": reply})
	default:
		fmt.Fprintf(os.Stderr, "unknown chats command: %s\n", args[0])
		printChatsUsage()
		exitCLI(1)
	}
}
