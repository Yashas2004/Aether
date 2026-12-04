package shell

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"myshell/internal/parser"
)

const maxSubstDepth = 16

// IsBrokenPipe reports whether err represents a downstream pipeline reader closing early.
func IsBrokenPipe(err error) bool {
	return errors.Is(err, io.ErrClosedPipe)
}

// IO holds the active standard streams for a command invocation.
type IO struct {
	In    io.Reader
	Out   io.Writer
	Err   io.Writer
	IsTTY bool
}

// BuiltinFunc executes a built-in command and returns its exit status.
type BuiltinFunc func(ctx context.Context, sh *Shell, args []string, ioCfg IO) int

// BuiltinSpec describes a built-in command and its metadata for help output.
type BuiltinSpec struct {
	Name     string
	Aliases  []string
	Category string
	Usage    string
	Summary  string
	Run      BuiltinFunc
}

// Shell encapsulates interpreter state, environment, aliases, history, and built-ins.
type Shell struct {
	mu           sync.RWMutex
	builtins     map[string]*BuiltinSpec
	builtinList  []*BuiltinSpec
	Aliases      map[string]string
	History      []string
	DirStack     []string
	PrevDir      string
	LastExitCode int
	ShouldExit   bool
	ExitCode     int
	ColorEnabled bool
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	IsTTY        bool
	Metrics      *Metrics
	substDepth   int
}

// New creates a new Shell instance with default streams and built-in aliases.
func New(in io.Reader, out, errOut io.Writer, isTTY bool) *Shell {
	wd, _ := os.Getwd()
	sh := &Shell{
		builtins:     make(map[string]*BuiltinSpec),
		Aliases:      make(map[string]string),
		PrevDir:      wd,
		ColorEnabled: isTTY,
		Stdin:        in,
		Stdout:       out,
		Stderr:       errOut,
		IsTTY:        isTTY,
		Metrics:      newMetrics(),
	}
	return sh
}

// RegisterBuiltin registers a built-in command and any alternate names.
func (sh *Shell) RegisterBuiltin(spec BuiltinSpec) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	s := spec
	sh.builtins[s.Name] = &s
	for _, a := range s.Aliases {
		sh.builtins[a] = &s
	}
	sh.builtinList = append(sh.builtinList, &s)
}

// LookupBuiltin finds a built-in by name or alias.
func (sh *Shell) LookupBuiltin(name string) (*BuiltinSpec, bool) {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	if runtime.GOOS == "windows" {
		if b, ok := sh.builtins[strings.ToLower(name)]; ok {
			return b, true
		}
	}
	b, ok := sh.builtins[name]
	return b, ok
}

