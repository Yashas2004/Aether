package builtins_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myshell/internal/builtins"
	"myshell/internal/shell"
)

func newTestShell(t *testing.T) (*shell.Shell, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	sh := shell.New(strings.NewReader(""), &out, &errOut, false)
	builtins.RegisterAll(sh)
	return sh, &out, &errOut
}

func TestPipelineAndTextBuiltins(t *testing.T) {
	sh, out, errOut := newTestShell(t)
	code := sh.Eval(context.Background(), `printf "banana\napple\nbanana\ncherry\n" | sort | uniq -c | grep banana`)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errOut.String())
	}
	got := strings.TrimSpace(out.String())
	if got != "2 banana" {
		t.Fatalf("expected '2 banana', got %q", got)
	}
}

func TestRedirectionAndFileOperations(t *testing.T) {
	dir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWd) })

	sh, out, errOut := newTestShell(t)
	if code := sh.Eval(context.Background(), "cd "+dir); code != 0 {
		t.Fatalf("cd failed: %s", errOut.String())
	}

	if code := sh.Eval(context.Background(), `mkdir -p sub/nested && echo "line1" > sub/test.txt && echo "line2" >> sub/test.txt`); code != 0 {
		t.Fatalf("chained file creation failed: %s", errOut.String())
	}

	out.Reset()
	if code := sh.Eval(context.Background(), `cat sub/test.txt | wc -l`); code != 0 {
		t.Fatalf("wc failed: %s", errOut.String())
	}
	if strings.TrimSpace(out.String()) != "2" {
		t.Fatalf("expected 2 lines, got %q", out.String())
	}

	if code := sh.Eval(context.Background(), `cp sub/test.txt sub/copy.txt && mv sub/copy.txt sub/nested/moved.txt`); code != 0 {
		t.Fatalf("cp/mv failed: %s", errOut.String())
	}

	out.Reset()
	if code := sh.Eval(context.Background(), `find sub -name "*.txt" | sort`); code != 0 {
		t.Fatalf("find failed: %s", errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 found files, got %q", lines)
	}

	if _, err := os.Stat(filepath.Join(dir, "sub", "nested", "moved.txt")); err != nil {
		t.Fatalf("expected moved file to exist: %v", err)
	}
}
