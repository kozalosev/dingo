package transpiler

import (
	"strings"
	"testing"
)

func TestMatchPatternAlternatives(t *testing.T) {
	const src = `package main

enum Shape { Circle { r: int }, Square { r: int }, Dot }

func literal(s string, n int) int {
	return match s {
		"a" | "b" if n > 1 => 10,
		"a" => 1,
		"x"
			| "y" => 3,
		_ => 2,
	}
}

func size(s Shape) int {
	r := match s {
		Circle(r) | Square(r) => r,
		Dot => 0,
	}
	return r
}
`
	out, err := PureASTTranspile([]byte(src), "test.dingo")
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{
		`case "a":`,
		`case "b":`,
		`case "x", "y":`,
		"case ShapeCircle:",
		"case ShapeSquare:",
	} {
		if strings.Count(got, want) != 1 {
			t.Errorf("want %s exactly once in:\n%s", want, got)
		}
	}
}

func TestMatchPatternAlternativesSyntaxError(t *testing.T) {
	const src = "package main\n\nfunc f(s string) int {\n\treturn match s {\n\t\t\"a\" | => 1,\n\t\t_ => 2,\n\t}\n}\n"
	if _, err := PureASTTranspile([]byte(src), "test.dingo"); err == nil {
		t.Error("expected an error for a missing alternative")
	}
}