// Builtins returns all unique registered built-ins sorted by category then name.
func (sh *Shell) Builtins() []*BuiltinSpec {
	sh.mu.RLock()
	out := make([]*BuiltinSpec, len(sh.builtinList))
	copy(out, sh.builtinList)
	sh.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// CommandNames returns all registered built-in names, built-in aliases, and user aliases.
func (sh *Shell) CommandNames() []string {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	seen := make(map[string]bool, len(sh.builtins)+len(sh.Aliases))
	var names []string
	for k := range sh.builtins {
		if !seen[k] {
			seen[k] = true
			names = append(names, k)
		}
	}
	for k := range sh.Aliases {
		if !seen[k] {
			seen[k] = true
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names
}

// SetAlias sets an alias safely.
func (sh *Shell) SetAlias(name, value string) {
	sh.mu.Lock()
	sh.Aliases[name] = value
	sh.mu.Unlock()
}

// GetAlias retrieves an alias safely.
func (sh *Shell) GetAlias(name string) (string, bool) {
	sh.mu.RLock()
	v, ok := sh.Aliases[name]
	sh.mu.RUnlock()
	return v, ok
}

// DeleteAlias removes an alias safely.
func (sh *Shell) DeleteAlias(name string) bool {
	sh.mu.Lock()
	_, ok := sh.Aliases[name]
	if ok {
		delete(sh.Aliases, name)
	}
	sh.mu.Unlock()
	return ok
}

// AliasesCopy returns a snapshot copy of all user aliases.
func (sh *Shell) AliasesCopy() map[string]string {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	cp := make(map[string]string, len(sh.Aliases))
	for k, v := range sh.Aliases {
		cp[k] = v
	}
	return cp
}

// HistoryCopy returns a snapshot copy of command history.
func (sh *Shell) HistoryCopy() []string {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	cp := make([]string, len(sh.History))
	copy(cp, sh.History)
	return cp
}

// ClearHistory clears recorded command history.
func (sh *Shell) ClearHistory() {
	sh.mu.Lock()
	sh.History = nil
	sh.mu.Unlock()
}

// LookupEnv resolves an environment variable (exact match, with case-insensitive fallback on Windows).
func (sh *Shell) LookupEnv(name string) (string, bool) {
	if val, ok := os.LookupEnv(name); ok {
		return val, true
	}
	if runtime.GOOS == "windows" {
		upper := strings.ToUpper(name)
		for _, entry := range os.Environ() {
			k, v, found := strings.Cut(entry, "=")
			if found && strings.ToUpper(k) == upper {
				return v, true
			}
		}
	}
	return "", false
}

// AddHistory records a non-empty command line into shell history.
func (sh *Shell) AddHistory(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if n := len(sh.History); n > 0 && sh.History[n-1] == trimmed {
		return
	}
	sh.History = append(sh.History, trimmed)
}

// LoadHistory loads saved history lines from disk if present.
func (sh *Shell) LoadHistory(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			sh.History = append(sh.History, line)
		}
	}
}

// SaveHistory persists the recent command history to disk.
func (sh *Shell) SaveHistory(path string) error {
	const maxHistory = 1000
	sh.mu.RLock()
	start := 0
	if len(sh.History) > maxHistory {
		start = len(sh.History) - maxHistory
	}
	content := strings.Join(sh.History[start:], "\n")
	sh.mu.RUnlock()
	if content != "" {
		content += "\n"
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// ExpandHistory expands `!!` and `!n` references at the start of a command line.
func (sh *Shell) ExpandHistory(line string) (string, bool, error) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "!") || len(trimmed) < 2 {
		return line, false, nil
	}
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	if strings.HasPrefix(trimmed, "!!") {
		if len(sh.History) == 0 {
			return "", false, fmt.Errorf("history: no previous command")
		}
		rest := trimmed[2:]
		return sh.History[len(sh.History)-1] + rest, true, nil
	}
	// Check !n (1-based index)
	end := 1
	for end < len(trimmed) && trimmed[end] >= '0' && trimmed[end] <= '9' {
		end++
	}
	if end == 1 {
		return line, false, nil
	}
	idx, err := strconv.Atoi(trimmed[1:end])
	if err != nil || idx < 1 || idx > len(sh.History) {
		return "", false, fmt.Errorf("history: event %s not found", trimmed[:end])
	}
	return sh.History[idx-1] + trimmed[end:], true, nil
}

// Eval parses and executes a full command line (with chaining, pipelines, and redirections).
func (sh *Shell) Eval(ctx context.Context, line string) int {
	expanded, changed, err := sh.ExpandHistory(line)
	if err != nil {
		fmt.Fprintln(sh.Stderr, err)
		sh.LastExitCode = 1
		return 1
	}
	if changed {
		fmt.Fprintln(sh.Stdout, expanded)
		line = expanded
	}

	splitStart := time.Now()
	rawItems, err := parser.SplitChain(line)
	if sh.Metrics != nil {
		sh.Metrics.recordParse(time.Since(splitStart))
	}
	if err != nil {
		fmt.Fprintf(sh.Stderr, "myshell: %v\n", err)
		sh.LastExitCode = 2
		return 2
	}
	if len(rawItems) == 0 {
		return sh.LastExitCode
	}

	runSegment := func(raw string) (int, bool) {
		pStart := time.Now()
		opts := parser.Options{
			Lookup:   sh.LookupEnv,
			LastExit: sh.LastExitCode,
			CmdSubst: func(cmdStr string) (string, error) {
				return sh.evalCommandSubst(ctx, cmdStr)
			},
		}
		pl, parseErr := parser.ParsePipelineWithOptions(raw, opts)
		if sh.Metrics != nil {
			sh.Metrics.recordParse(time.Since(pStart))
		}
		if parseErr != nil {
			fmt.Fprintf(sh.Stderr, "myshell: %v\n", parseErr)
			sh.LastExitCode = 2
			return 2, false
		}
		eStart := time.Now()
		code := sh.execPipeline(ctx, pl)
		if sh.Metrics != nil {
			sh.Metrics.recordExec(time.Since(eStart), code)
		}
		sh.LastExitCode = code
		return code, true
	}

	for i := 0; i < len(rawItems); i++ {
		item := rawItems[i]
		code, ok := runSegment(item.Raw)
		if !ok {
			return code
		}
		if sh.ShouldExit || ctx.Err() != nil {
			return code
		}
		if i+1 >= len(rawItems) {
			break
		}
		if item.Op == parser.ChainAnd && code != 0 {
			return sh.continueChainAfterFailure(ctx, rawItems, i+1, runSegment)
		}
		if item.Op == parser.ChainOr && code == 0 {
			return sh.continueChainAfterSuccess(ctx, rawItems, i+1, runSegment)
		}
	}
	return sh.LastExitCode
}

func (sh *Shell) continueChainAfterFailure(ctx context.Context, items []parser.RawChainItem, idx int, runSegment func(string) (int, bool)) int {
	for idx < len(items) {
		op := items[idx-1].Op
		if op == parser.ChainSeq || op == parser.ChainOr {
			code, ok := runSegment(items[idx].Raw)
			if !ok {
				return code
			}
			if sh.ShouldExit || ctx.Err() != nil {
				return code
			}
			if idx+1 < len(items) {
				if items[idx].Op == parser.ChainAnd && code != 0 {
					idx++
					continue
				}
				if items[idx].Op == parser.ChainOr && code == 0 {
					return sh.continueChainAfterSuccess(ctx, items, idx+1, runSegment)
				}
			}
		}
		idx++
	}
	return sh.LastExitCode
}

func (sh *Shell) continueChainAfterSuccess(ctx context.Context, items []parser.RawChainItem, idx int, runSegment func(string) (int, bool)) int {
	for idx < len(items) {
		op := items[idx-1].Op
		if op == parser.ChainSeq || op == parser.ChainAnd {
			code, ok := runSegment(items[idx].Raw)
			if !ok {
				return code
			}
			if sh.ShouldExit || ctx.Err() != nil {
				return code
			}
			if idx+1 < len(items) {
				if items[idx].Op == parser.ChainAnd && code != 0 {
					return sh.continueChainAfterFailure(ctx, items, idx+1, runSegment)
				}
				if items[idx].Op == parser.ChainOr && code == 0 {
					idx++
					continue
				}
			}
		}
		idx++
	}
	return sh.LastExitCode
}

// ExecuteScript runs commands line-by-line from a script file (e.g., .myshellrc or source).
func (sh *Shell) ExecuteScript(ctx context.Context, path string) int {
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(sh.Stderr, "source: %v\n", err)
		return 1
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	code := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		code = sh.Eval(ctx, line)
		if sh.ShouldExit || ctx.Err() != nil {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(sh.Stderr, "source: %v\n", err)
		return 1
	}
	return code
}

func (sh *Shell) evalCommandSubst(ctx context.Context, cmdStr string) (string, error) {
	if sh.substDepth >= maxSubstDepth {
		return "", fmt.Errorf("maximum command substitution depth (%d) exceeded", maxSubstDepth)
	}
	if sh.Metrics != nil {
		sh.Metrics.substitutionsRun.Add(1)
	}
	var capture bytes.Buffer
	sub := &Shell{
		builtins:     sh.builtins,
		builtinList:  sh.builtinList,
		Aliases:      sh.AliasesCopy(),
		PrevDir:      sh.PrevDir,
		LastExitCode: sh.LastExitCode,
		ColorEnabled: false,
		Stdin:        sh.Stdin,
		Stdout:       &capture,
		Stderr:       sh.Stderr,
		IsTTY:        false,
		Metrics:      sh.Metrics,
		substDepth:   sh.substDepth + 1,
	}
	code := sub.Eval(ctx, cmdStr)
	sh.LastExitCode = code
	return capture.String(), nil
}

func (sh *Shell) expandAliases(args []string) []string {
	if len(args) == 0 {
		return args
	}
	seen := make(map[string]bool)
	cur := append([]string(nil), args...)
	for i := 0; i < 8; i++ {
		aliasVal, ok := sh.GetAlias(cur[0])
		if !ok || seen[cur[0]] {
			break
		}
		seen[cur[0]] = true
		pl, err := parser.ParsePipeline(aliasVal, sh.LookupEnv, sh.LastExitCode)
		if err != nil || len(pl.Commands) == 0 {
			break
		}
		replacement := pl.Commands[0].Args
		if len(replacement) == 0 {
			break
		}
		cur = append(append([]string(nil), replacement...), cur[1:]...)
	}
	return cur
}

func (sh *Shell) execPipeline(ctx context.Context, pl parser.Pipeline) int {
	n := len(pl.Commands)
	if n == 0 {
		return 0
	}

	if n == 1 {
		return sh.execSingle(ctx, pl.Commands[0], IO{
			In:    sh.Stdin,
			Out:   sh.Stdout,
			Err:   sh.Stderr,
			IsTTY: sh.IsTTY,
		})
	}

	if sh.Metrics != nil {
		sh.Metrics.pipelinesRun.Add(1)
	}

	// Connect stages via io.Pipe.
	type stagePipes struct {
		r *io.PipeReader
		w *io.PipeWriter
	}
	pipes := make([]stagePipes, n-1)
	for i := 0; i < n-1; i++ {
		r, w := io.Pipe()
		pipes[i] = stagePipes{r: r, w: w}
	}

	codes := make([]int, n)
	var wg sync.WaitGroup
	wg.Add(n)

	for i := 0; i < n; i++ {
		idx := i
		cmd := pl.Commands[idx]
		stageIO := IO{
			In:    sh.Stdin,
			Out:   sh.Stdout,
			Err:   sh.Stderr,
			IsTTY: false,
		}
		if idx > 0 {
			stageIO.In = pipes[idx-1].r
		}
		if idx < n-1 {
			stageIO.Out = pipes[idx].w
		}

		go func() {
			defer wg.Done()
			code := sh.execSingle(ctx, cmd, stageIO)
			codes[idx] = code
			if idx < n-1 {
				_ = pipes[idx].w.Close()
			}
			if idx > 0 {
				_ = pipes[idx-1].r.Close()
			}
		}()
	}

	wg.Wait()
	return codes[n-1]
}

func (sh *Shell) execSingle(ctx context.Context, cmd parser.Command, baseIO IO) int {
	args := sh.expandAliases(cmd.Args)
	if len(args) == 0 {
		return 0
	}

	// Support Windows drive switching like "D:" or "C:"
	if runtime.GOOS == "windows" && len(args) == 1 && isDriveSwitch(args[0]) {
		target := strings.ToUpper(args[0]) + string(filepath.Separator)
		if err := os.Chdir(target); err != nil {
			fmt.Fprintf(baseIO.Err, "cd: %v\n", err)
			return 1
		}
		return 0
	}

	ioCfg, closers, err := applyRedirects(cmd.Redirects, baseIO)
	if err != nil {
		fmt.Fprintf(baseIO.Err, "myshell: %v\n", err)
		return 1
	}
	defer func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}()

	if b, ok := sh.LookupBuiltin(args[0]); ok {
		if sh.Metrics != nil {
			sh.Metrics.builtinsRun.Add(1)
		}
		return b.Run(ctx, sh, args, ioCfg)
	}

	if sh.Metrics != nil {
		sh.Metrics.externalsRun.Add(1)
	}
	return sh.execExternal(ctx, args, ioCfg)
}

