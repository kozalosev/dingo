package transpiler

import (
	"strings"
	"testing"
)

func TestGuardWithGoCall(t *testing.T) {
	const header = `package main

import (
	"strconv"

	"github.com/MadAppGang/dingo/pkg/dgo"
)

type store struct{}

func (store) Get() dgo.Result[int, error] { return dgo.Ok[int, error](1) }

type server struct{ store store }

`
	tests := []struct {
		name, src, want string
	}{
		{"declaration", "func f(s string) error {\n\tguard n := strconv.Atoi(s) else |err| { return err }\n\tprintln(n)\n\treturn nil\n}\n",
			"tmp, tmpErr := strconv.Atoi(s) if tmpErr != nil { err := tmpErr return err } n := tmp"},
		{"assignment", "func f(s string) error {\n\tvar n int\n\tguard n = strconv.Atoi(s) else |e| { return e }\n\tprintln(n)\n\treturn nil\n}\n",
			"if tmpErr != nil { e := tmpErr return e } n = tmp"},
		{"Result method with the name of a Go method", "func (s server) Get() (int, error) {\n\tguard n := s.store.Get() else |err| { return 0, err }\n\treturn n, nil\n}\n",
			"tmp := s.store.Get() if tmp.IsErr() { err := tmp.Err return 0, err } n := tmp.Ok"},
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
