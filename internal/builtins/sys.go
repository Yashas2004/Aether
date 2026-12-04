package builtins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"myshell/internal/platform"
	"myshell/internal/shell"
)

func registerSys(sh *shell.Shell) {
	specs := []shell.BuiltinSpec{
		{
			Name:     "ps",
			Aliases:  []string{"tasklist"},
			Category: "System & Process",
			Usage:    "ps [filter]",
			Summary:  "List running processes (optionally filtered by name)",
			Run:      cmdPs,
		},
		{
			Name:     "kill",
			Aliases:  []string{"taskkill"},
			Category: "System & Process",
			Usage:    "kill <pid...>",
			Summary:  "Terminate processes by PID",
			Run:      cmdKill,
		},
		{
			Name:     "pkill",
			Category: "System & Process",
			Usage:    "pkill <name_pattern>",
			Summary:  "Terminate running processes matching a name substring",
			Run:      cmdPkill,
		},
		{
			Name:     "sleep",
			Category: "System & Process",
			Usage:    "sleep <seconds | duration>",
			Summary:  "Pause for a duration (e.g. sleep 2, sleep 500ms); Ctrl+C interrupts",
			Run:      cmdSleep,
		},
		{
			Name:     "df",
			Category: "System & Process",
			Usage:    "df [-h]",
			Summary:  "Report disk space usage across drives (-h human-readable)",
			Run:      cmdDf,
		},
		{
			Name:     "sysinfo",
			Aliases:  []string{"systeminfo"},
			Category: "System & Process",
			Usage:    "sysinfo",
			Summary:  "Display OS, CPU, memory, and uptime summary",
			Run:      cmdSysinfo,
		},
		{
			Name:     "uptime",
			Category: "System & Process",
			Usage:    "uptime",
			Summary:  "Show how long the system has been running",
			Run:      cmdUptime,
		},
		{
			Name:     "whoami",
			Category: "System & Process",
			Usage:    "whoami",
			Summary:  "Print the current user name",
			Run:      cmdWhoami,
		},
		{
			Name:     "hostname",
			Category: "System & Process",
			Usage:    "hostname",
			Summary:  "Print the system hostname",
			Run:      cmdHostname,
		},
		{
			Name:     "uname",
			Aliases:  []string{"ver"},
			Category: "System & Process",
			Usage:    "uname [-a]",
			Summary:  "Print OS and architecture information",
			Run:      cmdUname,
		},
		{
			Name:     "date",
			Category: "System & Process",
			Usage:    "date [+format]",
			Summary:  "Print the current date and time",
			Run:      cmdDate,
		},
		{
			Name:     "which",
			Aliases:  []string{"where"},
			Category: "System & Process",
			Usage:    "which <command...>",
			Summary:  "Locate a command (alias, built-in, or PATH executable)",
			Run:      cmdWhich,
		},
		{
			Name:     "clear",
			Aliases:  []string{"cls"},
			Category: "Shell & Environment",
			Usage:    "clear",
			Summary:  "Clear the terminal screen",
			Run:      cmdClear,
		},
		{
			Name:     "env",
			Aliases:  []string{"printenv"},
			Category: "Shell & Environment",
			Usage:    "env [name]",
			Summary:  "Display all environment variables or a specific variable",
			Run:      cmdEnv,
		},
		{
			Name:     "export",
			Aliases:  []string{"set"},
			Category: "Shell & Environment",
			Usage:    "export [KEY=VALUE ...]",
			Summary:  "Set environment variables (or list all if no args)",
			Run:      cmdExport,
		},
		{
			Name:     "unset",
			Category: "Shell & Environment",
			Usage:    "unset <KEY...>",
			Summary:  "Remove environment variables",
			Run:      cmdUnset,
		},
		{
			Name:     "alias",
			Category: "Shell & Environment",
			Usage:    "alias [name=value ...]",
			Summary:  "Define or list command aliases",
			Run:      cmdAlias,
		},
		{
			Name:     "unalias",
			Category: "Shell & Environment",
			Usage:    "unalias <name...>",
			Summary:  "Remove defined command aliases",
			Run:      cmdUnalias,
		},
		{
			Name:     "history",
			Category: "Shell & Environment",
			Usage:    "history [-c | count]",
			Summary:  "Display or clear command history (use !! or !n to re-run)",
			Run:      cmdHistory,
		},
		{
			Name:     "source",
			Aliases:  []string{"."},
			Category: "Shell & Environment",
			Usage:    "source <script_file>",
			Summary:  "Execute commands from a file in the current shell",
			Run:      cmdSource,
		},
		{
			Name:     "time",
			Category: "Shell & Environment",
			Usage:    "time <command> [args...]",
			Summary:  "Measure execution duration of a command",
			Run:      cmdTime,
		},
		{
			Name:     "metrics",
			Aliases:  []string{"stats"},
			Category: "Shell & Environment",
			Usage:    "metrics [--json | --reset]",
			Summary:  "Display shell execution telemetry, latency percentiles, and Go memory stats",
			Run:      cmdMetrics,
		},
		{
			Name:     "true",
			Category: "Shell & Environment",
			Usage:    "true",
			Summary:  "Return exit code 0",
			Run:      func(_ context.Context, _ *shell.Shell, _ []string, _ shell.IO) int { return 0 },
		},
		{
			Name:     "false",
			Category: "Shell & Environment",
			Usage:    "false",
			Summary:  "Return exit code 1",
			Run:      func(_ context.Context, _ *shell.Shell, _ []string, _ shell.IO) int { return 1 },
		},
		{
			Name:     "exit",
			Aliases:  []string{"quit"},
			Category: "Shell & Environment",
			Usage:    "exit [code]",
			Summary:  "Exit the shell with an optional exit code",
			Run:      cmdExit,
		},
		{
			Name:     "help",
			Category: "Shell & Environment",
			Usage:    "help [command]",
			Summary:  "Show available built-in commands or help for a specific command",
			Run:      cmdHelp,
		},
	}
	for _, s := range specs {
		sh.RegisterBuiltin(s)
	}
}

