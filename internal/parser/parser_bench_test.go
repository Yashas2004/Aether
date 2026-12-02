package parser

import "testing"

func BenchmarkSplitChain(b *testing.B) {
	line := `export FOO=bar && cat "in file.txt" | grep -i "pattern" > out.txt 2>&1 || echo "failed" ; pwd`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		items, err := SplitChain(line)
		if err != nil || len(items) != 4 {
			b.Fatalf("unexpected result: items=%d err=%v", len(items), err)
		}
	}
}

func BenchmarkParsePipeline(b *testing.B) {
	segment := `cat "C:\Users\Name\Documents\data.log" | grep -n "ERROR" | sort -u | head -n 20 > summary.txt 2>&1`
	lookup := func(name string) (string, bool) { return "", false }
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		pl, err := ParsePipeline(segment, lookup, 0)
		if err != nil || len(pl.Commands) != 4 {
			b.Fatalf("unexpected result: cmds=%d err=%v", len(pl.Commands), err)
		}
	}
}
