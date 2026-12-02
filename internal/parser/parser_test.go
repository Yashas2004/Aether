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