func cmdPs(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	procs, err := platform.ListProcesses()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "ps: %v\n", err)
		return 1
	}
	filter := ""
	if len(args) > 1 {
		filter = strings.ToLower(args[1])
	}
	sort.Slice(procs, func(i, j int) bool { return procs[i].PID < procs[j].PID })
	fmt.Fprintf(ioCfg.Out, "%7s  %7s  %7s  %s\n", "PID", "PPID", "THREADS", "NAME")
	for _, p := range procs {
		if filter != "" && !strings.Contains(strings.ToLower(p.Name), filter) {
			continue
		}
		fmt.Fprintf(ioCfg.Out, "%7d  %7d  %7d  %s\n", p.PID, p.PPID, p.Threads, p.Name)
	}
	return 0
}

func cmdKill(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: kill <pid...>")
		return 1
	}
	code := 0
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "-") {
			continue // ignore signal flags like -9 for POSIX convenience
		}
		pid, err := strconv.Atoi(a)
		if err != nil || pid <= 0 {
			fmt.Fprintf(ioCfg.Err, "kill: invalid PID '%s'\n", a)
			code = 1
			continue
		}
		proc, err := os.FindProcess(pid)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "kill: %v\n", err)
			code = 1
			continue
		}
		if err := proc.Kill(); err != nil {
			fmt.Fprintf(ioCfg.Err, "kill: PID %d: %v\n", pid, err)
			code = 1
		}
	}
	return code
}

func cmdPkill(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: pkill <name_pattern>")
		return 1
	}
	procs, err := platform.ListProcesses()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "pkill: %v\n", err)
		return 1
	}
	pattern := strings.ToLower(args[1])
	selfPID := uint32(os.Getpid())
	killed := 0
	for _, p := range procs {
		if p.PID == selfPID || p.PID == 0 {
			continue
		}
		if strings.Contains(strings.ToLower(p.Name), pattern) {
			proc, err := os.FindProcess(int(p.PID))
			if err != nil {
				continue
			}
			if err := proc.Kill(); err != nil {
				fmt.Fprintf(ioCfg.Err, "pkill: %s (%d): %v\n", p.Name, p.PID, err)
				continue
			}
			killed++
		}
	}
	if killed == 0 {
		return 1
	}
	return 0
}

