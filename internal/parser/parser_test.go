package parser

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseQuotingAndWindowsPaths(t *testing.T) {
	lookup := func(name string) (string, bool) {
		if name == "NAME" {
			return "Myshell", true
		}
		return "", false
	}

	items, err := Parse(`echo "hello $NAME" 'raw $NAME' C:\Users\Yashas\test`, lookup, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || len(items[0].Pipeline.Commands) != 1 {
		t.Fatalf("unexpected AST shape: %+v", items)
	}
	got := items[0].Pipeline.Commands[0].Args
	want := []string{"echo", "hello Myshell", "raw $NAME", `C:\Users\Yashas\test`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseVariablesAndExitStatus(t *testing.T) {
	lookup := func(name string) (string, bool) {
		if name == "FOO" {
			return "bar", true
		}
		return "", false
	}

	items, err := Parse(`echo ${FOO} %FOO% $?`, lookup, 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := items[0].Pipeline.Commands[0].Args
	want := []string{"echo", "bar", "bar", "42"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParsePipelinesRedirectsAndChains(t *testing.T) {
	items, err := Parse(`cat < in.txt | grep foo >> out.txt 2> err.log && echo ok || echo fail; pwd`, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("expected 4 chain items, got %d", len(items))
	}
	if items[0].Op != ChainAnd || items[1].Op != ChainOr || items[2].Op != ChainSeq || items[3].Op != ChainNone {
		t.Fatalf("unexpected chain ops: %+v", items)
	}
	pl := items[0].Pipeline
	if len(pl.Commands) != 2 {
		t.Fatalf("expected 2 commands in pipeline, got %d", len(pl.Commands))
	}
	if len(pl.Commands[0].Redirects) != 1 || pl.Commands[0].Redirects[0].Kind != RedirectIn {
		t.Fatalf("expected RedirectIn on first command, got %+v", pl.Commands[0].Redirects)
	}
	if len(pl.Commands[1].Redirects) != 2 ||
		pl.Commands[1].Redirects[0].Kind != RedirectAppend ||
		pl.Commands[1].Redirects[1].Kind != RedirectErrOut {
		t.Fatalf("unexpected redirects on second command: %+v", pl.Commands[1].Redirects)
	}
}

func TestParseGlobs(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pattern := filepath.Join(dir, "*.txt")
	items, err := Parse("ls "+pattern, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := items[0].Pipeline.Commands[0].Args
	want := []string{"ls", filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseSyntaxErrors(t *testing.T) {
	cases := []string{
		`echo "unterminated`,
		`echo 'unterminated`,
		`ls |`,
		`echo >`,
		`&& echo hi`,
	}
	for _, tc := range cases {
		if _, err := Parse(tc, nil, 0); err == nil {
			t.Errorf("expected error for %q, got nil", tc)
		}
	}
}
