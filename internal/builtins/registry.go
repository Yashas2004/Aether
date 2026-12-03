package builtins

import (
	"fmt"
	"io"
	"os"
	"strings"

	"myshell/internal/shell"
)

// RegisterAll registers every built-in command onto the given Shell.
func RegisterAll(sh *shell.Shell) {
	registerFS(sh)
	registerText(sh)
	registerSys(sh)
}

func formatSize(bytes int64, human bool) string {
	if !human {
		return fmt.Sprintf("%d", bytes)
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%dB", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	suffixes := []string{"K", "M", "G", "T", "P"}
	if exp >= len(suffixes) {
		exp = len(suffixes) - 1
	}
	return fmt.Sprintf("%.1f%s", float64(bytes)/float64(div), suffixes[exp])
}

// openInputStreams opens file arguments or returns stdin if no files are specified.
type namedReader struct {
	name string
	r    io.ReadCloser
}

func openInputFiles(args []string, stdin io.Reader) ([]namedReader, func(), error) {
	if len(args) == 0 {
		return []namedReader{{name: "-", r: io.NopCloser(stdin)}}, func() {}, nil
	}
	var readers []namedReader
	var toClose []io.Closer
	cleanup := func() {
		for _, c := range toClose {
			_ = c.Close()
		}
	}
	for _, path := range args {
		if path == "-" {
			readers = append(readers, namedReader{name: "-", r: io.NopCloser(stdin)})
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			cleanup()
			return nil, func() {}, err
		}
		toClose = append(toClose, f)
		readers = append(readers, namedReader{name: path, r: f})
	}
	return readers, cleanup, nil
}

// parseFlags splits short combined flags (e.g. -la) from positional arguments.
func parseFlags(args []string) (flags map[byte]bool, positional []string) {
	flags = make(map[byte]bool)
	stopFlags := false
	for _, arg := range args {
		if !stopFlags && arg == "--" {
			stopFlags = true
			continue
		}
		if !stopFlags && len(arg) > 1 && arg[0] == '-' {
			for i := 1; i < len(arg); i++ {
				flags[arg[i]] = true
			}
			continue
		}
		positional = append(positional, arg)
	}
	return flags, positional
}

func isHiddenName(name string) bool {
	return strings.HasPrefix(name, ".")
}
