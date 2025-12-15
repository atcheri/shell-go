package main

import (
	"log"
	"os"
	"strings"

	"github.com/chzyer/readline"
)

func main() {
	shell := NewShell(os.Stdout)

	rl, err := readline.NewEx(&readline.Config{
		Prompt:       "$ ",
		HistoryFile:  "/tmp/shell-go.history",
		AutoComplete: shell.completer,
	})
	if err != nil {
		log.Fatalf("failed to create readline: %v", err)
	}
	defer rl.Close()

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
