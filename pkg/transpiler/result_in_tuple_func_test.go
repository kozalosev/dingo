package transpiler

import (
	"strings"
	"testing"
)

func TestResultPropagationInTupleFunction(t *testing.T) {
	const header = "package main\n\nimport \"github.com/MadAppGang/dingo/pkg/dgo\"\n\nfunc g() dgo.Result[int, error] { return dgo.Ok[int, error](1) }\n\n"
	tests := []struct {
		name, src, want string
	}{
		{"statement", "func f() (int, string, error) {\n\tv := g()?\n\treturn v, \"\", nil\n}\n", `return 0, "", tmp.MustErr()`},
		{"context", "func f() (int, error) {\n\tv := g() ? \"ctx\"\n\treturn v, nil\n}\n", `return 0, fmt.Errorf("ctx: %w", tmp.MustErr())`},
		{"bare", "func f() (bool, error) {\n\tg()?\n\treturn true, nil\n}\n", "return false, tmp.MustErr()"},
		{"error only", "func f() error {\n\tv := g()?\n\tprintln(v)\n\treturn nil\n}\n", "return tmp.MustErr()"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := PureASTTranspile([]byte(header+tt.src), "test.dingo")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), tt.want) {
				t.Errorf("missing %q in:\n%s", tt.want, out)
			}
		})
	}
}
