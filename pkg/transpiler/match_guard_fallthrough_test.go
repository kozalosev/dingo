package transpiler

import (
	"strings"
	"testing"
)

// A false guard must continue with the default arm, not leave the switch.
func TestMatchFalseGuardReachesDefaultArm(t *testing.T) {
	const header = "package main\n\nimport \"github.com/MadAppGang/dingo/pkg/dgo\"\n\nenum Kind { Foo { n: int }, Bar }\n\nvar _ dgo.Option[int]\n\n"
	tests := []struct {
		name, src, want string
	}{
		{
			"wildcard in return",
			"func f(s string, n int) int {\n\treturn match s {\n\t\t\"a\" if n > 1 => 1,\n\t\t_ => 2,\n\t}\n}\n",
			"if n > 1 { return 1 } else { return 2 }",
		},
		{
			"wildcard in assignment",
			"func f(k Kind) int {\n\tr := match k {\n\t\tFoo(n) if n > 1 => 1,\n\t\t_ => 2,\n\t}\n\treturn r\n}\n",
			"if n > 1 { r = 1 } else { r = 2 }",
		},
		{
			"variable",
			"func f(s string, n int) string {\n\treturn match s {\n\t\t\"a\" if n > 1 => \"A\",\n\t\tother => other,\n\t}\n}\n",
			"if n > 1 { return \"A\" } else { other := val return other }",
		},
		{
			"option",
			"func f(o dgo.Option[int]) int {\n\treturn match o {\n\t\tSome(n) if n > 1 => n,\n\t\t_ => 2,\n\t}\n}\n",
			"if n > 1 { return n } else { return 2 }",
		},
		{
			"result",
			"func f(r dgo.Result[int, error]) int {\n\treturn match r {\n\t\tOk(n) if n > 1 => n,\n\t\t_ => 2,\n\t}\n}\n",
			"if n > 1 { return n } else { return 2 }",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := PureASTTranspile([]byte(header+tt.src), "test.dingo")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(strings.Fields(string(out)), " "), tt.want) {
				t.Errorf("missing %q in:\n%s", tt.want, out)
			}
		})
	}
}
