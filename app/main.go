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

		switch {
		case command == "exit":
			os.Exit(0)
		case strings.HasPrefix(command, typeCommand):
			shell.HandleTypeCommand(command)
		case strings.HasPrefix(command, echoCommand):
			shell.HandleEchoCommand(command)
		case strings.HasPrefix(command, pwdCommand):
			shell.HandlePwdCommand()
		case strings.HasPrefix(command, changeDirectoryCommand):
			shell.HandleCDCommand(command)
		default:
			splits := shell.ParseCommandArgs(command)
			if len(splits) == 0 {
				continue
			}
			bin := splits[0]
			args := splits[1:]
			shell.HandleExecuteWithArgs(bin, args...)
		}
	}
}
