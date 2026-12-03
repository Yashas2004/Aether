package builtins

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"myshell/internal/platform"
	"myshell/internal/shell"
)

func registerFS(sh *shell.Shell) {
	specs := []shell.BuiltinSpec{
		{
			Name:     "pwd",
			Category: "Navigation",
			Usage:    "pwd",
			Summary:  "Print the current working directory",
			Run:      cmdPwd,
		},
		{
			Name:     "cd",
			Aliases:  []string{"chdir"},
			Category: "Navigation",
			Usage:    "cd [dir | - | ~]",
			Summary:  "Change the current working directory",
			Run:      cmdCd,
		},
		{
			Name:     "pushd",
			Category: "Navigation",
			Usage:    "pushd <dir>",
			Summary:  "Push current directory onto stack and change to <dir>",
			Run:      cmdPushd,
		},
		{
			Name:     "popd",
			Category: "Navigation",
			Usage:    "popd",
			Summary:  "Pop directory from stack and change to it",
			Run:      cmdPopd,
		},
		{
			Name:     "dirs",
			Category: "Navigation",
			Usage:    "dirs",
			Summary:  "Display the directory stack",
			Run:      cmdDirs,
		},
		{
			Name:     "ls",
			Aliases:  []string{"dir"},
			Category: "Files & Directories",
			Usage:    "ls [-lahRSt] [path...]",
			Summary:  "List directory contents (-l long, -a hidden, -h human, -R recursive, -S size, -t time)",
			Run:      cmdLs,
		},
		{
			Name:     "tree",
			Category: "Files & Directories",
			Usage:    "tree [-a] [-L depth] [path]",
			Summary:  "Display directory structure as a tree",
			Run:      cmdTree,
		},
		{
			Name:     "mkdir",
			Aliases:  []string{"md"},
			Category: "Files & Directories",
			Usage:    "mkdir [-p] <dir...>",
			Summary:  "Create directories (-p creates parent directories as needed)",
			Run:      cmdMkdir,
		},
		{
			Name:     "rmdir",
			Aliases:  []string{"rd"},
			Category: "Files & Directories",
			Usage:    "rmdir <dir...>",
			Summary:  "Remove empty directories",
			Run:      cmdRmdir,
		},
		{
			Name:     "touch",
			Category: "Files & Directories",
			Usage:    "touch <file...>",
			Summary:  "Create empty files or update timestamps",
			Run:      cmdTouch,
		},
		{
			Name:     "cat",
			Aliases:  []string{"type"},
			Category: "Files & Directories",
			Usage:    "cat [-n] [file...]",
			Summary:  "Concatenate and print files (-n numbers output lines)",
			Run:      cmdCat,
		},
		{
			Name:     "cp",
			Aliases:  []string{"copy"},
			Category: "Files & Directories",
			Usage:    "cp [-r] <src...> <dst>",
			Summary:  "Copy files or directories (-r for recursive)",
			Run:      cmdCp,
		},
		{
			Name:     "mv",
			Aliases:  []string{"move", "ren"},
			Category: "Files & Directories",
			Usage:    "mv <src...> <dst>",
			Summary:  "Move or rename files and directories",
			Run:      cmdMv,
		},
		{
			Name:     "rm",
			Aliases:  []string{"del", "erase"},
			Category: "Files & Directories",
			Usage:    "rm [-rf] <path...>",
			Summary:  "Remove files or directories (-r recursive, -f ignore missing)",
			Run:      cmdRm,
		},
		{
			Name:     "head",
			Category: "Files & Directories",
			Usage:    "head [-n count] [file...]",
			Summary:  "Print the first N lines of files (default 10)",
			Run:      cmdHead,
		},
		{
			Name:     "tail",
			Category: "Files & Directories",
			Usage:    "tail [-n count] [file...]",
			Summary:  "Print the last N lines of files (default 10)",
			Run:      cmdTail,
		},
		{
			Name:     "wc",
			Category: "Files & Directories",
			Usage:    "wc [-lwc] [file...]",
			Summary:  "Count lines, words, and bytes",
			Run:      cmdWc,
		},
		{
			Name:     "find",
			Category: "Files & Directories",
			Usage:    "find [path] [-name pattern] [-type f|d]",
			Summary:  "Search for files and directories matching criteria",
			Run:      cmdFind,
		},
		{
			Name:     "stat",
			Category: "Files & Directories",
			Usage:    "stat <path...>",
			Summary:  "Display detailed file or directory metadata",
			Run:      cmdStat,
		},
		{
			Name:     "du",
			Category: "Files & Directories",
			Usage:    "du [-sh] [path...]",
			Summary:  "Estimate file and directory disk usage (-s summary, -h human-readable)",
			Run:      cmdDu,
		},
		{
			Name:     "basename",
			Category: "Files & Directories",
			Usage:    "basename <path> [suffix]",
			Summary:  "Strip directory and optional suffix from a path",
			Run:      cmdBasename,
		},
		{
			Name:     "dirname",
			Category: "Files & Directories",
			Usage:    "dirname <path>",
			Summary:  "Strip last component from a path",
			Run:      cmdDirname,
		},
		{
			Name:     "realpath",
			Category: "Files & Directories",
			Usage:    "realpath <path...>",
			Summary:  "Resolve canonical absolute file paths",
			Run:      cmdRealpath,
		},
	}
	for _, s := range specs {
		sh.RegisterBuiltin(s)
	}
}

