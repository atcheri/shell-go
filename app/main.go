package main

import (
	"log"
	"os"
	"strings"

	"github.com/chzyer/readline"
)

func main() {
	historyFile := os.Getenv("HISTFILE")
	if historyFile == "" {
		historyFile = "/tmp/.shell-go-history"
		os.Remove(historyFile)
	}

	shell := NewShell(os.Stdout, historyFile)

	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		HistoryFile:  historyFile,
		AutoComplete: shell.completer,
	})
	if err != nil {
		log.Fatalf("failed to create readline: %v", err)
	}
	defer rl.Close()

	shell.SetReadline(rl)

	for {
		command, err := rl.Readline()
		if err != nil {
			// EOF (Ctrl+D) or error
			break
		}

		command = strings.TrimSpace(command)
		if command == "" {
			continue
		}

		shell.TrackCommand(command)

		if command == exitCommand {
			os.Exit(0)
		}

		if strings.HasPrefix(command, changeDirectoryCommand) {
			shell.HandleCDCommand(command)
			continue
		}

		shell.HandlePipeline(command)
	}
}
