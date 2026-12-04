# Aether


**A fast, zero-dependency, hybrid Linux/Windows command-line shell written in Go.**

Myshell unifies POSIX shell semantics—concurrent pipelines, I/O redirections (`2>&1`, `&>`), command substitution (`$(...)`), globbing, and 45+ built-in utilities—with Windows ergonomics (`dir`, `cls`, `type`, `copy`, `del`, `where`, drive switching like `D:`, and native `kernel32.dll` Win32 syscalls) inside a single **2.9 MB** static executable.

---

## Highlights

- **Interactive Raw-Mode Line Editor (`internal/lineedit`)**:
  - UTF-8 cursor editing (`Left`/`Right`, `Home`/`End`, `Ctrl+A`/`E`/`U`/`K`/`W`, `Ctrl+L` clear, `Ctrl+C` cancel, `Ctrl+D` EOF).
  - Persistent cross-session history navigation (`Up`/`Down` arrows with live draft preservation, plus `!!` and `!n`).
  - Context-aware **Tab autocompletion** for built-ins, aliases, `PATH` executables, and filesystem paths (with double-Tab candidate grids).
  - Automatic cooked-console restoration before spawning external commands so interactive tools (`git`, `python`, `vim`, `ssh`) behave natively.
- **Concurrent In-Process Pipelines (`internal/shell`)**:
  - Stages connect via `io.Pipe()` goroutines, allowing arbitrary mixing of built-ins and external executables (`ps | grep node | sort`, `ls -l | head -n 5`).
  - Proper broken-pipe (`SIGPIPE`-equivalent) handling: upstream built-ins exit cleanly without stderr noise when downstream stages close early (`cat huge.log | head -n 1`).
- **Lazy Per-Statement Expansion (`internal/parser`)**:
  - Splits `;`, `&&`, and `||` chains before expanding variables and globs, ensuring `export FOO=bar && echo $FOO` and `false; echo $?` evaluate against live shell state.
  - Supports nested `$(...)` command substitution (depth-guarded at 16 levels).
  - Preserves Windows path backslashes (`cd C:\Users\Name`) while still supporting POSIX escaping for shell metacharacters.
- **Zero-Spawn Native Windows Inspection (`internal/platform`)**:
  - `ps`, `pkill`, `df`, `sysinfo`, `uptime`, and ANSI VT console mode call `kernel32.dll` directly (`CreateToolhelp32Snapshot`, `GetDiskFreeSpaceExW`, `GlobalMemoryStatusEx`, `GetTickCount64`, `SetConsoleMode`) without shelling out to `wmic` or `tasklist`.

---

## Architecture

```mermaid
flowchart LR
    A["main.go (REPL / CLI)"] --> B["lineedit.Editor<br/>Raw VT Mode + Tab Complete"]
    B --> C["parser.SplitChain<br/>;, &&, ||"]
    C --> D["Shell.Eval<br/>Per-Statement Loop"]
    D --> E["parser.ParsePipelineWithOptions<br/>$VAR, %VAR%, $(cmd), ~, Globs, Redirects"]
    E --> F["execPipeline<br/>io.Pipe() Concurrent Stages"]
    F --> G["builtins (FS / Text / Sys)"]
    F --> H["os/exec External Binaries"]
    G --> I["platform (Win32 kernel32.dll / Stubs)"]
```

### Package Layout

| Package | Responsibility |
| --- | --- |
| `main.go` | CLI flags (`-c`, `--version`, script mode), signal handling, `~/.myshellrc` & `~/.myshell_history` lifecycle |
| `internal/lineedit` | Raw-mode VT100 input reader, UTF-8 buffer editing, history browser, Tab completer |
| `internal/parser` | Chain splitter, lexer, quote/escape rules, variable/tilde/glob expansion, `$(...)` scanner, AST |
| `internal/shell` | Thread-safe `Shell` state (`sync.RWMutex`), alias expansion, redirections, `io.Pipe` stage runner |
| `internal/builtins` | Navigation, file/directory, text-stream, process, and environment built-in commands |
| `internal/platform` | Windows `kernel32.dll` bindings (`windows.go`) and POSIX fallback stubs (`other.go`) |

---

## Quick Start

### Build & Run

```powershell
# Build optimized standalone binary (~2.9 MB)
go build -ldflags="-s -w" -o myshell.exe .

# Launch interactive shell
.\myshell.exe
```

### Non-Interactive & Script Execution

```powershell
# Run a one-liner
.\myshell.exe -c "ls -lh | grep myshell"

# Run a script file
.\myshell.exe setup.msh

# Check version
.\myshell.exe --version
```

