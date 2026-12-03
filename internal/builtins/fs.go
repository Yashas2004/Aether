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
