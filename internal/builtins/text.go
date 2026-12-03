package builtins

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"myshell/internal/shell"
)

func registerText(sh *shell.Shell) {
	specs := []shell.BuiltinSpec{
		{
			Name:     "echo",
			Category: "Text & Streams",
			Usage:    "echo [-ne] [text...]",
			Summary:  "Print arguments to stdout (-n omits newline, -e interprets escapes)",
			Run:      cmdEcho,
		},
		{
			Name:     "printf",
			Category: "Text & Streams",
			Usage:    "printf <format> [args...]",
			Summary:  "Print formatted text with escape sequences (\\n, \\t, etc.)",
			Run:      cmdPrintf,
		},
		{
			Name:     "grep",
			Aliases:  []string{"findstr"},
			Category: "Text & Streams",
			Usage:    "grep [-invcr] <pattern> [path...]",
			Summary:  "Search lines matching a regex pattern (-i ignore case, -n line nums, -v invert, -c count, -r recursive)",
			Run:      cmdGrep,
		},
		{
			Name:     "sort",
			Category: "Text & Streams",
			Usage:    "sort [-rnu] [file...]",
			Summary:  "Sort lines of text (-r reverse, -n numeric, -u unique)",
			Run:      cmdSort,
		},
		{
			Name:     "uniq",
			Category: "Text & Streams",
			Usage:    "uniq [-cd] [file...]",
			Summary:  "Filter adjacent duplicate lines (-c prefix counts, -d duplicates only)",
			Run:      cmdUniq,
		},
		{
			Name:     "cut",
			Category: "Text & Streams",
			Usage:    "cut [-d delim] -f <fields> [file...]",
			Summary:  "Extract fields from each line (e.g. cut -d , -f 1,3)",
			Run:      cmdCut,
		},
		{
			Name:     "tr",
			Category: "Text & Streams",
			Usage:    "tr [-d] <set1> [set2]",
			Summary:  "Translate or delete characters from stdin",
			Run:      cmdTr,
		},
		{
			Name:     "tee",
			Category: "Text & Streams",
			Usage:    "tee [-a] [file...]",
			Summary:  "Read stdin and write to stdout and files (-a appends)",
			Run:      cmdTee,
		},
		{
			Name:     "seq",
			Category: "Text & Streams",
			Usage:    "seq [first [incr]] last",
			Summary:  "Print a sequence of numbers",
			Run:      cmdSeq,
		},
		{
			Name:     "sha256sum",
			Category: "Text & Streams",
			Usage:    "sha256sum [file...]",
			Summary:  "Compute SHA-256 checksums for files or stdin",
			Run:      cmdSha256sum,
		},
	}
	for _, s := range specs {
		sh.RegisterBuiltin(s)
	}
}

func cmdEcho(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	noNewline := false
	interpretEscapes := false
	idx := 1
	for idx < len(args) {
		arg := args[idx]
		if len(arg) > 1 && arg[0] == '-' && strings.Trim(arg[1:], "ne") == "" {
			if strings.ContainsRune(arg[1:], 'n') {
				noNewline = true
			}
			if strings.ContainsRune(arg[1:], 'e') {
				interpretEscapes = true
			}
			idx++
			continue
		}
		break
	}

	out := strings.Join(args[idx:], " ")
	if interpretEscapes {
		out = unescapeText(out)
	}
	if noNewline {
		fmt.Fprint(ioCfg.Out, out)
	} else {
		fmt.Fprintln(ioCfg.Out, out)
	}
	return 0
}

func cmdPrintf(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	if len(args) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: printf <format> [args...]")
		return 1
	}
	format := unescapeText(args[1])
	var fmtArgs []any
	for _, a := range args[2:] {
		fmtArgs = append(fmtArgs, a)
	}
	fmt.Fprintf(ioCfg.Out, format, fmtArgs...)
	return 0
}

func unescapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func cmdGrep(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, rest := parseFlags(args[1:])
	if len(rest) == 0 {
		fmt.Fprintln(ioCfg.Err, "usage: grep [-invcr] <pattern> [path...]")
		return 2
	}

	ignoreCase := flags['i']
	showLineNum := flags['n']
	invert := flags['v']
	countOnly := flags['c']
	recursive := flags['r'] || flags['R']

	pat := rest[0]
	if ignoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "grep: invalid pattern: %v\n", err)
		return 2
	}

	targets := rest[1:]
	if len(targets) == 0 {
		if recursive {
			targets = []string{"."}
		} else {
			matched := grepReader(re, "", ioCfg.In, ioCfg.Out, false, showLineNum, invert, countOnly, ioCfg.IsTTY)
			if matched {
				return 0
			}
			return 1
		}
	}

	var filePaths []string
	for _, t := range targets {
		info, err := os.Stat(t)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "grep: %v\n", err)
			return 2
		}
		if info.IsDir() {
			if !recursive {
				fmt.Fprintf(ioCfg.Err, "grep: %s: is a directory (use -r)\n", t)
				continue
			}
			_ = filepath.WalkDir(t, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr == nil && !d.IsDir() {
					filePaths = append(filePaths, p)
				}
				return nil
			})
		} else {
			filePaths = append(filePaths, t)
		}
	}

	multiFile := len(filePaths) > 1
	anyMatch := false
	for _, fp := range filePaths {
		f, err := os.Open(fp)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "grep: %v\n", err)
			continue
		}
		matched := grepReader(re, fp, f, ioCfg.Out, multiFile, showLineNum, invert, countOnly, ioCfg.IsTTY)
		_ = f.Close()
		if matched {
			anyMatch = true
		}
	}

	if anyMatch {
		return 0
	}
	return 1
}

func grepReader(re *regexp.Regexp, name string, r io.Reader, out io.Writer, showName, showLine, invert, countOnly, color bool) bool {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineNo := 0
	matches := 0

	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		hit := re.MatchString(line)
		if invert {
			hit = !hit
		}
		if !hit {
			continue
		}
		matches++
		if countOnly {
			continue
		}
		rendered := line
		if color && !invert {
			rendered = re.ReplaceAllString(line, "\033[1;31m$0\033[0m")
		}
		var prefix string
		if showName && name != "" {
			prefix += name + ":"
		}
		if showLine {
			prefix += strconv.Itoa(lineNo) + ":"
		}
		fmt.Fprintf(out, "%s%s\n", prefix, rendered)
	}
	if countOnly {
		if showName && name != "" {
			fmt.Fprintf(out, "%s:%d\n", name, matches)
		} else {
			fmt.Fprintf(out, "%d\n", matches)
		}
	}
	return matches > 0
}