---

## Shell Syntax & Operators

| Feature | Syntax | Notes |
| --- | --- | --- |
| **Pipelines** | `cmd1 \| cmd2 \| cmd3` | Concurrent `io.Pipe` between built-ins and external commands |
| **Redirections** | `<`, `>`, `>>`, `2>`, `2>>`, `&>`, `2>&1`, `1>&2` | Evaluated left-to-right (e.g., `cmd > out.log 2>&1`) |
| **Chaining** | `;`, `&&`, `\|\|` | Sequential, short-circuit AND, short-circuit OR |
| **Quoting** | `'literal'`, `"interpolated"` | Single quotes disable all expansion; double quotes expand `$VAR`, `%VAR%`, `$(cmd)` |
| **Variables** | `$VAR`, `${VAR}`, `%VAR%`, `$?`, `$$` | Case-insensitive fallback on Windows; `$?` is last exit code |
| **Substitution** | `$(command)` | Captures stdout with trailing newlines stripped (supports nesting) |
| **Path & Globs** | `~`, `~/...`, `*`, `?`, `[...]` | Home expansion & sorted `filepath.Glob` on unquoted words |
| **Drive Switch** | `C:`, `D:` | Switches active Windows drive directly |
| **History** | `!!`, `!n` | Re-runs previous command or 1-based history entry |

### Interactive Keyboard Shortcuts

| Key | Action |
| --- | --- |
| `Tab` | Autocomplete commands, aliases, `PATH` executables, or file paths (press twice for grid) |
| `Up` / `Down` | Cycle through command history while preserving current draft |
| `Left` / `Right` | Move cursor left/right |
| `Home` / `Ctrl+A` | Jump to start of line |
| `End` / `Ctrl+E` | Jump to end of line |
| `Ctrl+W` | Delete word before cursor |
| `Ctrl+U` / `Ctrl+K` | Clear from cursor to start / end of line |
| `Ctrl+L` | Clear terminal screen and redraw prompt |
| `Ctrl+C` | Cancel current input line or interrupt running foreground command |
| `Ctrl+D` | Exit shell (on empty line) or forward-delete |

---

## Built-in Command Reference

### Navigation
- `pwd` — Print current working directory
- `cd` (`chdir`) `[dir | - | ~]` — Change directory (`cd -` toggles previous directory)
- `pushd <dir>`, `popd`, `dirs` — Manage the directory stack

### Files & Directories
- `ls` (`dir`) `[-lahRSt] [path...]` — List directory contents (multi-column color grid on TTY, 1-per-line when piped)
- `tree [-a] [-L depth] [path]` — Render directory hierarchy as a tree
- `mkdir` (`md`) `[-p] <dir...>` — Create directories
- `rmdir` (`rd`) `<dir...>` — Remove empty directories
- `touch <file...>` — Create empty files or update timestamps
- `cat` (`type`) `[-n] [file...]` — Print file contents or stdin (`-n` numbers lines)
- `cp` (`copy`) `[-r] <src...> <dst>` — Copy files or directory trees
- `mv` (`move`, `ren`) `<src...> <dst>` — Move or rename files and directories
- `rm` (`del`, `erase`) `[-rf] <path...>` — Remove files or directory trees
- `head [-n count] [file...]`, `tail [-n count] [file...]` — Print first or last `N` lines
- `wc [-lwc] [file...]` — Count lines, words, and bytes
- `find [path] [-name pattern] [-type f|d]` — Walk filesystem matching name/type
- `stat <path...>` — Display file metadata and timestamps
- `du [-sh] [path...]` — Estimate file and directory disk usage
- `basename <path> [suffix]`, `dirname <path>`, `realpath <path...>` — Path manipulation utilities

### Text & Streams
- `echo [-ne] [text...]` — Print arguments (`-n` omits newline, `-e` enables `\n`, `\t`, etc.)
- `printf <format> [args...]` — Formatted output with escape sequences
- `grep` (`findstr`) `[-invcr] <pattern> [path...]` — Regex search across files, directories, or stdin
- `sort [-rnu] [file...]` — Sort lines (`-r` reverse, `-n` numeric, `-u` unique)
- `uniq [-cd] [file...]` — Collapse adjacent duplicate lines
- `cut [-d delim] -f <fields> [file...]` — Extract delimited fields (e.g. `-f 1,3-5`)
- `tr [-d] <set1> [set2]` — Translate or delete characters from stdin
- `tee [-a] [file...]` — Mirror stdin to stdout and files
- `seq [first [incr]] last` — Generate integer sequences
- `sha256sum [file...]` — Compute SHA-256 digests for files or stdin

