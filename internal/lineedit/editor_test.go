package lineedit

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorTypingEditingAndHistory(t *testing.T) {
	// Type "ehco" -> Left Left -> Backspace -> Left -> 'h' -> End -> " hi" -> Enter
	// Or simpler: test Up/Down history + cursor left/right + backspace
	input := strings.Join([]string{
		"echp",
		"\x7f",     // backspace -> "ech"
		"o hi",     // -> "echo hi"
		"\x1b[D",   // Left -> before 'i'
		"\x1b[D",   // Left -> before 'h'
		"!",        // -> "echo !hi"
		"\x1b[F",   // End
		"\r",       // Enter
	}, "")

	var out bytes.Buffer
	ed := New(Config{
		In:      strings.NewReader(input),
		Out:     &out,
		Prompt:  func() string { return "> " },
		History: []string{"ls -la", "pwd"},
	})

	line, err := ed.ReadLine()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if line != "echo !hi" {
		t.Fatalf("got %q, want %q", line, "echo !hi")
	}
}

func TestEditorHistoryNavigationAndDraftPreservation(t *testing.T) {
	// Type "partial", press Up (gets "pwd"), Up (gets "ls -la"), Down (gets "pwd"), Down (restores "partial"), Enter
	input := "partial" + "\x1b[A" + "\x1b[A" + "\x1b[B" + "\x1b[B" + "\r"
	var out bytes.Buffer
	ed := New(Config{
		In:      strings.NewReader(input),
		Out:     &out,
		Prompt:  func() string { return "> " },
		History: []string{"ls -la", "pwd"},
	})

	line, err := ed.ReadLine()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if line != "partial" {
		t.Fatalf("got %q, want %q", line, "partial")
	}
}

func TestEditorCtrlCAndCtrlD(t *testing.T) {
	var out bytes.Buffer
	ed := New(Config{
		In:  strings.NewReader("abc\x03"),
		Out: &out,
	})
	if _, err := ed.ReadLine(); !errors.Is(err, ErrInterrupted) {
		t.Fatalf("expected ErrInterrupted, got %v", err)
	}

	edEOF := New(Config{
		In:  strings.NewReader("\x04"),
		Out: &out,
	})
	if _, err := edEOF.ReadLine(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, got %v", err)
	}
}

func TestEditorTabCompletion(t *testing.T) {
	t.Setenv("PATH", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alpha_report.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	origWd, _ := os.Getwd()
	_ = os.Chdir(dir)
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	// Complete "sysin" -> "sysinfo " and "alpha_" -> "alpha_report.txt "
	input := "sysin\talpha_\t\r"
	var out bytes.Buffer
	ed := New(Config{
		In:  strings.NewReader(input),
		Out: &out,
		Complete: DefaultCompleter(func() []string {
			return []string{"sysinfo", "sort", "stat"}
		}),
	})

	line, err := ed.ReadLine()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if line != "sysinfo alpha_report.txt " {
		t.Fatalf("got %q, want %q", line, "sysinfo alpha_report.txt ")
	}
}
