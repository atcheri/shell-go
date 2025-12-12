package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

var (
	echoCommand   = "echo"
	exitCommand   = "exit"
	pwdCommand    = "pwd"
	typeCommand   = "type"
	validCommands = []string{echoCommand, exitCommand, pwdCommand, typeCommand}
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

	path, err := s.findSystemCommandPath(cmdType)
	if err == nil {
		fmt.Printf("%s is %s\n", cmdType, path)
		return
	}

	fmt.Printf("%s: not found\n", cmdType)
}

func (s Shell) HandlePwdCommand() {
	dir, err := os.Getwd()
	if err != nil {
		log.Fatalf("failed to get current working directory: %v", err)
		return
	}
	fmt.Println(dir)
}

func (s Shell) HandleExecuteWithArgs(bin string, args ...string) {
	if _, err := s.findSystemCommandPath(bin); err != nil {
		fmt.Printf("%s: command not found\n", bin)
		return
	}

	cmd := exec.Command(bin, args...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil
	}

	output, err := cmd.Output()
	if err != nil {
		log.Fatalf("failed to run the command: %v", err)
		return
	}
	fmt.Printf("%s", output)

}

func (s Shell) findSystemCommandPath(bin string) (string, error) {
	paths := os.Getenv("PATH")
	for _, path := range strings.Split(paths, string(os.PathListSeparator)) {
		file := path + "/" + bin
		// file := fmt.Sprintf("%s%s%s", dir, string(os.PathSeparator), bin)
		info, err := os.Stat(file)
		if err == nil {
			if info.Mode().Perm()&0111 == 0 {
				continue
			}

			return file, nil
		}

	}

	return "", fmt.Errorf("coult not find the command %s", bin)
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
		case strings.HasPrefix(command, pwdCommand):
			shell.HandlePwdCommand()
			continue
		default:
			splits := strings.Split(command, " ")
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
