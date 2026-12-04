package lineedit

import (
	"bytes"
	"strings"
	"testing"
)

func BenchmarkDefaultCompleter(b *testing.B) {
	completer := DefaultCompleter(func() []string {
		return []string{"cat", "cd", "clear", "cp", "cut", "ls", "mkdir", "metrics", "pwd", "sort", "stat", "sysinfo"}
	})
	buf := []rune("sy")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, matches := completer(buf, len(buf))
		if len(matches) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkEditorReadLine(b *testing.B) {
	var out bytes.Buffer
	payload := "ls -la | grep main\r"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out.Reset()
		ed := New(Config{
			In:     strings.NewReader(payload),
			Out:    &out,
			Prompt: func() string { return "> " },
		})
		line, err := ed.ReadLine()
		if err != nil || line != "ls -la | grep main" {
			b.Fatalf("unexpected readline: %q err=%v", line, err)
		}
	}
}