func cmdSleep(ctx context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: sleep <seconds | duration>")
		return 1
	}
	var total time.Duration
	for _, a := range args[1:] {
		if d, err := time.ParseDuration(a); err == nil {
			total += d
			continue
		}
		secs, err := strconv.ParseFloat(a, 64)
		if err != nil || secs < 0 {
			fmt.Fprintf(ioCfg.Err, "sleep: invalid duration '%s'\n", a)
			return 1
		}
		total += time.Duration(secs * float64(time.Second))
	}
	timer := time.NewTimer(total)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 130
	case <-timer.C:
		return 0
	}
}

func cmdDf(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, _ := parseFlags(args[1:])
	human := flags['h']

	disks, err := platform.GetDisks()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "df: %v\n", err)
		return 1
	}
	fmt.Fprintf(ioCfg.Out, "%-8s %-10s %12s %12s %12s %6s\n", "Drive", "Type", "Size", "Used", "Avail", "Use%")
	for _, d := range disks {
		used := uint64(0)
		if d.Total >= d.Free {
			used = d.Total - d.Free
		}
		pct := 0.0
		if d.Total > 0 {
			pct = float64(used) * 100.0 / float64(d.Total)
		}
		fmt.Fprintf(ioCfg.Out, "%-8s %-10s %12s %12s %12s %5.1f%%\n",
			d.Mount,
			d.Type,
			formatSize(int64(d.Total), human),
			formatSize(int64(used), human),
			formatSize(int64(d.Available), human),
			pct,
		)
	}
	return 0
}

func cmdSysinfo(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	host, _ := os.Hostname()
	u, err := user.Current()
	userName := os.Getenv("USERNAME")
	if err == nil && u != nil {
		userName = u.Username
	}
	mem, memErr := platform.GetMemoryAndUptime()

	fmt.Fprintf(ioCfg.Out, "Host:      %s\n", host)
	fmt.Fprintf(ioCfg.Out, "User:      %s\n", userName)
	fmt.Fprintf(ioCfg.Out, "OS/Arch:   %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(ioCfg.Out, "CPUs:      %d\n", runtime.NumCPU())
	if memErr == nil && mem.TotalPhys > 0 {
		used := mem.TotalPhys - mem.AvailPhys
		fmt.Fprintf(ioCfg.Out, "Memory:    %s / %s (%d%% used)\n",
			formatSize(int64(used), true),
			formatSize(int64(mem.TotalPhys), true),
			mem.UsedPct,
		)
		fmt.Fprintf(ioCfg.Out, "Uptime:    %s\n", formatDuration(mem.Uptime))
	}
	return 0
}

func cmdUptime(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	mem, err := platform.GetMemoryAndUptime()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "uptime: %v\n", err)
		return 1
	}
	fmt.Fprintf(ioCfg.Out, "up %s (now %s)\n", formatDuration(mem.Uptime), time.Now().Format("15:04:05"))
	return 0
}

func formatDuration(d time.Duration) string {
	totalSec := int64(d.Seconds())
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	if days > 0 {
		return fmt.Sprintf("%dd %02dh %02dm %02ds", days, hours, mins, secs)
	}
	return fmt.Sprintf("%02dh %02dm %02ds", hours, mins, secs)
}

func cmdWhoami(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	if u, err := user.Current(); err == nil && u != nil {
		fmt.Fprintln(ioCfg.Out, u.Username)
		return 0
	}
	name := os.Getenv("USERNAME")
	if name == "" {
		name = os.Getenv("USER")
	}
	fmt.Fprintln(ioCfg.Out, name)
	return 0
}

func cmdHostname(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	host, err := os.Hostname()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "hostname: %v\n", err)
		return 1
	}
	fmt.Fprintln(ioCfg.Out, host)
	return 0
}

func cmdUname(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, _ := parseFlags(args[1:])
	if flags['a'] {
		host, _ := os.Hostname()
		fmt.Fprintf(ioCfg.Out, "Myshell (%s %s) host=%s go=%s\n", runtime.GOOS, runtime.GOARCH, host, runtime.Version())
		return 0
	}
	fmt.Fprintf(ioCfg.Out, "%s/%s\n", runtime.GOOS, runtime.GOARCH)
	return 0
}

func cmdDate(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	now := time.Now()
	if len(args) > 1 && strings.HasPrefix(args[1], "+") {
		fmt.Fprintln(ioCfg.Out, formatStrftime(now, args[1][1:]))
		return 0
	}
	fmt.Fprintln(ioCfg.Out, now.Format("Mon Jan 02 15:04:05 MST 2006"))
	return 0
}

