package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/chzyer/readline"
)

var (
	changeDirectoryCommand = "cd"
	echoCommand            = "echo"
	exitCommand            = "exit"
	historyCommand         = "history"
	pwdCommand             = "pwd"
	typeCommand            = "type"
	validCommands          = []string{changeDirectoryCommand, echoCommand, exitCommand, historyCommand, pwdCommand, typeCommand}
)

type Shell struct {
	completer           readline.AutoCompleter
	writer              io.Writer
	historyFile         string
	lastAppendedLine    int
	readline            *readline.Instance
	sessionCommands     []string
	sessionCommandCount int
}

type ShellCompleter struct {
	prefixCompleter *readline.PrefixCompleter
	executables     []string
	lastLine        string
	tabCount        int
	writer          io.Writer
}

type pipelineCommand struct {
	isBuiltin    bool
	bin          string
	args         []string
	cmd          *exec.Cmd
	stdin        io.Reader
	stdout       io.Writer
	stderr       io.Writer
	outputWriter io.Writer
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

func NewShell(writer io.Writer, historyFile string) *Shell {
	prefixCompleter := readline.NewPrefixCompleter(
		readline.PcItem(echoCommand),
		readline.PcItem(exitCommand),
		readline.PcItem(typeCommand),
		readline.PcItem(pwdCommand),
		readline.PcItem(changeDirectoryCommand),
		readline.PcItem(historyCommand),
	)

	executables := getExecutablesFromPath()

	completer := &ShellCompleter{
		prefixCompleter: prefixCompleter,
		executables:     executables,
		writer:          writer,
	}

	var sessionCommands []string
	if historyFile != "" {
		content, err := os.ReadFile(historyFile)
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(content)), "\n")
			for _, line := range lines {
				if line != "" {
					sessionCommands = append(sessionCommands, line)
				}
			}
		}
	}

	shell := &Shell{
		completer:           completer,
		writer:              writer,
		historyFile:         historyFile,
		sessionCommands:     sessionCommands,
		sessionCommandCount: len(sessionCommands),
	}

	return shell
}

func (s *Shell) SetReadline(rl *readline.Instance) {
	s.readline = rl
}

func (s *Shell) TrackCommand(command string) {
	s.sessionCommands = append(s.sessionCommands, command)
	s.sessionCommandCount++
}

func (s *Shell) HandlePipeline(commandLine string) {
	commands := strings.Split(commandLine, "|")
	for i := range commands {
		commands[i] = strings.TrimSpace(commands[i])
	}

	var pipelineCmds []pipelineCommand
	var cleanups []func()

	for _, cmdStr := range commands {
		splits := s.parseCommandArgs(cmdStr)
		if len(splits) == 0 {
			continue
		}

		bin := splits[0]
		args := splits[1:]

		isBuiltin := s.IsShellBuiltinCommandType(bin)

		if !isBuiltin {
			if _, err := s.findSystemCommandPath(bin); err != nil {
				fmt.Fprintf(s.writer, "%s: command not found\n", bin)
				return
			}
		}

		cmdArgs, outputWriter, errorWriter, cleanup := s.extractRedirections(args)
		cleanups = append(cleanups, cleanup)

		pCmd := pipelineCommand{
			isBuiltin:    isBuiltin,
			bin:          bin,
			args:         cmdArgs,
			stderr:       errorWriter,
			outputWriter: outputWriter,
		}

		if !isBuiltin {
			cmd := exec.Command(bin, cmdArgs...)
			if errors.Is(cmd.Err, exec.ErrDot) {
				cmd.Err = nil
			}

			cmd.Stderr = errorWriter
			pCmd.cmd = cmd
		}

		pipelineCmds = append(pipelineCmds, pCmd)
	}

	defer func() {
		for _, cleanup := range cleanups {
			cleanup()
		}
	}()

	lastIdx := len(pipelineCmds) - 1

	for i := range lastIdx {
		pr, pw := io.Pipe()
		pipelineCmds[i].stdout = pw
		pipelineCmds[i+1].stdin = pr
	}

	if pipelineCmds[lastIdx].outputWriter != os.Stdout {
		pipelineCmds[lastIdx].stdout = pipelineCmds[lastIdx].outputWriter
	} else {
		pipelineCmds[lastIdx].stdout = s.writer
	}

	var wg sync.WaitGroup

	for i, pCmd := range pipelineCmds {
		if pCmd.isBuiltin {
			stdin := pCmd.stdin
			if stdin == nil {
				stdin = os.Stdin
			}
			wg.Add(1)
			go func(idx int, stdinReader io.Reader) {
				defer wg.Done()
				s.executeBuiltin(pipelineCmds[idx].bin, pipelineCmds[idx].args, pipelineCmds[idx].stdout)
				if pw, ok := pipelineCmds[idx].stdout.(*io.PipeWriter); ok {
					pw.Close()
				}
			}(i, stdin)
		} else {
			pCmd.cmd.Stdin = pCmd.stdin
			pCmd.cmd.Stdout = pCmd.stdout
			if err := pCmd.cmd.Start(); err != nil {
				fmt.Fprintf(s.writer, "failed to start command: %v\n", err)
				return
			}
		}
	}

	for i := range lastIdx {
		if !pipelineCmds[i].isBuiltin {
			go func(idx int) {
				pipelineCmds[idx].cmd.Wait()
				if pw, ok := pipelineCmds[idx].cmd.Stdout.(*io.PipeWriter); ok {
					pw.Close()
				}
			}(i)
		}
	}

	if !pipelineCmds[lastIdx].isBuiltin {
		_ = pipelineCmds[lastIdx].cmd.Wait()
	}

	wg.Wait()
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

func (s Shell) builtinEcho(args []string, stdout io.Writer) error {
	output := strings.Join(args, " ") + "\n"
	fmt.Fprint(stdout, output)
	return nil
}

func (s Shell) builtinType(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("type: missing argument")
	}
	cmdType := args[0]
	if s.IsShellBuiltinCommandType(cmdType) {
		fmt.Fprintf(stdout, "%s is a shell builtin\n", cmdType)
		return nil
	}
	path, err := s.findSystemCommandPath(cmdType)
	if err == nil {
		fmt.Fprintf(stdout, "%s is %s\n", cmdType, path)
		return nil
	}
	fmt.Fprintf(stdout, "%s: not found\n", cmdType)
	return nil
}

