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
	if s.IsShellBuiltinCommandType(cmdType) {
		fmt.Printf("%s is a shell builtin\n", cmdType)
		return
	}

	path, _ := s.findSystemCommandPath(cmdType)
	// if err != nil {
	// 	log.Fatalf("failed to lookup the %s command: %v", cmdType, err)
	// 	return
	// }

	if path != "" {
		fmt.Printf("%s is %s\n", cmdType, path)
		return
	}

	fmt.Printf("%s: not found\n", cmdType)
}

func (s Shell) findSystemCommandPath(cmdType string) (string, error) {
	path := os.Getenv("PATH")
	pathDirs := strings.Split(path, string(os.PathListSeparator))
	for _, dir := range pathDirs {
		files, _ := os.ReadDir(dir)
		// if err != nil {
		// 	return "", fmt.Errorf("failed to read the directory %s: %v", dir, err)
		// }

		for _, f := range files {
			if f.Name() == cmdType {
				return fmt.Sprintf("%s/%s", dir, f.Name()), nil
			}
		}
	}

	return "", fmt.Errorf("coult not find the command %s", cmdType)
}

func (s Shell) IsShellBuiltinCommandType(cmdType string) bool {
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
