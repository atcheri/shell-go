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

	echoArgs, outputFile := s.extractRedirection(args)
	output := strings.Join(echoArgs, " ")

	if outputFile != "" {
		s.writeToFile(outputFile, []byte(output+"\n"))
		return
	}

	fmt.Println(output)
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

	cmdArgs, outputFile := s.extractRedirection(args)
	cmd := exec.Command(bin, cmdArgs...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil
	}

	if outputFile != "" {
		s.runCommandWithRedirection(cmd, outputFile)
		return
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

		// Handle backslash escaping
		if char == '\\' {
			if !inQuote {
				// Outside quotes: backslash escapes any character
				if i+1 < len(runes) {
					i++
					current.WriteRune(runes[i])
				}
				continue
			} else if quoteChar == '"' {
				// Inside double quotes: backslash only escapes specific characters
				if i+1 < len(runes) {
					nextChar := runes[i+1]
					// Only escape: " \ $ ` and newline
					if nextChar == '"' || nextChar == '\\' || nextChar == '$' || nextChar == '`' || nextChar == '\n' {
						i++
						current.WriteRune(nextChar)
						continue
					}
				}
				// For other characters, treat backslash literally
				current.WriteRune(char)
				continue
			}
		}

		switch char {
		case '\'', '"':
			if !inQuote {
				inQuote = true
				quoteChar = char
			} else if char == quoteChar {
				inQuote = false
				quoteChar = 0
			} else {
				current.WriteRune(char)
			}
		case ' ', '\t':
			if inQuote {
				current.WriteRune(char)
			} else if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(char)
		}
	}

	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}

func (s Shell) extractRedirection(args []string) ([]string, string) {
	var outputFile string
	var filteredArgs []string

	for i := 0; i < len(args); i++ {
		if args[i] == ">" || args[i] == "1>" {
			if i+1 < len(args) {
				outputFile = args[i+1]
				i++
			}
		} else if outputFile == "" {
			filteredArgs = append(filteredArgs, args[i])
		}
	}

	return filteredArgs, outputFile
}

func (s Shell) writeToFile(filename string, content []byte) bool {
	err := os.WriteFile(filename, content, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error writing to file: %v\n", err)
		return false
	}

	return true
}

func (s Shell) runCommandWithRedirection(cmd *exec.Cmd, outputFile string) bool {
	file, err := os.Create(outputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating file: %v\n", err)
		return false
	}

	defer file.Close()

	cmd.Stdout = file
	cmd.Stderr = os.Stderr

	err = cmd.Run()
	return err == nil
}