func cmdPwd(_ context.Context, _ *shell.Shell, _ []string, ioCfg shell.IO) int {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "pwd: %v\n", err)
		return 1
	}
	fmt.Fprintln(ioCfg.Out, wd)
	return 0
}

func cmdCd(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	cur, _ := os.Getwd()
	var target string
	if len(args) < 2 {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "cd: %v\n", err)
			return 1
		}
		target = home
	} else if args[1] == "-" {
		if sh.PrevDir == "" {
			fmt.Fprintln(ioCfg.Err, "cd: OLDPWD not set")
			return 1
		}
		target = sh.PrevDir
		fmt.Fprintln(ioCfg.Out, target)
	} else {
		target = args[1]
	}

	if err := os.Chdir(target); err != nil {
		fmt.Fprintf(ioCfg.Err, "cd: %v\n", err)
		return 1
	}
	sh.PrevDir = cur
	return 0
}

func cmdPushd(_ context.Context, sh *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: pushd <dir>")
		return 1
	}
	cur, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "pushd: %v\n", err)
		return 1
	}
	if err := os.Chdir(args[1]); err != nil {
		fmt.Fprintf(ioCfg.Err, "pushd: %v\n", err)
		return 1
	}
	sh.PrevDir = cur
	sh.DirStack = append(sh.DirStack, cur)
	newWd, _ := os.Getwd()
	fmt.Fprintf(ioCfg.Out, "%s %s\n", newWd, strings.Join(sh.DirStack, " "))
	return 0
}

func cmdPopd(_ context.Context, sh *shell.Shell, _ []string, ioCfg shell.IO) int {
	if len(sh.DirStack) == 0 {
		fmt.Fprintln(ioCfg.Err, "popd: directory stack empty")
		return 1
	}
	cur, _ := os.Getwd()
	target := sh.DirStack[len(sh.DirStack)-1]
	if err := os.Chdir(target); err != nil {
		fmt.Fprintf(ioCfg.Err, "popd: %v\n", err)
		return 1
	}
	sh.DirStack = sh.DirStack[:len(sh.DirStack)-1]
	sh.PrevDir = cur
	fmt.Fprintln(ioCfg.Out, target)
	return 0
}

func cmdDirs(_ context.Context, sh *shell.Shell, _ []string, ioCfg shell.IO) int {
	cur, _ := os.Getwd()
	if len(sh.DirStack) == 0 {
		fmt.Fprintln(ioCfg.Out, cur)
		return 0
	}
	parts := append([]string{cur}, sh.DirStack...)
	fmt.Fprintln(ioCfg.Out, strings.Join(parts, " "))
	return 0
}

