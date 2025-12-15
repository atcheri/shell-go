package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/chzyer/readline"
)

var (
	changeDirectoryCommand = "cd"
	echoCommand            = "echo"
	exitCommand            = "exit"
	pwdCommand             = "pwd"
	typeCommand            = "type"
	validCommands          = []string{changeDirectoryCommand, echoCommand, exitCommand, pwdCommand, typeCommand}
)

type Shell struct {
	completer readline.AutoCompleter
}

type ShellCompleter struct {
	prefixCompleter *readline.PrefixCompleter
	executables     []string
}

func getExecutablesFromPath() []string {
	var executables []string
	seen := make(map[string]bool)

	pathEnv := os.Getenv("PATH")
	paths := strings.Split(pathEnv, string(os.PathListSeparator))

	for _, dir := range paths {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}

			name := entry.Name()
			if seen[name] {
				continue
			}

			// Check if file is executable
			fullPath := dir + "/" + name
			info, err := os.Stat(fullPath)
			if err != nil {
				continue
			}

			if info.Mode().Perm()&0111 != 0 {
				executables = append(executables, name)
				seen[name] = true
			}
		}
	}

	return executables
}

func (b *ShellCompleter) Do(line []rune, pos int) (newLine [][]rune, length int) {
	lineStr := string(line[:pos])

	builtinMatches, builtinLength := b.prefixCompleter.Do(line, pos)

	var executableMatches []string
	for _, executable := range b.executables {
		if strings.HasPrefix(executable, lineStr) {
			executableMatches = append(executableMatches, executable)
		}
	}

	hasBuiltinMatches := len(builtinMatches) > 0
	hasExecutableMatches := len(executableMatches) > 0

	if !hasBuiltinMatches && !hasExecutableMatches {
		fmt.Print("\x07")
		return builtinMatches, builtinLength
	}

	if hasBuiltinMatches && !hasExecutableMatches {
		if len(builtinMatches) == 1 {
			completion := string(builtinMatches[0]) + " "
			return [][]rune{[]rune(completion)}, builtinLength
		}

		return builtinMatches, builtinLength
	}

	if !hasBuiltinMatches && hasExecutableMatches {
		if len(executableMatches) == 1 {
			completion := executableMatches[0][len(lineStr):] + " "
			return [][]rune{[]rune(completion)}, len(lineStr)
		}

		suggestions := make([][]rune, len(executableMatches))
		for i, match := range executableMatches {
			completion := match[len(lineStr):]
			suggestions[i] = []rune(completion)
		}
		return suggestions, len(lineStr)
	}

	var allCompletions [][]rune
	allCompletions = append(allCompletions, builtinMatches...)

	for _, executable := range executableMatches {
		completion := executable[len(lineStr):]
		allCompletions = append(allCompletions, []rune(completion))
	}

	return allCompletions, len(lineStr)
}

func NewShell() *Shell {
	prefixCompleter := readline.NewPrefixCompleter(
		readline.PcItem(echoCommand),
		readline.PcItem(exitCommand),
		readline.PcItem(typeCommand),
		readline.PcItem(pwdCommand),
		readline.PcItem(changeDirectoryCommand),
	)

	executables := getExecutablesFromPath()

	completer := &ShellCompleter{
		prefixCompleter: prefixCompleter,
		executables:     executables,
	}

	return &Shell{
		completer: completer,
	}
}

func (s Shell) HandleEchoCommand(cmd string) {
	args := s.ParseCommandArgs(cmd)
	if len(args) > 0 && args[0] == "echo" {
		args = args[1:]
	}

	echoArgs, outputWriter, _, cleanup := s.extractRedirections(args)
	defer cleanup()

	output := strings.Join(echoArgs, " ") + "\n"
	fmt.Fprint(outputWriter, output)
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

	cmdArgs, outputWriter, errorWriter, cleanup := s.extractRedirections(args)
	defer cleanup()

	cmd := exec.Command(bin, cmdArgs...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil
	}

	cmd.Stdout = outputWriter
	cmd.Stderr = errorWriter

	_ = cmd.Run()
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

func (s Shell) openRedirectionFile(filename string, append bool) (*os.File, error) {
	if append {
		return os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	}

	return os.Create(filename)
}

func (s Shell) extractRedirections(args []string) ([]string, io.Writer, io.Writer, func()) {
	var outputWriter io.Writer = os.Stdout
	var errorWriter io.Writer = os.Stderr
	filteredArgs := make([]string, 0)
	var filesToClose []*os.File
	var redirectionFound bool

	for i := 0; i < len(args); i++ {
		operator := args[i]

		switch operator {
		case ">", "1>", ">>", "1>>":
			if i+1 < len(args) {
				appendMode := operator == ">>" || operator == "1>>"
				file, err := s.openRedirectionFile(args[i+1], appendMode)
				if err != nil {
					fmt.Fprintf(os.Stderr, "error opening file: %v\n", err)
				} else {
					outputWriter = file
					filesToClose = append(filesToClose, file)
					redirectionFound = true
				}
				i++
			}
		case "2>", "2>>":
			if i+1 < len(args) {
				appendMode := operator == "2>>"
				file, err := s.openRedirectionFile(args[i+1], appendMode)
				if err != nil {
					fmt.Fprintf(os.Stderr, "error opening file: %v\n", err)
				} else {
					errorWriter = file
					filesToClose = append(filesToClose, file)
					redirectionFound = true
				}
				i++
			}
		default:
			if !redirectionFound {
				filteredArgs = append(filteredArgs, args[i])
			}
		}
	}

	cleanup := func() {
		for _, file := range filesToClose {
			file.Close()
		}
	}

	return filteredArgs, outputWriter, errorWriter, cleanup
}
