package transpiler

import (
	"strings"
	"testing"
)

// The error type of a Result doesn't have to implement error. The package of
// Result is unknown here on purpose: that must not matter.
func TestResultWrapperWithEnumError(t *testing.T) {
	const src = `package main

import "example.com/unknown/dgo"

enum Rejection { Busy, Bad { cause: error } }

type Player struct{ n int }

func find(n int) dgo.Result[*Player, Rejection] {
	if n == 0 {
		return NewRejectionBusy()
	}
	if n == 1 {
		var why Rejection = NewRejectionBusy()
		return why
	}
	return &Player{n}
}
`
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"dgo.Err[*Player, Rejection](NewRejectionBusy())",
		"dgo.Err[*Player, Rejection](why)",
		"dgo.Ok[*Player, Rejection](&Player{n})",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
}
