# shell-go

A feature-rich POSIX-like shell implementation written in Go, built as part of the [CodeCrafters Shell Challenge](https://codecrafters.io/challenges/shell).

## Features

### Core Shell Capabilities
- **Command Execution**: Execute system commands from your `$PATH`
- **Built-in Commands**:
  - `exit` - Exit the shell
  - `echo` - Print arguments to stdout
  - `type` - Display command type (builtin or external)
  - `pwd` - Print working directory
  - `cd` - Change directory (supports `~` for home directory)
  - `history` - View and manage command history

### Advanced Features
- **Pipelines**: Chain commands together with `|` operator
  ```bash
  $ cat file.txt | grep pattern | sort
  ```

- **I/O Redirection**:
  - Output redirection: `command > file.txt`
  - Error redirection: `command 2> errors.txt`
  - Combined redirection: `command > output.txt 2> errors.txt`

- **Quote Handling**:
  - Single quotes (`'...'`) - Literal strings
  - Double quotes (`"..."`) - Allows variable expansion
  - Backslash escaping for special characters

- **Command History**:
  - Persistent history across sessions
  - History navigation with arrow keys
  - Custom history file support via `$HISTFILE`
  - History management commands:
    - `history` - Display all commands
    - `history N` - Show last N commands
    - `history -r <file>` - Read history from file
    - `history -w <file>` - Write history to file
    - `history -a <file>` - Append new commands to file

- **Tab Completion**:
  - Command name completion for builtins and executables
  - Smart autocomplete with common prefix suggestion
  - Multiple tab presses show all matching options

## Installation

### Prerequisites
- Go 1.25.0 or higher
- Unix-like operating system (Linux, macOS)

### Build and Run

```bash
# Build the shell
go build -o shell app/*.go

# Run it
./shell
```

## Usage

### Basic Commands

```bash
$ ./shell

# Execute a command
$ echo Hello, World!
Hello, World!

# Change directory
$ cd /tmp
$ pwd
/tmp

# Use tab completion
$ ec[TAB]
$ echo

# Exit the shell
$ exit
```

### Pipelines

Chain multiple commands together:

```bash
$ echo "apple\nbanana\ncherry" | grep "a" | sort
apple
banana
```

### Redirection

Redirect output and errors:

```bash
# Redirect stdout
$ echo "Hello" > output.txt

# Redirect stderr
$ invalid_command 2> errors.txt

# Redirect both
$ command > output.txt 2> errors.txt
```

### History Management

```bash
# View all history
$ history
    1  echo Hello
    2  cd /tmp
    3  pwd
    4  history

# View last 5 commands
$ history 5

# Save history to a file
$ history -w ~/.my_history

# Load history from a file
$ history -r ~/.my_history

# Append new commands to a file
$ history -a ~/.my_history
```

### Environment Variables

- **`HISTFILE`**: Set a custom history file location
  ```bash
  export HISTFILE=~/.shell_go_history
  ./shell
  ```

- **`PATH`**: Commands are searched in directories listed in `$PATH`

## Architecture

### Project Structure

```
shell-go/
├── app/
│   ├── main.go       # Entry point, main REPL loop
│   ├── shell.go      # Core shell implementation
│   └── utils.go      # Helper functions (e.g., common prefix)
├── go.mod            # Go module definition
└── go.sum            # Dependency checksums
```

### Key Components

1. **Main Loop** ([app/main.go](app/main.go))
   - Uses `readline` library for interactive input
   - Tracks command history
   - Handles built-in commands vs external commands

2. **Shell Engine** ([app/shell.go](app/shell.go))
   - Command parsing with quote and escape handling
   - Pipeline execution with goroutines
   - I/O redirection management
   - Built-in command implementation

3. **Tab Completion** ([app/shell.go](app/shell.go))
   - Completes command names from builtins and `$PATH`
   - Shows common prefix on first tab
   - Lists all matches on subsequent tabs

4. **History Management** ([app/shell.go](app/shell.go))
   - In-memory session tracking
   - Persistent file storage
   - Support for reading/writing/appending history

## Dependencies

- [github.com/chzyer/readline](https://github.com/chzyer/readline) v1.5.1 - Interactive readline library

## Development

The project was developed incrementally with each feature built upon the last:
- Basic command execution and REPL
- Built-in commands (`exit`, `echo`, `type`, `pwd`, `cd`)
- External command execution from `$PATH`
- Quote and escape character handling
- I/O redirection
- Pipeline support
- Tab completion with autocomplete
- Command history with persistence
- Advanced history operations (`-r`, `-w`, `-a`)

## Technical Details

### Quote Processing

- **Single quotes**: Everything inside is treated literally
  ```bash
  $ echo 'Hello $USER'  # Prints: Hello $USER
  ```

- **Double quotes**: Allows backslash escaping for `"`, `\`, `$`, `` ` ``, and newlines
  ```bash
  $ echo "Hello \"World\""  # Prints: Hello "World"
  ```

- **Backslash escaping**: Outside quotes, backslash escapes the next character
  ```bash
  $ echo Hello\ World  # Prints: Hello World
  ```

### Pipeline Execution

Pipelines are executed concurrently using goroutines:
- Each command in the pipeline runs in its own goroutine
- `io.Pipe()` connects stdout of one command to stdin of the next
- `sync.WaitGroup` ensures all commands complete before returning

### History Persistence

The shell maintains a dual history system:
- **In-memory**: All commands from the current session (including pre-loaded)
- **On-disk**: Persistent history file managed by readline library

When `HISTFILE` is set, the shell:
1. Loads existing history on startup
2. Tracks all new commands in-memory
3. Supports operations on both in-memory and file-based history

## License

This project is part of the CodeCrafters learning platform.

## Acknowledgments

- Built as part of [CodeCrafters Shell Challenge](https://codecrafters.io/challenges/shell)
- Uses the excellent [readline](https://github.com/chzyer/readline) library by chzyer
