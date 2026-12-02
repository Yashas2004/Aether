package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ChainOp connects sequential pipelines in a command line.
type ChainOp int

const (
	ChainNone ChainOp = iota
	ChainSeq          // ;
	ChainAnd          // &&
	ChainOr           // ||
)

// RedirectKind specifies an I/O redirection mode.
type RedirectKind int

const (
	RedirectIn RedirectKind = iota
	RedirectOut
	RedirectAppend
	RedirectErrOut
	RedirectErrAppend
	RedirectBothOut
	RedirectErrToOut // 2>&1
	RedirectOutToErr // 1>&2
)

// Redirect represents a single file redirection attached to a command.
type Redirect struct {
	Kind   RedirectKind
	Target string
}

// Command represents a single command invocation with arguments and redirections.
type Command struct {
	Args      []string
	Redirects []Redirect
}

// Pipeline represents one or more commands connected by pipes (|).
type Pipeline struct {
	Commands []Command
}

// ChainItem represents a pipeline and the operator linking it to the next pipeline.
type ChainItem struct {
	Pipeline Pipeline
	Op       ChainOp
}

// RawChainItem represents an unexpanded pipeline segment and its chaining operator.
type RawChainItem struct {
	Raw string
	Op  ChainOp
}

// EnvLookup resolves an environment or shell variable name.
type EnvLookup func(name string) (string, bool)

// CmdSubstFunc evaluates a $(...) command substitution and returns its captured output.
type CmdSubstFunc func(command string) (string, error)

// Options configures variable lookup, exit status, and command substitution during parsing.
type Options struct {
	Lookup   EnvLookup
	LastExit int
	CmdSubst CmdSubstFunc
}

type tokenKind int

const (
	tokWord tokenKind = iota
	tokPipe           // |
	tokSemi           // ;
	tokAnd            // &&
	tokOr             // ||
	tokIn             // <
	tokOut            // >
	tokAppend         // >>
	tokErrOut         // 2>
	tokErrAppend      // 2>>
	tokBothOut        // &>
	tokErrToOut       // 2>&1
	tokOutToErr       // 1>&2
)

type token struct {
	kind   tokenKind
	value  string
	quoted bool // true if any part of the word was quoted
}

// SplitChain splits a command line on top-level unquoted ';', '&&', and '||' operators
// without expanding variables or globs yet, so earlier statements (e.g. export) take effect
// before later statements expand variables.
func SplitChain(line string) ([]RawChainItem, error) {
	var items []RawChainItem
	var buf strings.Builder
	inSingle := false
	inDouble := false
	pendingChain := false
	n := len(line)

	flush := func(op ChainOp) error {
		raw := strings.TrimSpace(buf.String())
		buf.Reset()
		if raw == "" {
			if op == ChainSeq && !pendingChain {
				return nil
			}
			return fmt.Errorf("syntax error: unexpected operator")
		}
		items = append(items, RawChainItem{Raw: raw, Op: op})
		pendingChain = (op == ChainAnd || op == ChainOr)
		return nil
	}

	for i := 0; i < n; i++ {
		ch := line[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			buf.WriteByte(ch)
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < n && (line[i+1] == '"' || line[i+1] == '\\') {
				buf.WriteByte(ch)
				buf.WriteByte(line[i+1])
				i++
				continue
			}
			if ch == '$' && i+1 < n && line[i+1] == '(' {
				_, endIdx, err := scanCmdSubst(line, i)
				if err != nil {
					return nil, err
				}
				buf.WriteString(line[i : endIdx+1])
				i = endIdx
				continue
			}
			if ch == '"' {
				inDouble = false
			}
			buf.WriteByte(ch)
			continue
		}

		// Outside quotes.
		if ch == '#' && strings.TrimSpace(buf.String()) == "" {
			break
		}
		if ch == '#' && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t') {
			break
		}

		switch ch {
		case '\'':
			inSingle = true
			buf.WriteByte(ch)
		case '"':
			inDouble = true
			buf.WriteByte(ch)
		case '$':
			if i+1 < n && line[i+1] == '(' {
				_, endIdx, err := scanCmdSubst(line, i)
				if err != nil {
					return nil, err
				}
				buf.WriteString(line[i : endIdx+1])
				i = endIdx
				continue
			}
			buf.WriteByte(ch)
		case '\\':
			buf.WriteByte(ch)
			if i+1 < n && isShellMeta(line[i+1]) {
				buf.WriteByte(line[i+1])
				i++
			}
		case ';':
			if err := flush(ChainSeq); err != nil {
				return nil, err
			}
		case '&':
			if i+1 < n && line[i+1] == '&' {
				if err := flush(ChainAnd); err != nil {
					return nil, err
				}
				i++
			} else {
				buf.WriteByte(ch)
			}
		case '|':
			if i+1 < n && line[i+1] == '|' {
				if err := flush(ChainOr); err != nil {
					return nil, err
				}
				i++
			} else {
				buf.WriteByte(ch)
			}
		default:
			buf.WriteByte(ch)
		}
	}

	if inSingle {
		return nil, fmt.Errorf("syntax error: unterminated single quote")
	}
	if inDouble {
		return nil, fmt.Errorf("syntax error: unterminated double quote")
	}

	rem := strings.TrimSpace(buf.String())
	if rem == "" {
		if pendingChain {
			return nil, fmt.Errorf("syntax error: trailing chain operator")
		}
		return items, nil
	}
	items = append(items, RawChainItem{Raw: rem, Op: ChainNone})
	return items, nil
}

