package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"sort"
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
	writer    io.Writer
}

type ShellCompleter struct {
	prefixCompleter *readline.PrefixCompleter
	executables     []string
	lastLine        string
	tabCount        int
	writer          io.Writer
}

func (b *ShellCompleter) Do(line []rune, pos int) (newLine [][]rune, length int) {
	lineStr := string(line[:pos])

	if lineStr != b.lastLine {
		b.lastLine = lineStr
		b.tabCount = 1
	} else {
		b.tabCount++
	}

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
		fmt.Fprintf(b.writer, "\x07")
		return nil, 0
	}

	if hasBuiltinMatches {
		if len(builtinMatches) == 1 {
			completion := string(builtinMatches[0])
			return [][]rune{[]rune(completion)}, builtinLength
		}

		if b.tabCount == 1 {
			fmt.Fprintf(b.writer, "\x07")
			return nil, 0
		}

		return builtinMatches, builtinLength
	}

	if hasExecutableMatches {
		if len(executableMatches) == 1 {
			completion := executableMatches[0][len(lineStr):] + " "
			return [][]rune{[]rune(completion)}, len(lineStr)
		}

		lcp := longestCommonPrefix(executableMatches)

		if len(lcp) > len(lineStr) {
			completion := lcp[len(lineStr):]
			return [][]rune{[]rune(completion)}, len(lineStr)
		}

		if b.tabCount == 1 {
			fmt.Fprintf(b.writer, "\x07")
			return nil, 0
		}

		sort.Strings(executableMatches)
		fmt.Fprintln(b.writer)
		fmt.Fprintln(b.writer, strings.Join(executableMatches, "  "))
		fmt.Fprint(b.writer, "$ "+lineStr)
		return nil, 0
	}

	return nil, 0
}

func NewShell(writer io.Writer) *Shell {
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
		writer:          writer,
	}

	return &Shell{
		completer: completer,
		writer:    writer,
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
		fmt.Fprintf(s.writer, "%s is a shell builtin\n", cmdType)
		return
	}

	path, err := s.findSystemCommandPath(cmdType)
	if err == nil {
		fmt.Fprintf(s.writer, "%s is %s\n", cmdType, path)
		return
	}

	fmt.Fprintf(s.writer, "%s: not found\n", cmdType)
}

func (s Shell) HandlePwdCommand() {
	dir, err := os.Getwd()
	if err != nil {
		log.Fatalf("failed to get current working directory: %v", err)
		return
	}
	fmt.Fprintln(s.writer, dir)
}

func (s Shell) HandlePipeline(commandLine string) {
	commands := strings.Split(commandLine, "|")
	for i := range commands {
		commands[i] = strings.TrimSpace(commands[i])
	}

	var cmds []*exec.Cmd
	var outputWriters []io.Writer
	var cleanups []func()

	for _, cmdStr := range commands {
		splits := s.ParseCommandArgs(cmdStr)
		if len(splits) == 0 {
			continue
		}

		bin := splits[0]
		args := splits[1:]

		if _, err := s.findSystemCommandPath(bin); err != nil {
			fmt.Fprintf(s.writer, "%s: command not found\n", bin)
			return
		}

		cmdArgs, outputWriter, errorWriter, cleanup := s.extractRedirections(args)
		cleanups = append(cleanups, cleanup)
		outputWriters = append(outputWriters, outputWriter)

		cmd := exec.Command(bin, cmdArgs...)
		if errors.Is(cmd.Err, exec.ErrDot) {
			cmd.Err = nil
		}

		cmd.Stderr = errorWriter
		cmds = append(cmds, cmd)
	}

	defer func() {
		for _, cleanup := range cleanups {
			cleanup()
		}
	}()

	lastIdx := len(cmds) - 1
	for i := range lastIdx {
		pr, pw := io.Pipe()
		cmds[i].Stdout = pw
		cmds[i+1].Stdin = pr
	}

	if outputWriters[lastIdx] != os.Stdout {
		cmds[lastIdx].Stdout = outputWriters[lastIdx]
	} else {
		cmds[lastIdx].Stdout = s.writer
	}

	if cmds[lastIdx].Stderr == nil {
		cmds[lastIdx].Stderr = os.Stderr
	}

	for _, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(s.writer, "failed to start command: %v\n", err)
			return
		}
	}

	for i := range lastIdx {
		go func(cmd *exec.Cmd) {
			cmd.Wait()
			if pw, ok := cmd.Stdout.(*io.PipeWriter); ok {
				pw.Close()
			}
		}(cmds[i])
	}

	_ = cmds[lastIdx].Wait()
}

func (s Shell) HandleExecuteWithArgs(bin string, args ...string) {
	if _, err := s.findSystemCommandPath(bin); err != nil {
		fmt.Fprintf(s.writer, "%s: command not found\n", bin)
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
		fmt.Fprintf(s.writer, "cd: %s: No such file or directory\n", path)
		return
	}

	if !info.IsDir() {
		fmt.Fprintf(s.writer, "cd: %s: Not a directory\n", path)
		return
	}

	err = os.Chdir(path)
	if err != nil {
		log.Fatalf("failed to change directory: %v", err)
		return
	}
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode().Perm()&0111 != 0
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

			fullPath := dir + "/" + name
			if isExecutable(fullPath) {
				executables = append(executables, name)
				seen[name] = true
			}
		}
	}

	return executables
}

func (s Shell) findSystemCommandPath(bin string) (string, error) {
	pathEnv := os.Getenv("PATH")
	paths := strings.Split(pathEnv, string(os.PathListSeparator))

	for _, dir := range paths {
		fullPath := dir + "/" + bin
		if isExecutable(fullPath) {
			return fullPath, nil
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