func cmdLs(ctx context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, paths := parseFlags(args[1:])
	if len(paths) == 0 {
		paths = []string{"."}
	}

	longFmt := flags['l']
	showAll := flags['a']
	human := flags['h']
	recursive := flags['R']
	sortSize := flags['S']
	sortTime := flags['t']

	type lsItem struct {
		name string
		info fs.FileInfo
	}

	var listDir func(dir string, showHeader bool) int
	listDir = func(dir string, showHeader bool) int {
		if ctx.Err() != nil {
			return 130
		}
		if showHeader {
			fmt.Fprintf(ioCfg.Out, "%s:\n", dir)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "ls: %v\n", err)
			return 1
		}

		var items []lsItem
		var subdirs []string
		for _, e := range entries {
			if !showAll && isHiddenName(e.Name()) {
				continue
			}
			fi, err := e.Info()
			if err != nil {
				continue
			}
			items = append(items, lsItem{name: e.Name(), info: fi})
		}

		sort.Slice(items, func(i, j int) bool {
			if sortSize && items[i].info.Size() != items[j].info.Size() {
				return items[i].info.Size() > items[j].info.Size()
			}
			if sortTime && !items[i].info.ModTime().Equal(items[j].info.ModTime()) {
				return items[i].info.ModTime().After(items[j].info.ModTime())
			}
			return strings.ToLower(items[i].name) < strings.ToLower(items[j].name)
		})

		if longFmt || !ioCfg.IsTTY {
			for _, it := range items {
				if err := printLsEntry(ioCfg, it.name, it.info, longFmt, human); err != nil {
					if shell.IsBrokenPipe(err) {
						return 0
					}
					return 1
				}
			}
		} else if len(items) > 0 {
			names := make([]string, len(items))
			rawLens := make([]int, len(items))
			for i, it := range items {
				disp, rlen := formatLsName(it.name, it.info, true)
				names[i] = disp
				rawLens[i] = rlen
			}
			printLsGrid(ioCfg.Out, names, rawLens, platform.TerminalWidth())
		}

		code := 0
		if recursive {
			for _, it := range items {
				if it.info.IsDir() {
					subdirs = append(subdirs, filepath.Join(dir, it.name))
				}
			}
			for _, sd := range subdirs {
				fmt.Fprintln(ioCfg.Out)
				if c := listDir(sd, true); c != 0 {
					code = c
				}
			}
		}
		return code
	}

	exitCode := 0
	for idx, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "ls: cannot access '%s': %v\n", p, err)
			exitCode = 1
			continue
		}
		if !info.IsDir() {
			if err := printLsEntry(ioCfg, info.Name(), info, longFmt, human); err != nil && !shell.IsBrokenPipe(err) {
				exitCode = 1
			}
			continue
		}
		if idx > 0 {
			fmt.Fprintln(ioCfg.Out)
		}
		if c := listDir(p, len(paths) > 1 || recursive); c != 0 {
			exitCode = c
		}
	}
	return exitCode
}

func formatLsName(name string, info fs.FileInfo, isTTY bool) (string, int) {
	if isTTY {
		if info.IsDir() {
			raw := name + string(filepath.Separator)
			return "\033[1;34m" + raw + "\033[0m", len([]rune(raw))
		}
		if strings.HasSuffix(strings.ToLower(name), ".exe") || (info.Mode()&0o111 != 0) {
			return "\033[1;32m" + name + "\033[0m", len([]rune(name))
		}
		return name, len([]rune(name))
	}
	if info.IsDir() {
		raw := name + "/"
		return raw, len([]rune(raw))
	}
	return name, len([]rune(name))
}

func printLsGrid(out io.Writer, formatted []string, rawLens []int, termWidth int) {
	if termWidth <= 0 {
		termWidth = 80
	}
	maxLen := 0
	for _, l := range rawLens {
		if l > maxLen {
			maxLen = l
		}
	}
	colWidth := maxLen + 2
	if colWidth > termWidth {
		colWidth = termWidth
	}
	cols := termWidth / colWidth
	if cols < 1 {
		cols = 1
	}
	rows := (len(formatted) + cols - 1) / cols
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			idx := c*rows + r
			if idx >= len(formatted) {
				continue
			}
			fmt.Fprint(out, formatted[idx])
			if c < cols-1 && (c+1)*rows+r < len(formatted) {
				pad := colWidth - rawLens[idx]
				if pad < 1 {
					pad = 1
				}
				fmt.Fprint(out, strings.Repeat(" ", pad))
			}
		}
		fmt.Fprintln(out)
	}
}

