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

func cmdSort(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, files := parseFlags(args[1:])
	reverse := flags['r']
	numeric := flags['n']
	unique := flags['u']

	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "sort: %v\n", err)
		return 1
	}
	defer cleanup()

	var lines []string
	for _, nr := range readers {
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			lines = append(lines, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "sort: %v\n", err)
			return 1
		}
	}

	sort.SliceStable(lines, func(i, j int) bool {
		less := false
		if numeric {
			a, errA := strconv.ParseFloat(strings.TrimSpace(lines[i]), 64)
			b, errB := strconv.ParseFloat(strings.TrimSpace(lines[j]), 64)
			if errA == nil && errB == nil {
				less = a < b
			} else {
				less = lines[i] < lines[j]
			}
		} else {
			less = lines[i] < lines[j]
		}
		if reverse {
			return !less && lines[i] != lines[j]
		}
		return less
	})

	for i, l := range lines {
		if unique && i > 0 && l == lines[i-1] {
			continue
		}
		fmt.Fprintln(ioCfg.Out, l)
	}
	return 0
}

func cmdUniq(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, files := parseFlags(args[1:])
	showCount := flags['c']
	onlyDup := flags['d']

	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "uniq: %v\n", err)
		return 1
	}
	defer cleanup()

	type entry struct {
		line  string
		count int
	}
	var entries []entry
	for _, nr := range readers {
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if len(entries) > 0 && entries[len(entries)-1].line == line {
				entries[len(entries)-1].count++
			} else {
				entries = append(entries, entry{line: line, count: 1})
			}
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "uniq: %v\n", err)
			return 1
		}
	}

	for _, e := range entries {
		if onlyDup && e.count < 2 {
			continue
		}
		if showCount {
			fmt.Fprintf(ioCfg.Out, "%7d %s\n", e.count, e.line)
		} else {
			fmt.Fprintln(ioCfg.Out, e.line)
		}
	}
	return 0
}

func cmdCut(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	delim := "\t"
	fieldSpec := ""
	var files []string

	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "-d":
			if i+1 >= len(args) {
				fmt.Fprintln(ioCfg.Err, "cut: -d requires a delimiter")
				return 1
			}
			delim = args[i+1]
			i++
		case strings.HasPrefix(args[i], "-d") && len(args[i]) > 2:
			delim = args[i][2:]
		case args[i] == "-f":
			if i+1 >= len(args) {
				fmt.Fprintln(ioCfg.Err, "cut: -f requires field numbers")
				return 1
			}
			fieldSpec = args[i+1]
			i++
		case strings.HasPrefix(args[i], "-f") && len(args[i]) > 2:
			fieldSpec = args[i][2:]
		default:
			files = append(files, args[i])
		}
	}

	if fieldSpec == "" {
		fmt.Fprintln(ioCfg.Err, "usage: cut [-d delim] -f <fields> [file...]")
		return 1
	}

	fields, err := parseFieldSpec(fieldSpec)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "cut: %v\n", err)
		return 1
	}

	readers, cleanup, err := openInputFiles(files, ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "cut: %v\n", err)
		return 1
	}
	defer cleanup()

	for _, nr := range readers {
		scanner := bufio.NewScanner(nr.r)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.Contains(line, delim) {
				fmt.Fprintln(ioCfg.Out, line)
				continue
			}
			parts := strings.Split(line, delim)
			var selected []string
			for _, f := range fields {
				if f >= 1 && f <= len(parts) {
					selected = append(selected, parts[f-1])
				}
			}
			fmt.Fprintln(ioCfg.Out, strings.Join(selected, delim))
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(ioCfg.Err, "cut: %v\n", err)
			return 1
		}
	}
	return 0
}

func parseFieldSpec(spec string) ([]int, error) {
	var fields []int
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if startStr, endStr, hasDash := strings.Cut(part, "-"); hasDash {
			s, err1 := strconv.Atoi(startStr)
			e, err2 := strconv.Atoi(endStr)
			if err1 != nil || err2 != nil || s < 1 || e < s {
				return nil, fmt.Errorf("invalid field range '%s'", part)
			}
			for k := s; k <= e; k++ {
				fields = append(fields, k)
			}
		} else {
			v, err := strconv.Atoi(part)
			if err != nil || v < 1 {
				return nil, fmt.Errorf("invalid field '%s'", part)
			}
			fields = append(fields, v)
		}
	}
	return fields, nil
}

