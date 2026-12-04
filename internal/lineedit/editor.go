package lineedit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ErrInterrupted is returned when the user cancels the active input line with Ctrl+C.
var ErrInterrupted = errors.New("interrupted")

// Completer returns the start rune index of the token being completed and matching candidates.
type Completer func(buf []rune, cursor int) (tokenStart int, candidates []string)

// Config configures an interactive line Editor.
type Config struct {
	In        io.Reader
	Out       io.Writer
	Prompt    func() string
	History   []string
	Complete  Completer
	TermWidth func() int
}

// Editor provides raw-mode interactive line editing, history navigation, and Tab completion.
type Editor struct {
	cfg Config
}

// New creates a new Editor with the provided configuration.
func New(cfg Config) *Editor {
	if cfg.TermWidth == nil {
		cfg.TermWidth = func() int { return 80 }
	}
	return &Editor{cfg: cfg}
}

// ReadLine reads a single line interactively until Enter, EOF, or Ctrl+C.
func (e *Editor) ReadLine() (string, error) {
	r := bufio.NewReader(e.cfg.In)
	var buf []rune
	cursor := 0
	histIdx := len(e.cfg.History)
	draft := ""
	tabCount := 0

	e.redraw(buf, cursor)

	for {
		b, err := r.ReadByte()
		if err != nil {
			if len(buf) > 0 {
				return string(buf), nil
			}
			return "", err
		}

		if b != '\t' {
			tabCount = 0
		}

		switch b {
		case '\r', '\n':
			fmt.Fprint(e.cfg.Out, "\r\n")
			return string(buf), nil

		case 0x03: // Ctrl+C
			fmt.Fprint(e.cfg.Out, "^C\r\n")
			return "", ErrInterrupted

		case 0x04: // Ctrl+D
			if len(buf) == 0 {
				fmt.Fprint(e.cfg.Out, "\r\n")
				return "", io.EOF
			}
			// Forward delete if buffer is non-empty.
			if cursor < len(buf) {
				buf = append(buf[:cursor], buf[cursor+1:]...)
				e.redraw(buf, cursor)
			}

		case 0x01: // Ctrl+A (Home)
			cursor = 0
			e.redraw(buf, cursor)

		case 0x05: // Ctrl+E (End)
			cursor = len(buf)
			e.redraw(buf, cursor)

		case 0x0b: // Ctrl+K (kill to end of line)
			if cursor < len(buf) {
				buf = buf[:cursor]
				e.redraw(buf, cursor)
			}

		case 0x15: // Ctrl+U (kill to start of line)
			if cursor > 0 {
				buf = buf[cursor:]
				cursor = 0
				e.redraw(buf, cursor)
			}

		case 0x17: // Ctrl+W (delete previous word)
			if cursor > 0 {
				start := cursor
				for start > 0 && buf[start-1] == ' ' {
					start--
				}
				for start > 0 && buf[start-1] != ' ' {
					start--
				}
				buf = append(buf[:start], buf[cursor:]...)
				cursor = start
				e.redraw(buf, cursor)
			}

		case 0x0c: // Ctrl+L (clear screen)
			fmt.Fprint(e.cfg.Out, "\033[2J\033[H")
			e.redraw(buf, cursor)

		case 0x7f, 0x08: // Backspace
			if cursor > 0 {
				buf = append(buf[:cursor-1], buf[cursor:]...)
				cursor--
				e.redraw(buf, cursor)
			}

		case '\t': // Tab completion
			if e.cfg.Complete == nil {
				continue
			}
			tabCount++
			tokenStart, matches := e.cfg.Complete(buf, cursor)
			if len(matches) == 0 {
				continue
			}
			if len(matches) == 1 {
				replacement := []rune(matches[0])
				if !strings.HasSuffix(matches[0], "/") && !strings.HasSuffix(matches[0], `\`) {
					replacement = append(replacement, ' ')
				}
				buf = replaceSlice(buf, tokenStart, cursor, replacement)
				cursor = tokenStart + len(replacement)
				e.redraw(buf, cursor)
				tabCount = 0
				continue
			}

			lcp := longestCommonPrefix(matches)
			current := string(buf[tokenStart:cursor])
			if len(lcp) > len(current) {
				rep := []rune(lcp)
				buf = replaceSlice(buf, tokenStart, cursor, rep)
				cursor = tokenStart + len(rep)
				e.redraw(buf, cursor)
				continue
			}

			if tabCount >= 2 {
				fmt.Fprint(e.cfg.Out, "\r\n")
				e.printColumns(matches)
				e.redraw(buf, cursor)
			}

		case 0x1b: // Escape sequence
			seq, ok := readEscSequence(r)
			if !ok {
				continue
			}
			switch seq {
			case "[A", "OA": // Up
				if histIdx > 0 {
					if histIdx == len(e.cfg.History) {
						draft = string(buf)
					}
					histIdx--
					buf = []rune(e.cfg.History[histIdx])
					cursor = len(buf)
					e.redraw(buf, cursor)
				}
			case "[B", "OB": // Down
				if histIdx < len(e.cfg.History) {
					histIdx++
					if histIdx == len(e.cfg.History) {
						buf = []rune(draft)
					} else {
						buf = []rune(e.cfg.History[histIdx])
					}
					cursor = len(buf)
					e.redraw(buf, cursor)
				}
			case "[C", "OC": // Right
				if cursor < len(buf) {
					cursor++
					e.redraw(buf, cursor)
				}
			case "[D", "OD": // Left
				if cursor > 0 {
					cursor--
					e.redraw(buf, cursor)
				}
			case "[H", "[1~", "OH": // Home
				cursor = 0
				e.redraw(buf, cursor)
			case "[F", "[4~", "OF": // End
				cursor = len(buf)
				e.redraw(buf, cursor)
			case "[3~": // Delete
				if cursor < len(buf) {
					buf = append(buf[:cursor], buf[cursor+1:]...)
					e.redraw(buf, cursor)
				}
			}

		default:
			if b < 0x20 {
				continue
			}
			rn, ok := readRuneFromFirstByte(b, r)
			if !ok {
				continue
			}
			buf = append(buf[:cursor], append([]rune{rn}, buf[cursor:]...)...)
			cursor++
			e.redraw(buf, cursor)
		}
	}
}

func (e *Editor) redraw(buf []rune, cursor int) {
	prompt := ""
	if e.cfg.Prompt != nil {
		prompt = e.cfg.Prompt()
	}
	fmt.Fprintf(e.cfg.Out, "\r%s%s\033[K", prompt, string(buf))
	if tail := len(buf) - cursor; tail > 0 {
		fmt.Fprintf(e.cfg.Out, "\033[%dD", tail)
	}
}

func (e *Editor) printColumns(items []string) {
	width := e.cfg.TermWidth()
	if width <= 0 {
		width = 80
	}
	maxLen := 0
	for _, it := range items {
		if len(it) > maxLen {
			maxLen = len(it)
		}
	}
	colWidth := maxLen + 2
	if colWidth > width {
		colWidth = width
	}
	cols := width / colWidth
	if cols < 1 {
		cols = 1
	}
	for i, it := range items {
		fmt.Fprintf(e.cfg.Out, "%-*s", colWidth, it)
		if (i+1)%cols == 0 || i == len(items)-1 {
			fmt.Fprint(e.cfg.Out, "\r\n")
		}
	}
}

func readEscSequence(r *bufio.Reader) (string, bool) {
	b1, err := r.ReadByte()
	if err != nil {
		return "", false
	}
	if b1 != '[' && b1 != 'O' {
		return string([]byte{b1}), true
	}
	var seq []byte
	seq = append(seq, b1)
	for i := 0; i < 6; i++ {
		b, err := r.ReadByte()
		if err != nil {
			break
		}
		seq = append(seq, b)
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '~' {
			break
		}
	}
	return string(seq), true
}

func readRuneFromFirstByte(first byte, r *bufio.Reader) (rune, bool) {
	if first < utf8.RuneSelf {
		return rune(first), true
	}
	buf := []byte{first}
	for !utf8.FullRune(buf) && len(buf) < utf8.UTFMax {
		next, err := r.ReadByte()
		if err != nil {
			return 0, false
		}
		buf = append(buf, next)
	}
	rn, _ := utf8.DecodeRune(buf)
	return rn, rn != utf8.RuneError
}

func replaceSlice(buf []rune, start, end int, rep []rune) []rune {
	out := make([]rune, 0, len(buf)-(end-start)+len(rep))
	out = append(out, buf[:start]...)
	out = append(out, rep...)
	out = append(out, buf[end:]...)
	return out
}

func longestCommonPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	prefix := items[0]
	for _, s := range items[1:] {
		i := 0
		for i < len(prefix) && i < len(s) && prefix[i] == s[i] {
			i++
		}
		prefix = prefix[:i]
		if prefix == "" {
			break
		}
	}
	return prefix
}

// DefaultCompleter creates a Tab completer for built-in commands, aliases, PATH binaries, and file paths.
func DefaultCompleter(cmdNamesFn func() []string) Completer {
	return func(buf []rune, cursor int) (int, []string) {
		before := string(buf[:cursor])
		tokenStart := findTokenStart(buf, cursor)
		token := string(buf[tokenStart:cursor])

		// Determine if we are completing a command name (first token after start or | ; && ||).
		isCmdPos := isCommandPosition(before[:len(before)-len(token)])

		var matches []string
		seen := make(map[string]bool)
		addMatch := func(m string) {
			if !seen[m] {
				seen[m] = true
				matches = append(matches, m)
			}
		}

		if isCmdPos && !strings.ContainsAny(token, `/\`) {
			lower := strings.ToLower(token)
			for _, cmd := range cmdNamesFn() {
				if strings.HasPrefix(strings.ToLower(cmd), lower) {
					addMatch(cmd)
				}
			}
			for _, exe := range matchPathExecutables(lower) {
				addMatch(exe)
			}
		}

		for _, pathMatch := range matchFilesystem(token) {
			addMatch(pathMatch)
		}

		sort.Strings(matches)
		return tokenStart, matches
	}
}

func findTokenStart(buf []rune, cursor int) int {
	inSingle := false
	inDouble := false
	start := 0
	for i := 0; i < cursor; i++ {
		ch := buf[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble && (ch == ' ' || ch == '\t' || ch == '|' || ch == ';' || ch == '<' || ch == '>') {
			start = i + 1
		}
	}
	return start
}

func isCommandPosition(prefixBeforeToken string) bool {
	trimmed := strings.TrimSpace(prefixBeforeToken)
	if trimmed == "" {
		return true
	}
	return strings.HasSuffix(trimmed, "|") ||
		strings.HasSuffix(trimmed, ";") ||
		strings.HasSuffix(trimmed, "&&") ||
		strings.HasSuffix(trimmed, "||")
}

type pathEntry struct {
	name  string
	lower string
}

var pathCache = struct {
	mu        sync.RWMutex
	pathEnv   string
	expiresAt time.Time
	entries   []pathEntry
}{}

const pathCacheTTL = 30 * time.Second

func cachedPathEntries(pathEnv string) []pathEntry {
	now := time.Now()
	pathCache.mu.RLock()
	if pathCache.pathEnv == pathEnv && now.Before(pathCache.expiresAt) {
		entries := pathCache.entries
		pathCache.mu.RUnlock()
		return entries
	}
	pathCache.mu.RUnlock()

	seen := make(map[string]bool)
	var built []pathEntry
	for _, dir := range filepath.SplitList(pathEnv) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			lower := strings.ToLower(name)
			if !seen[lower] {
				seen[lower] = true
				built = append(built, pathEntry{name: name, lower: lower})
			}
		}
	}

	pathCache.mu.Lock()
	pathCache.pathEnv = pathEnv
	pathCache.expiresAt = time.Now().Add(pathCacheTTL)
	pathCache.entries = built
	pathCache.mu.Unlock()
	return built
}

func matchPathExecutables(lowerPrefix string) []string {
	if lowerPrefix == "" {
		return nil // avoid dumping thousands of PATH binaries on empty Tab
	}
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return nil
	}
	var out []string
	for _, e := range cachedPathEntries(pathEnv) {
		if strings.HasPrefix(e.lower, lowerPrefix) {
			out = append(out, e.name)
		}
	}
	return out
}

func matchFilesystem(rawToken string) []string {
	quoted := strings.HasPrefix(rawToken, `"`)
	clean := strings.TrimPrefix(rawToken, `"`)

	dirPart := ""
	basePrefix := clean
	if idx := strings.LastIndexAny(clean, `/\`); idx >= 0 {
		dirPart = clean[:idx+1]
		basePrefix = clean[idx+1:]
	}

	searchDir := dirPart
	if searchDir == "" {
		searchDir = "."
	} else if strings.HasPrefix(searchDir, "~/") || strings.HasPrefix(searchDir, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			searchDir = filepath.Join(home, searchDir[2:])
		}
	}

	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil
	}

	lowerBase := strings.ToLower(basePrefix)
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(strings.ToLower(name), lowerBase) {
			continue
		}
		candidate := dirPart + name
		if e.IsDir() {
			candidate += string(filepath.Separator)
		}
		if quoted || strings.ContainsRune(candidate, ' ') {
			candidate = `"` + candidate
			if !e.IsDir() {
				candidate += `"`
			}
		}
		out = append(out, candidate)
	}
	return out
}