// ExecArgs executes a pre-parsed argument list (builtin or external) with the given IO streams.
func (sh *Shell) ExecArgs(ctx context.Context, args []string, ioCfg IO) int {
	if len(args) == 0 {
		return 0
	}
	expanded := sh.expandAliases(args)
	if b, ok := sh.LookupBuiltin(expanded[0]); ok {
		if sh.Metrics != nil {
			sh.Metrics.builtinsRun.Add(1)
		}
		return b.Run(ctx, sh, expanded, ioCfg)
	}
	if sh.Metrics != nil {
		sh.Metrics.externalsRun.Add(1)
	}
	return sh.execExternal(ctx, expanded, ioCfg)
}

func isDriveSwitch(s string) bool {
	if len(s) != 2 || s[1] != ':' {
		return false
	}
	c := s[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func applyRedirects(redirects []parser.Redirect, base IO) (IO, []io.Closer, error) {
	out := base
	var closers []io.Closer
	closeAll := func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}

	for _, r := range redirects {
		switch r.Kind {
		case parser.RedirectIn:
			f, err := os.Open(r.Target)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.In = f

		case parser.RedirectOut:
			f, err := os.Create(r.Target)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.Out = f
			out.IsTTY = false

		case parser.RedirectAppend:
			f, err := os.OpenFile(r.Target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.Out = f
			out.IsTTY = false

		case parser.RedirectErrOut:
			f, err := os.Create(r.Target)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.Err = f

		case parser.RedirectErrAppend:
			f, err := os.OpenFile(r.Target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.Err = f

		case parser.RedirectBothOut:
			f, err := os.Create(r.Target)
			if err != nil {
				closeAll()
				return out, nil, err
			}
			closers = append(closers, f)
			out.Out = f
			out.Err = f
			out.IsTTY = false

		case parser.RedirectErrToOut:
			out.Err = out.Out

		case parser.RedirectOutToErr:
			out.Out = out.Err
			out.IsTTY = false
		}
	}
	return out, closers, nil
}

func (sh *Shell) execExternal(ctx context.Context, args []string, ioCfg IO) int {
	name := args[0]
	resolved, err := exec.LookPath(name)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "myshell: command not found: %s\n", name)
		return 127
	}

	ext := strings.ToLower(filepath.Ext(resolved))
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" && (ext == ".bat" || ext == ".cmd") {
		cmdArgs := append([]string{"/C", resolved}, args[1:]...)
		cmd = exec.CommandContext(ctx, "cmd.exe", cmdArgs...)
	} else {
		cmd = exec.CommandContext(ctx, resolved, args[1:]...)
	}

	cmd.Stdin = ioCfg.In
	cmd.Stdout = ioCfg.Out
	cmd.Stderr = ioCfg.Err

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		if ctx.Err() != nil {
			return 130
		}
		fmt.Fprintf(ioCfg.Err, "myshell: %s: %v\n", name, err)
		return 1
	}
	return 0
}