func cmdTr(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, rest := parseFlags(args[1:])
	delMode := flags['d']

	if delMode && len(rest) < 1 {
		fmt.Fprintln(ioCfg.Err, "usage: tr -d <set1>")
		return 1
	}
	if !delMode && len(rest) < 2 {
		fmt.Fprintln(ioCfg.Err, "usage: tr <set1> <set2>")
		return 1
	}

	data, err := io.ReadAll(ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "tr: %v\n", err)
		return 1
	}

	set1 := []rune(rest[0])
	if delMode {
		delSet := make(map[rune]bool, len(set1))
		for _, r := range set1 {
			delSet[r] = true
		}
		var b strings.Builder
		for _, r := range string(data) {
			if !delSet[r] {
				b.WriteRune(r)
			}
		}
		fmt.Fprint(ioCfg.Out, b.String())
		return 0
	}

	set2 := []rune(rest[1])
	if len(set2) == 0 {
		fmt.Fprintln(ioCfg.Err, "tr: set2 must not be empty")
		return 1
	}
	transMap := make(map[rune]rune, len(set1))
	for i, r := range set1 {
		target := set2[len(set2)-1]
		if i < len(set2) {
			target = set2[i]
		}
		transMap[r] = target
	}
	var b strings.Builder
	for _, r := range string(data) {
		if rep, ok := transMap[r]; ok {
			b.WriteRune(rep)
		} else {
			b.WriteRune(r)
		}
	}
	fmt.Fprint(ioCfg.Out, b.String())
	return 0
}

func cmdTee(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	flags, files := parseFlags(args[1:])
	appendMode := flags['a']

	writers := []io.Writer{ioCfg.Out}
	var opened []*os.File
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()

	openFlags := os.O_CREATE | os.O_WRONLY
	if appendMode {
		openFlags |= os.O_APPEND
	} else {
		openFlags |= os.O_TRUNC
	}

	code := 0
	for _, path := range files {
		f, err := os.OpenFile(path, openFlags, 0o644)
		if err != nil {
			fmt.Fprintf(ioCfg.Err, "tee: %v\n", err)
			code = 1
			continue
		}
		opened = append(opened, f)
		writers = append(writers, f)
	}

	mw := io.MultiWriter(writers...)
	if _, err := io.Copy(mw, ioCfg.In); err != nil && !shell.IsBrokenPipe(err) {
		fmt.Fprintf(ioCfg.Err, "tee: %v\n", err)
		return 1
	}
	return code
}

func cmdSeq(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	nums := args[1:]
	if len(nums) == 0 || len(nums) > 3 {
		fmt.Fprintln(ioCfg.Err, "usage: seq [first [incr]] last")
		return 1
	}
	parseNum := func(s string) (int, error) {
		return strconv.Atoi(s)
	}
	first, incr, last := 1, 1, 1
	var err error
	switch len(nums) {
	case 1:
		last, err = parseNum(nums[0])
	case 2:
		first, err = parseNum(nums[0])
		if err == nil {
			last, err = parseNum(nums[1])
		}
	case 3:
		first, err = parseNum(nums[0])
		if err == nil {
			incr, err = parseNum(nums[1])
		}
		if err == nil {
			last, err = parseNum(nums[2])
		}
	}
	if err != nil || incr == 0 {
		fmt.Fprintln(ioCfg.Err, "seq: invalid integer arguments")
		return 1
	}
	for i := first; (incr > 0 && i <= last) || (incr < 0 && i >= last); i += incr {
		if _, err := fmt.Fprintln(ioCfg.Out, i); err != nil {
			if shell.IsBrokenPipe(err) {
				return 0
			}
			return 1
		}
	}
	return 0
}

func cmdSha256sum(_ context.Context, _ *shell.Shell, args []string, ioCfg shell.IO) int {
	readers, cleanup, err := openInputFiles(args[1:], ioCfg.In)
	if err != nil {
		fmt.Fprintf(ioCfg.Err, "sha256sum: %v\n", err)
		return 1
	}
	defer cleanup()

	for _, nr := range readers {
		h := sha256.New()
		if _, err := io.Copy(h, nr.r); err != nil {
			fmt.Fprintf(ioCfg.Err, "sha256sum: %v\n", err)
			return 1
		}
		sum := hex.EncodeToString(h.Sum(nil))
		fmt.Fprintf(ioCfg.Out, "%s  %s\n", sum, nr.name)
	}
	return 0
}