func formatStrftime(t time.Time, f string) string {
	repl := strings.NewReplacer(
		"%Y", "2006",
		"%m", "01",
		"%d", "02",
		"%H", "15",
		"%M", "04",
		"%S", "05",
		"%a", "Mon",
		"%b", "Jan",
		"%Z", "MST",
	)
	return t.Format(repl.Replace(f))
}

func cmdWhich(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: which <command...>")
		return 1
	}
	code := 0
	for _, name := range args[1:] {
		if def, ok := sh.GetAlias(name); ok {
			fmt.Fprintf(ioCfg.Out, "%s: aliased to %s\n", name, def)
			continue
		}
		if b, ok := sh.LookupBuiltin(name); ok {
			fmt.Fprintf(ioCfg.Out, "%s: shell built-in (%s)\n", name, b.Name)
			continue
		}
		if p, err := exec.LookPath(name); err == nil {
			fmt.Fprintln(ioCfg.Out, p)
			continue
		}
		fmt.Fprintf(ioCfg.Err, "%s not found\n", name)
		code = 1
	}
	return code
}

func cmdClear(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	fmt.Fprint(ioCfg.Out, "\033[2J\033[H")
	return 0
}

func cmdEnv(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) > 1 {
		val, ok := sh.LookupEnv(args[1])
		if !ok {
			return 1
		}
		fmt.Fprintln(ioCfg.Out, val)
		return 0
	}
	env := os.Environ()
	sort.Strings(env)
	for _, e := range env {
		fmt.Fprintln(ioCfg.Out, e)
	}
	return 0
}

func cmdExport(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		env := os.Environ()
		sort.Strings(env)
		for _, e := range env {
			fmt.Fprintln(ioCfg.Out, e)
		}
		return 0
	}
	code := 0
	for _, item := range args[1:] {
		k, v, ok := strings.Cut(item, "=")
		if !ok || k == "" {
			fmt.Fprintf(ioCfg.Err, "export: expected KEY=VALUE, got '%s'\n", item)
			code = 1
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintf(ioCfg.Err, "export: %v\n", err)
			code = 1
		}
	}
	return code
}

func cmdUnset(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: unset <KEY...>")
		return 1
	}
	for _, k := range args[1:] {
		_ = os.Unsetenv(k)
	}
	return 0
}

func cmdAlias(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		aliases := sh.AliasesCopy()
		var keys []string
		for k := range aliases {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(ioCfg.Out, "alias %s='%s'\n", k, aliases[k])
		}
		return 0
	}

	code := 0
	for _, item := range args[1:] {
		if name, val, ok := strings.Cut(item, "="); ok {
			if name == "" {
				fmt.Fprintf(ioCfg.Err, "alias: invalid name in '%s'\n", item)
				code = 1
				continue
			}
			sh.SetAlias(name, val)
		} else {
			if val, ok := sh.GetAlias(item); ok {
				fmt.Fprintf(ioCfg.Out, "alias %s='%s'\n", item, val)
			} else {
				fmt.Fprintf(ioCfg.Err, "alias: %s: not found\n", item)
				code = 1
			}
		}
	}
	return code
}

func cmdUnalias(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: unalias <name...>")
		return 1
	}
	code := 0
	for _, name := range args[1:] {
		if !sh.DeleteAlias(name) {
			fmt.Fprintf(ioCfg.Err, "unalias: %s: not found\n", name)
			code = 1
		}
	}
	return code
}

func cmdHistory(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) > 1 && args[1] == "-c" {
		sh.ClearHistory()
		return 0
	}
	hist := sh.HistoryCopy()
	start := 0
	if len(args) > 1 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 {
			fmt.Fprintf(ioCfg.Err, "history: invalid count '%s'\n", args[1])
			return 1
		}
		if n < len(hist) {
			start = len(hist) - n
		}
	}
	for i := start; i < len(hist); i++ {
		fmt.Fprintf(ioCfg.Out, "%5d  %s\n", i+1, hist[i])
	}
	return 0
}

func cmdSource(ctx context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: source <script_file>")
		return 1
	}
	return sh.ExecuteScript(ctx, args[1])
}

func cmdTime(ctx context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: time <command> [args...]")
		return 1
	}
	start := time.Now()
	code := sh.ExecArgs(ctx, args[1:], ioCfg)
	elapsed := time.Since(start)
	fmt.Fprintf(ioCfg.Err, "\nelapsed: %s\n", elapsed.Round(time.Millisecond))
	return code
}

