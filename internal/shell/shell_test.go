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

func TestBrokenPipeSilentExit(t *testing.T) {
	sh, out, errOut := newShell(t)
	dir := t.TempDir()
	bigFile := filepath.Join(dir, "lines.txt")
	var content strings.Builder
	for i := 0; i < 5000; i++ {
		content.WriteString("line data entry\n")
	}
	if err := os.WriteFile(bigFile, []byte(content.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	code := sh.Eval(context.Background(), `cat "`+bigFile+`" | head -n 2`)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if errOut.Len() != 0 {
		t.Fatalf("expected no broken pipe noise on stderr, got %q", errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines from head, got %d", len(lines))
	}
}

func TestMetricsTelemetry(t *testing.T) {
	sh, out, errOut := newShell(t)
	sh.Eval(context.Background(), `echo "x=$(printf ok)" | grep ok`)
	sh.Eval(context.Background(), `false`)

	snap := sh.Metrics.Snapshot()
	if snap.CommandsTotal < 2 || snap.PipelinesRun < 1 || snap.SubstitutionsRun < 1 || snap.FailedCommands < 1 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}

	out.Reset()
	if code := sh.Eval(context.Background(), `metrics --json`); code != 0 {
		t.Fatalf("metrics --json failed: %s", errOut.String())
	}
	if !strings.Contains(out.String(), `"commands_total"`) || !strings.Contains(out.String(), `"p95_latency_ms"`) {
		t.Fatalf("expected JSON telemetry fields, got %q", out.String())
	}
}
