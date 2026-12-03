package shell_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"myshell/internal/builtins"
	"myshell/internal/shell"
)

func BenchmarkEvalPipeline(b *testing.B) {
	var out, errOut bytes.Buffer
	sh := shell.New(strings.NewReader(""), &out, &errOut, false)
	builtins.RegisterAll(sh)
	ctx := context.Background()

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out.Reset()
		errOut.Reset()
		code := sh.Eval(ctx, `printf "z\na\nm\na\n" | sort | uniq -c | grep a`)
		if code != 0 {
			b.Fatalf("eval failed: %d %s", code, errOut.String())
		}
	}
}
