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