// scanCmdSubst finds the matching ')' for a $(...) starting at index start (pointing at '$').
func scanCmdSubst(line string, start int) (string, int, error) {
	depth := 1
	inSingle := false
	inDouble := false
	n := len(line)
	for i := start + 2; i < n; i++ {
		ch := line[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < n {
				i++
				continue
			}
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '\\':
			if i+1 < n {
				i++
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return line[start+2 : i], i, nil
			}
		}
	}
	return "", 0, fmt.Errorf("syntax error: unterminated command substitution '$('")
}

// ParsePipeline parses a single pipeline segment (no ';', '&&', '||') with variable, tilde, and glob expansion.
func ParsePipeline(segment string, lookup EnvLookup, lastExit int) (Pipeline, error) {
	return ParsePipelineWithOptions(segment, Options{Lookup: lookup, LastExit: lastExit})
}

// ParsePipelineWithOptions parses a single pipeline segment using full Options (including CmdSubst).
func ParsePipelineWithOptions(segment string, opts Options) (Pipeline, error) {
	tokens, err := tokenize(segment, opts)
	if err != nil {
		return Pipeline{}, err
	}
	if len(tokens) == 0 {
		return Pipeline{}, nil
	}
	items, err := buildChain(tokens)
	if err != nil {
		return Pipeline{}, err
	}
	if len(items) == 0 {
		return Pipeline{}, nil
	}
	return items[0].Pipeline, nil
}

// Parse parses a command line into chained pipelines, expanding variables, home tilde, and globs.
func Parse(line string, lookup EnvLookup, lastExit int) ([]ChainItem, error) {
	tokens, err := tokenize(line, Options{Lookup: lookup, LastExit: lastExit})
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, nil
	}
	return buildChain(tokens)
}

func buildChain(tokens []token) ([]ChainItem, error) {

	var items []ChainItem
	var currentPipeline Pipeline
	var currentCmd Command

	flushCmd := func() error {
		if len(currentCmd.Args) == 0 && len(currentCmd.Redirects) == 0 {
			return nil
		}
		if len(currentCmd.Args) == 0 {
			return fmt.Errorf("syntax error: redirection without command")
		}
		currentPipeline.Commands = append(currentPipeline.Commands, currentCmd)
		currentCmd = Command{}
		return nil
	}

	flushPipeline := func(op ChainOp) error {
		if err := flushCmd(); err != nil {
			return err
		}
		if len(currentPipeline.Commands) == 0 {
			return fmt.Errorf("syntax error: unexpected operator")
		}
		items = append(items, ChainItem{Pipeline: currentPipeline, Op: op})
		currentPipeline = Pipeline{}
		return nil
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch tok.kind {
		case tokWord:
			if !tok.quoted && hasGlobChars(tok.value) {
				matches, err := filepath.Glob(tok.value)
				if err == nil && len(matches) > 0 {
					sort.Strings(matches)
					currentCmd.Args = append(currentCmd.Args, matches...)
					continue
				}
			}
			currentCmd.Args = append(currentCmd.Args, tok.value)

		case tokErrToOut:
			currentCmd.Redirects = append(currentCmd.Redirects, Redirect{
				Kind: RedirectErrToOut,
			})

		case tokOutToErr:
			currentCmd.Redirects = append(currentCmd.Redirects, Redirect{
				Kind: RedirectOutToErr,
			})

		case tokIn, tokOut, tokAppend, tokErrOut, tokErrAppend, tokBothOut:
			if i+1 >= len(tokens) || tokens[i+1].kind != tokWord {
				return nil, fmt.Errorf("syntax error: expected file path after %s", tok.value)
			}
			i++
			target := tokens[i].value
			currentCmd.Redirects = append(currentCmd.Redirects, Redirect{
				Kind:   tokenToRedirect(tok.kind),
				Target: target,
			})

		case tokPipe:
			if err := flushCmd(); err != nil {
				return nil, err
			}
			if len(currentPipeline.Commands) == 0 {
				return nil, fmt.Errorf("syntax error: unexpected '|'")
			}
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("syntax error: trailing '|'")
			}

		case tokSemi:
			if len(currentCmd.Args) == 0 && len(currentCmd.Redirects) == 0 && len(currentPipeline.Commands) == 0 {
				continue // skip empty statements like ";;" or leading ";"
			}
			if err := flushPipeline(ChainSeq); err != nil {
				return nil, err
			}

		case tokAnd:
			if err := flushPipeline(ChainAnd); err != nil {
				return nil, err
			}
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("syntax error: trailing '&&'")
			}

		case tokOr:
			if err := flushPipeline(ChainOr); err != nil {
				return nil, err
			}
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("syntax error: trailing '||'")
			}
		}
	}

	if len(currentCmd.Args) > 0 || len(currentCmd.Redirects) > 0 || len(currentPipeline.Commands) > 0 {
		if err := flushPipeline(ChainNone); err != nil {
			return nil, err
		}
	}

	return items, nil
}

