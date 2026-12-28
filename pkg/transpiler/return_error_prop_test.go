package transpiler

import (
	"strings"
	"testing"
)

func TestReturnErrorPropagation(t *testing.T) {
	const header = `package main

import "github.com/MadAppGang/dingo/pkg/dgo"

func pair() (int, error) { return 1, nil }
func triple() (int, string, error) { return 1, "", nil }
func check() error { return nil }
func result() dgo.Result[int, error] { return dgo.Ok[int, error](1) }

`
	tests := []struct {
		name, src, want string
	}{
		{"tuple in tuple function", "func f() (int, error) {\n\treturn pair()?\n}\n",
			"tmp, err := pair() if err != nil { return 0, err } return tmp, nil"},
		{"three values", "func f() (int, string, error) {\n\treturn triple()?\n}\n",
			"tmp, tmp_2, err := triple() if err != nil { return 0, \"\", err } return tmp, tmp_2, nil"},
		{"error only", "func f() error {\n\treturn check() ? \"ctx\"\n}\n",
			"err := check() if err != nil { return fmt.Errorf(\"ctx: %w\", err) } return nil"},
		{"tuple in Result function", "func f() dgo.Result[int, error] {\n\treturn pair()?\n}\n",
			"tmp, err := pair() if err != nil { return dgo.Err[int, error](err) } return dgo.Ok[int, error](tmp)"},
		{"Result in tuple function", "func f() (int, error) {\n\treturn result()?\n}\n",
			"tmp := result() if tmp.IsErr() { return 0, tmp.MustErr() } return tmp.MustOk(), nil"},
		{"Result in Result function", "func f() dgo.Result[int, error] {\n\treturn result()?\n}\n",
			"return dgo.Ok[int, error](tmp.MustOk())"},
		{"numbering after an assignment", "func f() (int, error) {\n\tx := pair()?\n\tprintln(x)\n\treturn pair()?\n}\n",
			"tmp1, err1 := pair() if err1 != nil { return 0, err1 } return tmp1, nil"},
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