func printLsEntry(ioCfg shell.IO, name string, info fs.FileInfo, longFmt, human bool) error {
	displayName, _ := formatLsName(name, info, ioCfg.IsTTY)
	if !longFmt {
		_, err := fmt.Fprintln(ioCfg.Out, displayName)
		return err
	}
	sizeStr := formatSize(info.Size(), human)
	_, err := fmt.Fprintf(ioCfg.Out, "%s  %10s  %s  %s\n",
		info.Mode().String(),
		sizeStr,
		info.ModTime().Format("2006-01-02 15:04"),
		displayName,
	)
	return err
}

func cmdTree(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	showAll := false
	maxDepth := -1
	root := "."
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "-a":
			showAll = true
		case "-L":
			if i+1 >= len(args) {
				fmt.Fprintln(ioCfg.Err, "tree: -L requires a depth number")
				return 1
			}
			d, err := strconv.Atoi(args[i+1])
			if err != nil || d < 0 {
				fmt.Fprintf(ioCfg.Err, "tree: invalid depth '%s'\n", args[i+1])
				return 1
			}
			maxDepth = d
			i++
		default:
			root = args[i]
		}
	}

	info, err := os.Stat(root)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "tree: %v\n", err)
		return 1
	}
	fmt.Fprintln(ioCfg.Out, root)
	if !info.IsDir() {
		return 0
	}

	dirs, files := 0, 0
	var walk func(dir, prefix string, depth int)
	walk = func(dir, prefix string, depth int) {
		if maxDepth >= 0 && depth >= maxDepth {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintf(ioCfg.Out, "%s[error: %v]\n", prefix, err)
			return
		}
		var visible []fs.DirEntry
		for _, e := range entries {
			if !showAll && isHiddenName(e.Name()) {
				continue
			}
			visible = append(visible, e)
		}
		for i, e := range visible {
			isLast := i == len(visible)-1
			connector := "|-- "
			nextPrefix := prefix + "|   "
			if isLast {
				connector = "`-- "
				nextPrefix = prefix + "    "
			}
			name := e.Name()
			if e.IsDir() {
				dirs++
				if ioCfg.IsTTY {
					fmt.Fprintf(ioCfg.Out, "%s%s\033[1;34m%s\033[0m\n", prefix, connector, name)
				} else {
					fmt.Fprintf(ioCfg.Out, "%s%s%s/\n", prefix, connector, name)
				}
				walk(filepath.Join(dir, name), nextPrefix, depth+1)
			} else {
				files++
				fmt.Fprintf(ioCfg.Out, "%s%s%s\n", prefix, connector, name)
			}
		}
	}

	walk(root, "", 0)
	fmt.Fprintf(ioCfg.Out, "\n%d directories, %d files\n", dirs, files)
	return 0
}

func cmdMkdir(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, paths := parseFlags(args[1:])
	if len(paths) == 0 {
		fmt.Fprintln(ioCfg.Err, "usage: mkdir [-p] <dir...>")
		return 1
	}
	parents := flags['p']
	code := 0
	for _, p := range paths {
		var err error
		if parents {
			err = os.MkdirAll(p, 0o755)
		} else {
			err = os.Mkdir(p, 0o755)
		}
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "mkdir: %v\n", err)
			code = 1
		}
	}
	return code
}

func cmdRmdir(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: rmdir <dir...>")
		return 1
	}
	code := 0
	for _, p := range args[1:] {
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "rmdir: %v\n", err)
			code = 1
			continue
		}
		if !info.IsDir() {
			fmt.Fprintf(ioCfg.Err, "rmdir: '%s': not a directory\n", p)
			code = 1
			continue
		}
		if err := os.Remove(p); err != nil {
			fmt.Fprintf(ioCfg.Err, "rmdir: %v\n", err)
			code = 1
		}
	}
	return code
}

func cmdTouch(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: touch <file...>")
		return 1
	}
	code := 0
	for _, p := range args[1:] {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				fmt.Fprintf(ioCfg.Err, "touch: %v\n", err)
				code = 1
				continue
			}
			_ = f.Close()
		} else {
			now := os.FileMode(0)
			_ = now
			// Update atime/mtime to current time.
			if err := touchExisting(p); err != nil {
				fmt.Fprintf(ioCfg.Err, "touch: %v\n", err)
				code = 1
			}
		}
	}
	return code
}