func cmdMetrics(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if sh.Metrics == nil {
		fmt.Fprintln(ioCfg.Err, "metrics: telemetry unavailable")
		return 1
	}
	jsonOut := false
	for _, a := range args[1:] {
		switch a {
		case "--reset":
			sh.Metrics.Reset()
			fmt.Fprintln(ioCfg.Out, "metrics reset")
			return 0
		case "--json":
			jsonOut = true
		default:
			fmt.Fprintf(ioCfg.Err, "metrics: unknown flag '%s'\n", a)
			return 1
		}
	}

	snap := sh.Metrics.Snapshot()
	if jsonOut {
		enc := json.NewEncoder(ioCfg.Out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(snap)
		return 0
	}

	fmt.Fprintf(ioCfg.Out, "Session Uptime:    %.2fs\n", snap.SessionUptimeSec)
	fmt.Fprintf(ioCfg.Out, "Commands Executed: %d (failed: %d)\n", snap.CommandsTotal, snap.FailedCommands)
	fmt.Fprintf(ioCfg.Out, "Dispatch Mix:      %d built-ins | %d external | %d pipelines | %d $(...) substs\n",
		snap.BuiltinsRun, snap.ExternalsRun, snap.PipelinesRun, snap.SubstitutionsRun)
	fmt.Fprintf(ioCfg.Out, "Parse Total:       %.3f ms\n", snap.ParseTotalMs)
	fmt.Fprintf(ioCfg.Out, "Exec Total:        %.3f ms (avg: %.3f ms, p95: %.3f ms, max: %.3f ms)\n",
		snap.ExecTotalMs, snap.AvgLatencyMs, snap.P95LatencyMs, snap.MaxLatencyMs)
	fmt.Fprintf(ioCfg.Out, "Go Runtime:        heap=%s total_alloc=%s gc=%d goroutines=%d\n",
		formatSize(int64(snap.HeapAllocBytes), true),
		formatSize(int64(snap.TotalAllocBytes), true),
		snap.NumGC,
		snap.NumGoroutine,
	)
	return 0
}

func cmdExit(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	code := sh.LastExitCode
	if len(args) > 1 {
		v, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "exit: numeric argument required: %s\n", args[1])
			code = 2
		} else {
			code = v
		}
	}
	sh.ShouldExit = true
	sh.ExitCode = code
	return code
}

func cmdHelp(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) > 1 {
		b, ok := sh.LookupBuiltin(args[1])
		if !ok {
			fmt.Fprintf(ioCfg.Err, "help: no built-in help for '%s'\n", args[1])
			return 1
		}
		fmt.Fprintf(ioCfg.Out, "Name:     %s\n", b.Name)
		if len(b.Aliases) > 0 {
			fmt.Fprintf(ioCfg.Out, "Aliases:  %s\n", strings.Join(b.Aliases, ", "))
		}
		fmt.Fprintf(ioCfg.Out, "Category: %s\n", b.Category)
		fmt.Fprintf(ioCfg.Out, "Usage:    %s\n", b.Usage)
		fmt.Fprintf(ioCfg.Out, "Summary:  %s\n", b.Summary)
		return 0
	}

	fmt.Fprintln(ioCfg.Out, "Myshell Built-in Commands (use 'help <cmd>' for details):")
	fmt.Fprintln(ioCfg.Out)

	curCat := ""
	for _, b := range sh.Builtins() {
		if b.Category != curCat {
			curCat = b.Category
			fmt.Fprintf(ioCfg.Out, "[%s]\n", curCat)
		}
		aliasNote := ""
		if len(b.Aliases) > 0 {
			aliasNote = fmt.Sprintf(" (aka %s)", strings.Join(b.Aliases, ", "))
		}
		fmt.Fprintf(ioCfg.Out, "  %-10s %-34s %s%s\n", b.Name, b.Usage, b.Summary, aliasNote)
	}
	fmt.Fprintln(ioCfg.Out)
	fmt.Fprintln(ioCfg.Out, "Operators: | (pipe), < > >> 2> 2>> &> 2>&1 (redirect), ; && || (chain), $(cmd), $VAR %VAR% ~ * ?")
	return 0
}
