package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/asheshgoplani/agent-deck/internal/session"
	"github.com/asheshgoplani/agent-deck/internal/ui"
)

func printDeckNotesUsage() {
	fmt.Println("Usage: agent-deck deck-notes <list|add|remove> [text|number]")
	fmt.Println()
	fmt.Println("Lasting preferences Decker (the dashboard assistant) follows, e.g. where temporary chats go.")
	fmt.Println()
	fmt.Println("  list               Show the notes")
	fmt.Println("  add <text>         Save a note")
	fmt.Println("  remove <number>    Delete a note")
}

func handleDeckNotes(profile string, args []string) {
	profile = session.GetEffectiveProfile(profile)
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		printDeckNotesUsage()
		return
	}
	notes := ui.DeckNotes(profile)
	switch args[0] {
	case "list":
		if len(notes) == 0 {
			fmt.Println("No notes.")
		}
		for i, n := range notes {
			fmt.Printf("%d. %s\n", i+1, n)
		}
		return
	case "add":
		text := strings.TrimSpace(strings.Join(args[1:], " "))
		if text == "" {
			printDeckNotesUsage()
			exitCLI(1)
		}
		notes = append(notes, text)
	case "remove", "rm":
		n, err := strconv.Atoi(strings.Join(args[1:], ""))
		if err != nil || n < 1 || n > len(notes) {
			fmt.Println("Error: give the number of an existing note")
			exitCLI(1)
		}
		notes = append(notes[:n-1], notes[n:]...)
	default:
		printDeckNotesUsage()
		exitCLI(1)
	}
	if err := ui.SaveDeckNotes(profile, notes); err != nil {
		fmt.Printf("Error: %v\n", err)
		exitCLI(1)
	}
	fmt.Printf("✓ %d note(s) saved\n", len(notes))
}