func touchExisting(path string) error {
	now := time.Now()
	return os.Chtimes(path, now, now)
}

func cmdCat(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, files := parseFlags(args[1:])
	numberLines := flags['n']

	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "cat: %v\n", err)
		return 1
	}
	defer cleanup()

	lineNum := 1
	for _, nr := range readers {
		if !numberLines {
			if _, err := io.Copy(ioCfg.Out, nr.r); err != nil {
				if shell.IsBrokenPipe(err) {
					return 0
				}
				fmt.Fprintf(ioCfg.Err, "cat: %v\n", err)
				return 1
			}
			continue
		}
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			if _, err := fmt.Fprintf(ioCfg.Out, "%6d\t%s\n", lineNum, scanner.Text()); err != nil {
				if shell.IsBrokenPipe(err) {
					return 0
				}
				fmt.Fprintf(ioCfg.Err, "cat: %v\n", err)
				return 1
			}
			lineNum++
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "cat: %v\n", err)
			return 1
		}
	}
	return 0
}

func cmdCp(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, paths := parseFlags(args[1:])
	if len(paths) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: cp [-r] <src...> <dst>")
		return 1
	}
	recursive := flags['r'] || flags['R']
	dst := paths[len(paths)-1]
	srcs := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	dstIsDir := dstErr == nil && dstInfo.IsDir()
	if len(srcs) > 1 && !dstIsDir {
		fmt.Fprintf(ioCfg.Err, "cp: target '%s' is not a directory\n", dst)
		return 1
	}

	code := 0
	for _, src := range srcs {
		target := dst
		if dstIsDir {
			target = filepath.Join(dst, filepath.Base(src))
		}
		if err := copyPath(src, target, recursive); err != nil {
			fmt.Fprintf(ioCfg.Err, "cp: %v\n", err)
			code = 1
		}
	}
	return code
}

func copyPath(src, dst string, recursive bool) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if !recursive {
			return fmt.Errorf("omitting directory '%s' (use -r)", src)
		}
		if err := os.MkdirAll(dst, info.Mode()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyPath(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), true); err != nil {
				return err
			}
		}
		return nil
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func cmdMv(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	_, paths := parseFlags(args[1:])
	if len(paths) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: mv <src...> <dst>")
		return 1
	}
	dst := paths[len(paths)-1]
	srcs := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	dstIsDir := dstErr == nil && dstInfo.IsDir()
	if len(srcs) > 1 && !dstIsDir {
		fmt.Fprintf(ioCfg.Err, "mv: target '%s' is not a directory\n", dst)
		return 1
	}

	code := 0
	for _, src := range srcs {
		target := dst
		if dstIsDir {
			target = filepath.Join(dst, filepath.Base(src))
		}
		if err := os.Rename(src, target); err != nil {
			fmt.Fprintf(ioCfg.Err, "mv: %v\n", err)
			code = 1
		}
	}
	return code
}

func cmdRm(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, paths := parseFlags(args[1:])
	if len(paths) == 0 && !flags['f'] {
		fmt.Fprintln(ioCfg.Err, "usage: rm [-rf] <path...>")
		return 1
	}
	recursive := flags['r'] || flags['R']
	force := flags['f']

	code := 0
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			if force && os.IsNotExist(err) {
				continue
			}
			fmt.Fprintf(ioCfg.Err, "rm: %v\n", err)
			code = 1
			continue
		}
		if info.IsDir() && !recursive {
			fmt.Fprintf(ioCfg.Err, "rm: cannot remove '%s': is a directory (use -r)\n", p)
			code = 1
			continue
		}
		var rmErr error
		if recursive {
			rmErr = os.RemoveAll(p)
		} else {
			rmErr = os.Remove(p)
		}
		if rmErr != nil {
			fmt.Fprintf(ioCfg.Err, "rm: %v\n", rmErr)
			code = 1
		}
	}
	return code
}

