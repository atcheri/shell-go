package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
)

var (
	echoCommand   = "echo"
	exitCommand   = "exit"
	typeCommand   = "type"
	validCommands = []string{echoCommand, exitCommand, typeCommand}
)

type Shell struct{}

func (s Shell) HandleEchoCommand(cmd string) {
	fmt.Println(strings.ReplaceAll(cmd, "echo ", ""))
}

func (s Shell) HandleTypeCommand(cmd string) {
	cmdType := strings.ReplaceAll(cmd, "type ", "")
	if !s.IsValidCommandType(cmdType) {
		fmt.Printf("%s: not found\n", cmdType)
		return
	}

	fmt.Printf("%s is a shell builtin\n", cmdType)
}

func (s Shell) IsValidCommandType(cmdType string) bool {
	for _, t := range validCommands {
		if t == cmdType {
			return true
		}
	}

	return false
}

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
		}

		fmt.Printf("%s: command not found\n", command)
	}
}
