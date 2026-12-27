package transpiler

import (
	"strings"
	"testing"
)

func TestLambdaTypeAnnotations(t *testing.T) {
	tests := map[string]string{
		"|p: *P| p.n":                                    "func(p *P) any { return p.n }",
		"|p *P| p.n":                                     "func(p *P) any { return p.n }",
		"(p: *P) => p.n":                                 "func(p *P) any { return p.n }",
		"|a: map[string][]int, k: string| a[k]":          "func(a map[string][]int, k string) any { return a[k] }",
		"(p: *P): []int => []int{p.n}":                   "func(p *P) []int { return []int{p.n} }",
		"|x: int| -> dgo.Option[int] { return find(x) }": "func(x int) dgo.Option[int] { return find(x) }",
		"|x: int| x<<2 % 3":                              "func(x int) any { return x<<2 % 3 }",
	}
	for lambda, want := range tests {
		t.Run(lambda, func(t *testing.T) {
			src := "package main\n\nfunc main() {\n\tuse(" + lambda + ")\n}\n"
			out, err := PureASTTranspileWithMappingsOpts([]byte(src), "test.dingo", TranspileOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(strings.Fields(string(out.GoCode)), " ")
			if !strings.Contains(strings.ReplaceAll(got, " ", ""), strings.ReplaceAll(want, " ", "")) {
				t.Errorf("missing %q in:\n%s", want, out.GoCode)
			}
		})
	}
}

func TestBitwiseOrIsNotLambda(t *testing.T) {
	const src = "package main\n\nfunc f(a, b, c int) int {\n\treturn a | b | c\n}\n"
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "return a | b | c") {
		t.Errorf("got:\n%s", out)
	}
}