func parseLineCountArgs(args []string, defaultN int) (int, []string, error) {
	n := defaultN
	var files []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-n" {
			if i+1 >= len(args) {
				return 0, nil, fmt.Errorf("-n requires a count")
			}
			val, err := strconv.Atoi(args[i+1])
			if err != nil || val < 0 {
				return 0, nil, fmt.Errorf("invalid line count '%s'", args[i+1])
			}
			n = val
			i++
			continue
		}
		if strings.HasPrefix(args[i], "-n") && len(args[i]) > 2 {
			val, err := strconv.Atoi(args[i][2:])
			if err != nil || val < 0 {
				return 0, nil, fmt.Errorf("invalid line count '%s'", args[i][2:])
			}
			n = val
			continue
		}
		files = append(files, args[i])
	}
	return n, files, nil
}

func cmdHead(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	n, files, err := parseLineCountArgs(args[1:], 10)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "head: %v\n", err)
		return 1
	}
	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "head: %v\n", err)
		return 1
	}
	defer cleanup()

	for idx, nr := range readers {
		if len(readers) > 1 {
			if idx > 0 {
				fmt.Fprintln(ioCfg.Out)
			}
			fmt.Fprintf(ioCfg.Out, "==> %s <==\n", nr.name)
		}
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for count := 0; count < n && scanner.Scan(); count++ {
			fmt.Fprintln(ioCfg.Out, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "head: %v\n", err)
			return 1
		}
	}
	return 0
}

func cmdTail(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	n, files, err := parseLineCountArgs(args[1:], 10)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "tail: %v\n", err)
		return 1
	}
	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "tail: %v\n", err)
		return 1
	}
	defer cleanup()

	for idx, nr := range readers {
		if len(readers) > 1 {
			if idx > 0 {
				fmt.Fprintln(ioCfg.Out)
			}
			fmt.Fprintf(ioCfg.Out, "==> %s <==\n", nr.name)
		}
		ring := make([]string, 0, n)
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			if n == 0 {
				continue
			}
			if len(ring) < n {
				ring = append(ring, scanner.Text())
			} else {
				copy(ring, ring[1:])
				ring[n-1] = scanner.Text()
			}
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "tail: %v\n", err)
			return 1
		}
		for _, line := range ring {
			fmt.Fprintln(ioCfg.Out, line)
		}
	}
	return 0
}

func cmdWc(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, files := parseFlags(args[1:])
	showL, showW, showC := flags['l'], flags['w'], flags['c']
	if !showL && !showW && !showC {
		showL, showW, showC = true, true, true
	}

	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "wc: %v\n", err)
		return 1
	}
	defer cleanup()

	var totalL, totalW, totalC int
	for _, nr := range readers {
		data, err := io.ReadAll(nr.r)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "wc: %v\n", err)
			return 1
		}
		lines, words, bytes := countStats(data)
		totalL += lines
		totalW += words
		totalC += bytes
		printWcRow(ioCfg.Out, lines, words, bytes, nr.name, showL, showW, showC, len(files) > 0)
	}
	if len(readers) > 1 {
		printWcRow(ioCfg.Out, totalL, totalW, totalC, "total", showL, showW, showC, true)
	}
	return 0
}

func countStats(data []byte) (lines, words, bytes int) {
	bytes = len(data)
	inWord := false
	for _, b := range data {
		if b == '\n' {
			lines++
		}
		if unicode.IsSpace(rune(b)) {
			inWord = false
		} else if !inWord {
			inWord = true
			words++
		}
	}
	return lines, words, bytes
}

func printWcRow(out io.Writer, l, w, c int, name string, showL, showW, showC, showName bool) {
	var parts []string
	if showL {
		parts = append(parts, fmt.Sprintf("%7d", l))
	}
	if showW {
		parts = append(parts, fmt.Sprintf("%7d", w))
	}
	if showC {
		parts = append(parts, fmt.Sprintf("%7d", c))
	}
	line := strings.Join(parts, " ")
	if showName && name != "-" {
		line += " " + name
	}
	fmt.Fprintln(out, line)
}

