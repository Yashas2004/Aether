package builtins_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"myshell/internal/builtins"
	"myshell/internal/shell"
)

func BenchmarkGrepPipeline(b *testing.B) {
	var out, errOut bytes.Buffer
	sh := shell.New(strings.NewReader(""), &out, &errOut, false)
	builtins.RegisterAll(sh)
	ctx := context.Background()

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out.Reset()
		errOut.Reset()
		if code := sh.Eval(ctx, `seq 1 200 | grep -c "^1"`); code != 0 {
			b.Fatalf("grep pipeline failed: %s", errOut.String())
		}
	}
}

func BenchmarkSortUniq(b *testing.B) {
	var out, errOut bytes.Buffer
	sh := shell.New(strings.NewReader(""), &out, &errOut, false)
	builtins.RegisterAll(sh)
	ctx := context.Background()

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out.Reset()
		errOut.Reset()
		if code := sh.Eval(ctx, `seq 1 100 | sort -rn | uniq`); code != 0 {
			b.Fatalf("sort|uniq failed: %s", errOut.String())
		}
	}
}