### System & Process
- `ps` (`tasklist`) `[filter]` — List running processes (PID, PPID, threads, executable)
- `kill` (`taskkill`) `<pid...>` — Terminate processes by PID
- `pkill <name_pattern>` — Terminate running processes matching a name substring
- `sleep <seconds | duration>` — Pause for a duration (interruptible via `Ctrl+C`)
- `df [-h]` — Report mounted drive capacities and free space
- `sysinfo` (`systeminfo`) — Display host, user, OS/arch, CPU cores, memory usage, and uptime
- `uptime`, `whoami`, `hostname`, `uname` (`ver`) `[-a]`, `date [+format]`
- `which` (`where`) `<command...>` — Resolve alias, built-in, or `PATH` binary

### Shell & Environment
- `help [command]` — List all built-ins or detailed help for one command
- `clear` (`cls`) — Clear screen
- `env` (`printenv`) `[name]`, `export` (`set`) `[KEY=VALUE ...]`, `unset <KEY...>`
- `alias [name=value ...]`, `unalias <name...>` — Manage command aliases (`ll` and `la` are pre-configured)
- `history [-c | count]` — Inspect or clear command history
- `source` (`.`) `<script_file>` — Execute commands in the current shell context
- `time <command> [args...]` — Measure command execution wall time
- `metrics` (`stats`) `[--json | --reset]` — Runtime telemetry (command counts, parse/exec totals, avg/p95/max latency, Go heap & GC stats)
- `true`, `false`, `exit` (`quit`) `[code]`

---

## Configuration

- **`~/.myshellrc`**: Executed automatically on startup if present (ideal for custom `alias` and `export` entries).
- **`~/.myshell_history`**: Stores up to the most recent 1,000 non-duplicate commands across sessions.

---

## Engineering & Verification

### Running Checks

```powershell
# Static analysis
go vet ./...

# Full test suite with race detector enabled
$env:CGO_ENABLED="1"; go test -race -v ./...

# Coverage profile
go test -coverprofile=coverage.out ./...; go tool cover -func=coverage.out

# Full benchmark suite across all packages
go test -bench . -benchmem -run NONE ./...
```

### Benchmark Snapshot

Measured on `windows/amd64` (13th Gen Intel Core i5-13450HX):

| Benchmark | Latency | Memory / Op | Allocations / Op |
| --- | --- | --- | --- |
| `BenchmarkSplitChain-16` | ~2.55 µs/op | 344 B/op | 12 allocs/op |
| `BenchmarkParsePipeline-16` | ~8.46 µs/op | 1,872 B/op | 34 allocs/op |
| `BenchmarkEvalPipeline-16` (4-stage pipeline) | ~288.5 µs/op | 204 KB/op | 88 allocs/op |
| `BenchmarkGrepPipeline-16` (`seq 200 \| grep`) | ~767.5 µs/op | 69.6 KB/op | 247 allocs/op |
| `BenchmarkSortUniq-16` (`seq 100 \| sort \| uniq`) | ~758.8 µs/op | 149.7 KB/op | 445 allocs/op |
| `BenchmarkEditorReadLine-16` | ~32.3 µs/op | 5.3 KB/op | 64 allocs/op |
| `BenchmarkDefaultCompleter-16` (TTL-cached `PATH`) | ~992.7 µs/op | 15.3 KB/op | 37 allocs/op |

> Adding a 30-second TTL in-memory `PATH` executable cache in `internal/lineedit` cut Tab completion latency from **76.0 ms** (`2.43 MB`, `29,934 allocs`) down to **0.99 ms** (`15.3 KB`, `37 allocs`)—a **76× speedup**.

### Design Trade-offs

1. **Per-statement lazy parsing (`SplitChain` → `ParsePipeline`)**: Rather than expanding `$VAR` across an entire `;`/`&&`/`||` line upfront, Myshell splits top-level chain operators first (preserving quotes and `$(...)` boundaries) and expands each pipeline right before execution. This keeps `export X=1 && echo $X` and `false; echo $?` exact without needing a heavyweight AST evaluator.
2. **Windows backslash preservation**: In unquoted tokens, `\` only acts as an escape character when followed by a shell metacharacter (` `, `"`, `'`, `|`, `&`, `;`, `<`, `>`, `$`, `\`, `#`), allowing `cd C:\Users\Name` to work naturally without breaking POSIX escapes.
3. **Cooked-mode restoration around child processes**: Raw VT mode is active exclusively while `lineedit.Editor.ReadLine()` waits for prompt input, then restored before `Shell.Eval` executes any command so external console apps receive standard input and Ctrl+C signals.