func cmdFind(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	root := "."
	namePattern := ""
	typeFilter := ""

	i := 1
	if i < len(args) && !strings.HasPrefix(args[i], "-") {
		root = args[i]
		i++
	}
	for ; i < len(args); i++ {
		switch args[i] {
		case "-name":
			if i+1 >= len(args) {
				fmt.Fprintln(ioCfg.Err, "find: -name requires a pattern")
				return 1
			}
			namePattern = args[i+1]
			i++
		case "-type":
			if i+1 >= len(args) {
				fmt.Fprintln(ioCfg.Err, "find: -type requires 'f' or 'd'")
				return 1
			}
			typeFilter = args[i+1]
			i++
		default:
			fmt.Fprintf(ioCfg.Err, "find: unknown option '%s'\n", args[i])
			return 1
		}
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			fmt.Fprintf(ioCfg.Err, "find: %v\n", walkErr)
			return nil
		}
		if typeFilter == "f" && d.IsDir() {
			return nil
		}
		if typeFilter == "d" && !d.IsDir() {
			return nil
		}
		if namePattern != "" {
			matched, err := filepath.Match(namePattern, d.Name())
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}
		fmt.Fprintln(ioCfg.Out, path)
		return nil
	})
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "find: %v\n", err)
		return 1
	}
	return 0
}

func cmdStat(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: stat <path...>")
		return 1
	}
	code := 0
	for _, p := range args[1:] {
		info, err := os.Lstat(p)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "stat: %v\n", err)
			code = 1
			continue
		}
		kind := "regular file"
		if info.IsDir() {
			kind = "directory"
		} else if info.Mode()&os.ModeSymlink != 0 {
			kind = "symbolic link"
		}
		fmt.Fprintf(ioCfg.Out, "  File: %s\n", p)
		fmt.Fprintf(ioCfg.Out, "  Type: %s\n", kind)
		fmt.Fprintf(ioCfg.Out, "  Size: %d (%s)\n", info.Size(), formatSize(info.Size(), true))
		fmt.Fprintf(ioCfg.Out, "  Mode: %s\n", info.Mode().String())
		fmt.Fprintf(ioCfg.Out, "Modify: %s\n", info.ModTime().Format("2006-01-02 15:04:05 -0700"))
	}
	return code
}

func cmdDu(ctx context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, paths := parseFlags(args[1:])
	if len(paths) == 0 {
		paths = []string{"."}
	}
	summaryOnly := flags['s']
	human := flags['h']

	code := 0
	for _, root := range paths {
		dirSizes := make(map[string]int64)
		var dirOrder []string

		var walk func(p string) (int64, error)
		walk = func(p string) (int64, error) {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			info, err := os.Lstat(p)
			if err != nil {
				return 0, err
			}
			if !info.IsDir() {
				return info.Size(), nil
			}
			entries, err := os.ReadDir(p)
			if err != nil {
				return 0, err
			}
			var total int64
			for _, e := range entries {
				child := filepath.Join(p, e.Name())
				sz, err := walk(child)
				if err != nil {
					continue
				}
				total += sz
			}
			dirSizes[p] = total
			dirOrder = append(dirOrder, p)
			return total, nil
		}

		total, err := walk(root)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "du: %v\n", err)
			code = 1
			continue
		}
		if summaryOnly || len(dirOrder) == 0 {
			fmt.Fprintf(ioCfg.Out, "%10s\t%s\n", formatSize(total, human), root)
			continue
		}
		for _, d := range dirOrder {
			if _, err := fmt.Fprintf(ioCfg.Out, "%10s\t%s\n", formatSize(dirSizes[d], human), d); err != nil && shell.IsBrokenPipe(err) {
				return 0
			}
		}
	}
	return code
}

func cmdBasename(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: basename <path> [suffix]")
		return 1
	}
	base := filepath.Base(args[1])
	if len(args) >= 3 && args[2] != "" {
		base = strings.TrimSuffix(base, args[2])
	}
	fmt.Fprintln(ioCfg.Out, base)
	return 0
}

func cmdDirname(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: dirname <path>")
		return 1
	}
	fmt.Fprintln(ioCfg.Out, filepath.Dir(args[1]))
	return 0
}

func cmdRealpath(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: realpath <path...>")
		return 1
	}
	code := 0
	for _, p := range args[1:] {
		abs, err := filepath.Abs(p)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "realpath: %v\n", err)
			code = 1
			continue
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		fmt.Fprintln(ioCfg.Out, abs)
	}
	return code
}
