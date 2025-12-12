package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	for {
		fmt.Print("$ ")
		command, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			log.Fatalf("failed to parse the input command: %v", err)
			os.Exit(1)
		}

		shell := Shell{}

		command = strings.ReplaceAll(command, "\n", "")
		switch {
		case command == "exit":
			os.Exit(0)
		case strings.HasPrefix(command, typeCommand):
			shell.HandleTypeCommand(command)
			continue
		case strings.HasPrefix(command, echoCommand):
			shell.HandleEchoCommand(command)
			continue
		case strings.HasPrefix(command, pwdCommand):
			shell.HandlePwdCommand()
			continue
		case strings.HasPrefix(command, changeDirectoryCommand):
			shell.HandleCDCommand(command)
			continue
		default:
			splits := shell.ParseCommandArgs(command)
			if len(splits) == 0 {
				return
			}
			bin := splits[0]
			args := splits[1:]
			shell.HandleExecuteWithArgs(bin, args...)
			continue
		}

	}
}
