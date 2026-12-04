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