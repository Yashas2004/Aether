package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"

	"myshell/internal/builtins"
	"myshell/internal/lineedit"
	"myshell/internal/platform"
	"myshell/internal/shell"
)

const version = "1.1.0"

func main() {
	isTTY := platform.EnableANSI() && platform.IsTerminal(os.Stdin)

	sh := shell.New(os.Stdin, os.Stdout, os.Stderr, isTTY)
	builtins.RegisterAll(sh)

	// Default convenience aliases (can be overridden in ~/.myshellrc or unaliased).
	sh.SetAlias("ll", "ls -la")
	sh.SetAlias("la", "ls -a")

	home, _ := os.UserHomeDir()
	historyPath := ""
	if home != "" {
		historyPath = filepath.Join(home, ".myshell_history")
		sh.LoadHistory(historyPath)

		rcPath := filepath.Join(home, ".myshellrc")
		if _, err := os.Stat(rcPath); err == nil {
			sh.ExecuteScript(context.Background(), rcPath)
		}
	}

	// CLI flags: -c "<command>", --version / -v, or script file argument.
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-v":
			fmt.Printf("Myshell v%s\n", version)
			return
		case "-c":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "myshell: -c requires a command string")
				os.Exit(2)
			}
			code := sh.Eval(context.Background(), strings.Join(args[1:], " "))
			os.Exit(code)
		default:
			if !strings.HasPrefix(args[0], "-") {
				code := sh.ExecuteScript(context.Background(), args[0])
				os.Exit(code)
			}
		}
	}

	if isTTY {
		printBanner(sh)
	}

	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, os.Interrupt)

	var cancelMu sync.Mutex
	var activeCancel context.CancelFunc

	go func() {
		for range sigCh {
			cancelMu.Lock()
			if activeCancel != nil {
				activeCancel()
			}
			cancelMu.Unlock()
		}
	}()

	completer := lineedit.DefaultCompleter(sh.CommandNames)
	reader := bufio.NewReader(os.Stdin)

	for {
		var line string
		var err error

		if isTTY {
			if restore, ok := platform.EnableRawMode(); ok {
				ed := lineedit.New(lineedit.Config{
					In:        os.Stdin,
					Out:       os.Stdout,
					Prompt:    sh.FormatPrompt,
					History:   sh.HistoryCopy(),
					Complete:  completer,
					TermWidth: platform.TerminalWidth,
				})
				line, err = ed.ReadLine()
				restore()
				if errors.Is(err, lineedit.ErrInterrupted) {
					continue
				}
			} else {
				fmt.Fprint(os.Stdout, sh.FormatPrompt())
				line, err = readLogicalLine(reader)
			}
		} else {
			line, err = readLogicalLine(reader)
		}

		if err != nil && len(line) == 0 {
			if err == io.EOF {
				break
			}
			fmt.Fprintf(os.Stderr, "myshell: read error: %v\n", err)
			break
		}

		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if !strings.HasPrefix(trimmed, "!") {
				sh.AddHistory(trimmed)
			}

			ctx, cancel := context.WithCancel(context.Background())
			cancelMu.Lock()
			activeCancel = cancel
			cancelMu.Unlock()

			sh.Eval(ctx, trimmed)

			cancelMu.Lock()
			activeCancel = nil
			cancelMu.Unlock()
			cancel()
		}

		if sh.ShouldExit {
			break
		}
		if err == io.EOF {
			break
		}
	}

	if historyPath != "" {
		_ = sh.SaveHistory(historyPath)
	}
	os.Exit(sh.ExitCode)
}
