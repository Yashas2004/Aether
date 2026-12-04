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
	if code := sh.Eval(context.Background(), `cd "`+dir+`"`); code != 0 {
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

func TestChainingAndAliasesAndEnv(t *testing.T) {
	sh, out, _ := newTestShell(t)

	code := sh.Eval(context.Background(), `false && echo no || echo yes`)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if strings.TrimSpace(out.String()) != "yes" {
		t.Fatalf("expected 'yes', got %q", out.String())
	}

	out.Reset()
	sh.Eval(context.Background(), `export MYSHELL_TEST_VAR=hello_world && echo $MYSHELL_TEST_VAR`)
	if strings.TrimSpace(out.String()) != "hello_world" {
		t.Fatalf("expected 'hello_world', got %q", out.String())
	}
	sh.Eval(context.Background(), `unset MYSHELL_TEST_VAR`)

	out.Reset()
	sh.Eval(context.Background(), `alias greet="echo hi" && greet user`)
	if strings.TrimSpace(out.String()) != "hi user" {
		t.Fatalf("expected 'hi user', got %q", out.String())
	}

	out.Reset()
	sh.Eval(context.Background(), `false; echo $?`)
	if strings.TrimSpace(out.String()) != "1" {
		t.Fatalf("expected exit status 1, got %q", out.String())
	}
}

func TestSystemBuiltinsSmoke(t *testing.T) {
	sh, out, errOut := newTestShell(t)
	for _, cmd := range []string{"pwd", "whoami", "hostname", "uname -a", "sysinfo", "df -h", "ps", "help", "du -sh .", "seq 1 3", "sleep 1ms"} {
		out.Reset()
		errOut.Reset()
		if code := sh.Eval(context.Background(), cmd); code != 0 {
			t.Fatalf("command %q failed with %d: %s", cmd, code, errOut.String())
		}
		if out.Len() == 0 && !strings.HasPrefix(cmd, "sleep") {
			t.Fatalf("command %q produced empty output", cmd)
		}
	}
}

func TestExtendedBuiltins(t *testing.T) {
	sh, out, errOut := newTestShell(t)
	dir := t.TempDir()
	teeOut := filepath.Join(dir, "tee.txt")

	code := sh.Eval(context.Background(), `seq 1 2 5 | tee "`+teeOut+`" | sha256sum`)
	if code != 0 {
		t.Fatalf("pipeline failed: %s", errOut.String())
	}
	if !strings.Contains(out.String(), "  -") {
		t.Fatalf("expected sha256sum stdin output, got %q", out.String())
	}
	teeData, err := os.ReadFile(teeOut)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(strings.TrimSpace(string(teeData)), "\r\n", "\n") != "1\n3\n5" {
		t.Fatalf("unexpected tee output: %q", string(teeData))
	}

	out.Reset()
	sh.Eval(context.Background(), `basename /a/b/file.txt .txt && dirname /a/b/file.txt`)
	got := strings.ReplaceAll(strings.TrimSpace(out.String()), "\r\n", "\n")
	if got != "file\n"+filepath.FromSlash("/a/b") {
		t.Fatalf("unexpected basename/dirname output: %q", got)
	}
}
