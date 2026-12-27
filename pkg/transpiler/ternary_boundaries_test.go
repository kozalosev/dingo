package transpiler

import (
	"strings"
	"testing"
)

func TestTernaryDoesNotSwallowNextStatement(t *testing.T) {
	tests := map[string]struct{ body, keep string }{
		"call":           {"x := ok ? a : b\n\tprintln(x)", "println(x)"},
		"send":           {"x := ok ? a : b\n\tch <- x", "ch <- x"},
		"dereference":    {"x := ok ? a : b\n\t*p = x", "*p = x"},
		"after comment":  {"x := ok ? a : b // why\n\tprintln(x)", "println(x)"},
		"argument":       {"use(ok ? a : b)\n\tprintln(1)", "println(1)"},
		"blank line":     {"x := ok ? a : b\n\n\tprintln(x)", "println(x)"},
		"next statement": {"var x = ok ? a : b\n\ty, z := x, 1", "y, z := x, 1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			src := "package main\n\nfunc f(ok bool, a, b int, p *int, ch chan int) {\n\t" + tt.body + "\n}\n"
			out, err := PureASTTranspile([]byte(src), "test.dingo")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), tt.keep) {
				t.Errorf("lost %q in:\n%s", tt.keep, out)
			}
		})
	}
}

func TestMultilineTernary(t *testing.T) {
	for _, expr := range []string{
		"ok\n\t\t? a\n\t\t: b",
		"ok ?\n\t\ta :\n\t\tb",
		"ok ? a : b +\n\t\t1",
		"ok ? a : p\n\t\t.next",
	} {
		src := "package main\n\nfunc f() any {\n\treturn " + expr + "\n}\n"
		out, err := PureASTTranspile([]byte(src), "test.dingo")
		if err != nil {
			t.Errorf("%q: %v", expr, err)
		} else if strings.Contains(string(out), "?") {
			t.Errorf("%q: got:\n%s", expr, out)
		}
	}
}

func TestAssignmentDoesNotDeclareVariable(t *testing.T) {
	for _, stmt := range []string{"x = ok ? a : b", "s.x = ok ? a : b", "xs[0] = ok ? a : b", "x = match a { 1 => a, _ => b }"} {
		src := "package main\n\nfunc f() {\n\t" + stmt + "\n}\n"
		out, err := PureASTTranspile([]byte(src), "test.dingo")
		if err != nil {
			t.Errorf("%s: %v", stmt, err)
		} else if strings.Contains(string(out), "var x") {
			t.Errorf("%s: got a new variable:\n%s", stmt, out)
		}
	}
}
