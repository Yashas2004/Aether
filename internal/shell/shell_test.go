package shell_test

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

func newShell(t *testing.T) (*shell.Shell, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	sh := shell.New(strings.NewReader(""), &out, &errOut, false)
	builtins.RegisterAll(sh)
	return sh, &out, &errOut
}

func TestCommandSubstitution(t *testing.T) {
	sh, out, errOut := newShell(t)
	code := sh.Eval(context.Background(), `echo "res=$(printf 'hello world')"`)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "res=hello world" {
		t.Fatalf("expected 'res=hello world', got %q", out.String())
	}
}

func TestStderrToStdoutRedirect(t *testing.T) {
	sh, _, errOut := newShell(t)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "combined.log")

	code := sh.Eval(context.Background(), `ls nonexistent_file_xyz > "`+logPath+`" 2>&1`)
	if code == 0 {
		t.Fatalf("expected non-zero exit for missing file")
	}
	if errOut.Len() != 0 {
		t.Fatalf("expected empty stderr after 2>&1, got %q", errOut.String())
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "cannot access") {
		t.Fatalf("expected redirected error message in file, got %q", string(data))
	}
}
