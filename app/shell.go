package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

var (
	changeDirectoryCommand = "cd"
	echoCommand            = "echo"
	exitCommand            = "exit"
	pwdCommand             = "pwd"
	typeCommand            = "type"
	validCommands          = []string{changeDirectoryCommand, echoCommand, exitCommand, pwdCommand, typeCommand}
)

type Shell struct{}

func (s Shell) HandleEchoCommand(cmd string) {
	args := s.ParseCommandArgs(cmd)
	if len(args) > 0 && args[0] == "echo" {
		args = args[1:]
	}

	fmt.Println(strings.Join(args, " "))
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

	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s", output)
		return
	}

	fmt.Printf("%s", output)
}

func (s Shell) HandleCDCommand(cmd string) {
	path := strings.ReplaceAll(cmd, "cd ", "")

	if path == "~" {
		home := os.Getenv("HOME")
		err := os.Chdir(home)
		if err != nil {
			log.Fatalf("failed to change to HOME directory: %v", err)
		}
		return
	}

	info, err := os.Stat(path)
	if err != nil {
		fmt.Printf("cd: %s: No such file or directory\n", path)
		return
	}

	if !info.IsDir() {
		fmt.Printf("cd: %s: Not a directory\n", path)
		return
	}

	err = os.Chdir(path)
	if err != nil {
		log.Fatalf("failed to change directory: %v", err)
		return
	}
}

func (s Shell) findSystemCommandPath(bin string) (string, error) {
	paths := os.Getenv("PATH")
	for _, path := range strings.Split(paths, string(os.PathListSeparator)) {
		file := path + "/" + bin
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

func (s Shell) ParseCommandArgs(input string) []string {
	var args []string
	var current strings.Builder
	inQuote := false
	var quoteChar rune

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		char := runes[i]

		switch char {
		case '\'', '"':
			if !inQuote {
				// Starting a quote
				inQuote = true
				quoteChar = char
			} else if char == quoteChar {
				// Ending the current quote
				inQuote = false
				quoteChar = 0

				// Check if next non-whitespace character is a quote for concatenation
				// Only apply concatenation for double quotes
				// For now, we just close the quote and continue
			} else {
				// Different quote inside current quote - treat as literal
				current.WriteRune(char)
			}
		case ' ', '\t':
			if inQuote {
				// Preserve whitespace inside quotes
				current.WriteRune(char)
			} else if current.Len() > 0 {
				// Outside quotes, whitespace terminates argument
				args = append(args, current.String())
				current.Reset()
			}
			// Else: consecutive whitespace outside quotes - skip
		default:
			current.WriteRune(char)
		}
	}

	// Add final argument if any
	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}