func (s Shell) builtinPwd(stdout io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, dir)
	return nil
}

func (s *Shell) builtinHistory(args []string, stdout io.Writer) error {
	printHistory := func(limit int) error {
		lines := s.sessionCommands

		startIdx := 0
		if limit > 0 && limit < len(lines) {
			startIdx = len(lines) - limit
		}

		for i := startIdx; i < len(lines); i++ {
			line := lines[i]
			if line != "" {
				fmt.Fprintf(stdout, "%5d  %s\n", i+1, line)
			}
		}

		return nil
	}

	if len(args) >= 2 && args[0] == "-r" {
		content, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}

		f, err := os.OpenFile(s.historyFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		defer f.Close()

		if _, err := f.Write(content); err != nil {
			return err
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		for _, line := range lines {
			if line != "" {
				s.sessionCommands = append(s.sessionCommands, line)
				s.sessionCommandCount++
			}
		}

		return nil
	}

	if len(args) >= 2 && args[0] == "-w" {
		targetFile := args[1]

		if len(s.sessionCommands) == 0 {
			return nil
		}

		content := strings.Join(s.sessionCommands, "\n") + "\n"
		err := os.WriteFile(targetFile, []byte(content), 0644)
		if err != nil {
			return err
		}

		return nil
	}

	if len(args) >= 2 && args[0] == "-a" {
		targetFile := args[1]

		targetAbs, _ := filepath.Abs(targetFile)
		historyAbs, _ := filepath.Abs(s.historyFile)

		if targetAbs == historyAbs {
			return nil
		}

		if s.sessionCommandCount > s.lastAppendedLine {
			newCommands := s.sessionCommands[s.lastAppendedLine:]
			newContent := strings.Join(newCommands, "\n") + "\n"

			f, err := os.OpenFile(targetFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				return err
			}
			defer f.Close()

			_, err = f.WriteString(newContent)
			if err != nil {
				return err
			}

			s.lastAppendedLine = s.sessionCommandCount
		}

		return nil
	}

	var limit int
	if len(args) > 0 {
		fmt.Sscanf(args[0], "%d", &limit)
	}

	return printHistory(limit)
}

func (s *Shell) executeBuiltin(bin string, args []string, stdout io.Writer) error {
	switch bin {
	case echoCommand:
		return s.builtinEcho(args, stdout)
	case typeCommand:
		return s.builtinType(args, stdout)
	case pwdCommand:
		return s.builtinPwd(stdout)
	case historyCommand:
		return s.builtinHistory(args, stdout)
	default:
		return fmt.Errorf("not a builtin command")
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

func (s Shell) parseCommandArgs(input string) []string {
	var args []string
	var current strings.Builder
	inQuote := false
	var quoteChar rune

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		char := runes[i]

		if char == '\\' {
			if !inQuote {
				if i+1 < len(runes) {
					i++
					current.WriteRune(runes[i])
				}
				continue
			} else if quoteChar == '"' {
				if i+1 < len(runes) {
					nextChar := runes[i+1]
					if nextChar == '"' || nextChar == '\\' || nextChar == '$' || nextChar == '`' || nextChar == '\n' {
						i++
						current.WriteRune(nextChar)
						continue
					}
				}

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