func tokenToRedirect(k tokenKind) RedirectKind {
	switch k {
	case tokIn:
		return RedirectIn
	case tokOut:
		return RedirectOut
	case tokAppend:
		return RedirectAppend
	case tokErrOut:
		return RedirectErrOut
	case tokErrAppend:
		return RedirectErrAppend
	case tokBothOut:
		return RedirectBothOut
	case tokErrToOut:
		return RedirectErrToOut
	case tokOutToErr:
		return RedirectOutToErr
	default:
		return RedirectOut
	}
}

func hasGlobChars(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func isShellMeta(ch byte) bool {
	switch ch {
	case ' ', '\t', '"', '\'', '|', '&', ';', '<', '>', '$', '\\', '#':
		return true
	default:
		return false
	}
}

func tokenize(line string, opts Options) ([]token, error) {
	var tokens []token
	var buf strings.Builder
	inWord := false
	wordQuoted := false

	flushWord := func() {
		if !inWord {
			return
		}
		val := buf.String()
		if !wordQuoted {
			val = expandTilde(val)
		}
		tokens = append(tokens, token{kind: tokWord, value: val, quoted: wordQuoted})
		buf.Reset()
		inWord = false
		wordQuoted = false
	}

	n := len(line)
	for i := 0; i < n; i++ {
		ch := line[i]

		// Whitespace separates tokens.
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			flushWord()
			continue
		}

		// Comment starts at an unquoted '#' at the beginning of a word.
		if ch == '#' && !inWord {
			break
		}

		// Operators (when not inside quotes).
		switch ch {
		case ';':
			flushWord()
			tokens = append(tokens, token{kind: tokSemi, value: ";"})
			continue
		case '|':
			flushWord()
			if i+1 < n && line[i+1] == '|' {
				tokens = append(tokens, token{kind: tokOr, value: "||"})
				i++
			} else {
				tokens = append(tokens, token{kind: tokPipe, value: "|"})
			}
			continue
		case '&':
			if i+1 < n && line[i+1] == '&' {
				flushWord()
				tokens = append(tokens, token{kind: tokAnd, value: "&&"})
				i++
				continue
			}
			if i+1 < n && line[i+1] == '>' {
				flushWord()
				tokens = append(tokens, token{kind: tokBothOut, value: "&>"})
				i++
				continue
			}
		case '<':
			flushWord()
			tokens = append(tokens, token{kind: tokIn, value: "<"})
			continue
		case '>':
			flushWord()
			if i+1 < n && line[i+1] == '>' {
				tokens = append(tokens, token{kind: tokAppend, value: ">>"})
				i++
			} else {
				tokens = append(tokens, token{kind: tokOut, value: ">"})
			}
			continue
		case '1':
			if !inWord && i+3 < n && line[i+1] == '>' && line[i+2] == '&' && line[i+3] == '2' {
				tokens = append(tokens, token{kind: tokOutToErr, value: "1>&2"})
				i += 3
				continue
			}
		case '2':
			if !inWord && i+3 < n && line[i+1] == '>' && line[i+2] == '&' && line[i+3] == '1' {
				tokens = append(tokens, token{kind: tokErrToOut, value: "2>&1"})
				i += 3
				continue
			}
			if !inWord && i+1 < n && line[i+1] == '>' {
				if i+2 < n && line[i+2] == '>' {
					tokens = append(tokens, token{kind: tokErrAppend, value: "2>>"})
					i += 2
				} else {
					tokens = append(tokens, token{kind: tokErrOut, value: "2>"})
					i++
				}
				continue
			}
		}

		// Word content.
		inWord = true

		switch ch {
		case '\'':
			wordQuoted = true
			i++
			closed := false
			for i < n {
				if line[i] == '\'' {
					closed = true
					break
				}
				buf.WriteByte(line[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("syntax error: unterminated single quote")
			}

		case '"':
			wordQuoted = true
			i++
			closed := false
			for i < n {
				c := line[i]
				if c == '"' {
					closed = true
					break
				}
				if c == '\\' && i+1 < n {
					next := line[i+1]
					if next == '"' || next == '\\' || next == '$' || next == '%' {
						buf.WriteByte(next)
						i += 2
						continue
					}
				}
				if c == '$' {
					val, adv, err := readDollarVar(line, i, opts)
					if err != nil {
						return nil, err
					}
					buf.WriteString(val)
					i += adv
					continue
				}
				if c == '%' {
					if val, adv, ok := readPercentVar(line, i, opts.Lookup); ok {
						buf.WriteString(val)
						i += adv
						continue
					}
				}
				buf.WriteByte(c)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("syntax error: unterminated double quote")
			}

		case '\\':
			// Preserve Windows path backslashes unless escaping a shell metacharacter.
			if i+1 < n && isShellMeta(line[i+1]) {
				buf.WriteByte(line[i+1])
				i++
			} else {
				buf.WriteByte('\\')
			}

		case '$':
			val, adv, err := readDollarVar(line, i, opts)
			if err != nil {
				return nil, err
			}
			buf.WriteString(val)
			i += adv - 1

		case '%':
			if val, adv, ok := readPercentVar(line, i, opts.Lookup); ok {
				buf.WriteString(val)
				i += adv - 1
			} else {
				buf.WriteByte('%')
			}

		default:
			buf.WriteByte(ch)
		}
	}

	flushWord()
	return tokens, nil
}

// readDollarVar parses $VAR, ${VAR}, $(cmd), $?, or $$ starting at index i.
// Returns the expanded string and how many bytes were consumed from line[i:].
func readDollarVar(line string, i int, opts Options) (string, int, error) {
	if i+1 >= len(line) {
		return "$", 1, nil
	}
	next := line[i+1]
	if next == '?' {
		return strconv.Itoa(opts.LastExit), 2, nil
	}
	if next == '$' {
		return strconv.Itoa(os.Getpid()), 2, nil
	}
	if next == '(' {
		inner, endIdx, err := scanCmdSubst(line, i)
		if err != nil {
			return "", 0, err
		}
		out := ""
		if opts.CmdSubst != nil {
			out, err = opts.CmdSubst(inner)
			if err != nil {
				return "", 0, err
			}
			out = strings.TrimRight(out, "\r\n")
		}
		return out, endIdx - i + 1, nil
	}
	if next == '{' {
		end := strings.IndexByte(line[i+2:], '}')
		if end != -1 {
			name := line[i+2 : i+2+end]
			if name == "?" {
				return strconv.Itoa(opts.LastExit), end + 3, nil
			}
			if opts.Lookup != nil {
				if val, ok := opts.Lookup(name); ok {
					return val, end + 3, nil
				}
			}
			return "", end + 3, nil
		}
		return "${", 2, nil
	}

	if !isVarStart(next) {
		return "$", 1, nil
	}
	j := i + 1
	for j < len(line) && isVarChar(line[j]) {
		j++
	}
	name := line[i+1 : j]
	if opts.Lookup != nil {
		if val, ok := opts.Lookup(name); ok {
			return val, j - i, nil
		}
	}
	return "", j - i, nil
}

// readPercentVar parses Windows-style %VAR% starting at index i.
func readPercentVar(line string, i int, lookup EnvLookup) (string, int, bool) {
	end := strings.IndexByte(line[i+1:], '%')
	if end <= 0 {
		return "", 0, false
	}
	name := line[i+1 : i+1+end]
	for k := 0; k < len(name); k++ {
		if !isVarChar(name[k]) {
			return "", 0, false
		}
	}
	if lookup != nil {
		if val, ok := lookup(name); ok {
			return val, end + 2, true
		}
	}
	return "", end + 2, true
}

func isVarStart(b byte) bool {
	return b == '_' || unicode.IsLetter(rune(b))
}

func isVarChar(b byte) bool {
	return b == '_' || unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b))
}

func expandTilde(s string) string {
	if s != "~" && !strings.HasPrefix(s, "~/") && !strings.HasPrefix(s, "~\\") {
		return s
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return s
	}
	if s == "~" {
		return home
	}
	return filepath.Join(home, s[2:])
}