// FormatPrompt builds the interactive prompt string.
func (sh *Shell) FormatPrompt() string {
	wd, err := os.Getwd()
	if err != nil {
		wd = "?"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if strings.EqualFold(wd, home) {
			wd = "~"
		} else if len(wd) > len(home) && strings.EqualFold(wd[:len(home)], home) && (wd[len(home)] == '\\' || wd[len(home)] == '/') {
			wd = "~" + wd[len(home):]
		}
	}

	user := os.Getenv("USERNAME")
	if user == "" {
		user = os.Getenv("USER")
	}
	if user == "" {
		user = "user"
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "localhost"
	}

	if !sh.ColorEnabled {
		if sh.LastExitCode != 0 {
			return fmt.Sprintf("[%d] %s@%s %s > ", sh.LastExitCode, user, host, wd)
		}
		return fmt.Sprintf("%s@%s %s > ", user, host, wd)
	}

	const (
		reset  = "\033[0m"
		cyan   = "\033[36m"
		green  = "\033[32m"
		yellow = "\033[33m"
		red    = "\033[31m"
		bold   = "\033[1m"
	)

	status := ""
	if sh.LastExitCode != 0 {
		status = fmt.Sprintf("%s[%d]%s ", red, sh.LastExitCode, reset)
	}
	return fmt.Sprintf("%s%s%s@%s%s %s%s%s %s>%s ",
		status, bold+green, user, host, reset,
		cyan, wd, reset,
		yellow, reset)
}
